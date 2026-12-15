package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	nethttp "net/http"
	"time"

	"github.com/bidmybl/collab-space/internal/features/auth"
	"github.com/bidmybl/collab-space/internal/features/documents"
	"github.com/bidmybl/collab-space/internal/features/workspaces"
	platformcsrf "github.com/bidmybl/collab-space/internal/platform/csrf"
	"github.com/bidmybl/collab-space/internal/platform/realtime"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type databasePinger interface {
	Ping(context.Context) error
}

type redisPinger interface {
	Ping(context.Context) error
}

type tokenManager interface {
	Generate(userID string) (string, error)
	Validate(tokenString string) (string, error)
}

type authenticator interface {
	Issue(ctx context.Context, userID string) (auth.TokenPair, error)
	Refresh(ctx context.Context, rawToken string) (auth.TokenPair, error)
	Revoke(ctx context.Context, rawToken string) error
}

type csrfTokenManager interface {
	NewContext() (string, error)
	Generate(contextID string) (string, error)
	Validate(token, contextID string) bool
}

type CookieSessionOptions struct {
	Secure          bool
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
}

type cookieSessionConfig struct {
	manager csrfTokenManager
	options CookieSessionOptions
}

type workspaceService interface {
	Create(ctx context.Context, name, createdBy string) (workspaces.Workspace, error)
	ListByUser(ctx context.Context, userID string) ([]workspaces.Workspace, error)
	ListMembers(ctx context.Context, workspaceID, requesterID string) ([]workspaces.Member, error)
	CreateInvitation(ctx context.Context, workspaceID, email, invitedBy string, role workspaces.Role) (workspaces.CreatedInvitation, error)
	AcceptInvitation(ctx context.Context, token, userID string) error
	RevokeInvitation(ctx context.Context, workspaceID, invitationID, requesterID string) error
	UpdateMemberRole(ctx context.Context, workspaceID, memberID, requesterID string, role workspaces.Role) error
	RemoveMember(ctx context.Context, workspaceID, memberID, requesterID string) error
}

type workspaceCRUDService interface {
	Get(ctx context.Context, workspaceID, requesterID string) (workspaces.Workspace, error)
	Update(ctx context.Context, workspaceID, name, requesterID string) (workspaces.Workspace, error)
	Delete(ctx context.Context, workspaceID, requesterID string) error
}

type documentService interface {
	Create(context.Context, string, string, string, string) (documents.Document, error)
	ListByWorkspace(context.Context, string, string) ([]documents.Document, error)
	Get(context.Context, string, string, string) (documents.Document, error)
	Update(context.Context, string, string, string, string, string, int) (documents.Document, error)
	Delete(context.Context, string, string, string, int) error
}

type redisHealthChecker struct {
	client *redis.Client
}

func (r redisHealthChecker) Ping(ctx context.Context) error {
	return r.client.Ping(ctx).Err()
}

type Server struct {
	server           *nethttp.Server
	db               databasePinger
	redis            redisPinger
	userService      userAuthenticator
	tokenManager     tokenManager
	authService      authenticator
	workspaceService workspaceService
	documentService  documentService
	realtimeHub      *realtime.Hub
	csrfManager      csrfTokenManager
	cookieSessions   *CookieSessionOptions
}

func New(
	addr string,
	db *pgxpool.Pool,
	redisClient *redis.Client,
	userService userAuthenticator,
	tokenManager tokenManager,
	authServices ...authenticator,
) *Server {
	var authService authenticator

	if len(authServices) > 0 {
		authService = authServices[0]
	}

	return NewWithWorkspaces(
		addr,
		db,
		redisClient,
		userService,
		tokenManager,
		authService,
		nil,
	)
}

func NewWithWorkspaces(
	addr string,
	db *pgxpool.Pool,
	redisClient *redis.Client,
	userService userAuthenticator,
	tokenManager tokenManager,
	authService authenticator,
	workspaceService workspaceService,
	documentServices ...documentService,
) *Server {
	var docs documentService
	if len(documentServices) > 0 {
		docs = documentServices[0]
	}
	return newServerWithFeatures(
		addr,
		db,
		redisHealthChecker{client: redisClient},
		userService,
		tokenManager,
		authService,
		workspaceService,
		docs,
		nil,
	)
}

func NewWithRealtime(addr string, db *pgxpool.Pool, redisClient *redis.Client, userService userAuthenticator, tokenManager tokenManager, authService authenticator, workspaceService workspaceService, documentService documentService, realtimeHub *realtime.Hub) *Server {
	return newServerWithFeatures(addr, db, redisHealthChecker{client: redisClient}, userService, tokenManager, authService, workspaceService, documentService, realtimeHub)
}

func NewWithCookieSessions(addr string, db *pgxpool.Pool, redisClient *redis.Client, userService userAuthenticator, tokenManager tokenManager, authService authenticator, workspaceService workspaceService, documentService documentService, realtimeHub *realtime.Hub, csrfManager *platformcsrf.Manager, options CookieSessionOptions) *Server {
	return newServerWithFeatures(addr, db, redisHealthChecker{client: redisClient}, userService, tokenManager, authService, workspaceService, documentService, realtimeHub, cookieSessionConfig{manager: csrfManager, options: options})
}

func newServer(
	addr string,
	db databasePinger,
	redisClient redisPinger,
	userService userAuthenticator,
	tokenManager tokenManager,
	authServices ...authenticator,
) *Server {
	var authService authenticator

	if len(authServices) > 0 {
		authService = authServices[0]
	}

	return newServerWithFeatures(
		addr,
		db,
		redisClient,
		userService,
		tokenManager,
		authService,
		nil,
		nil,
		nil,
	)
}

func newServerWithWorkspaces(
	addr string,
	db databasePinger,
	redisClient redisPinger,
	userService userAuthenticator,
	tokenManager tokenManager,
	authService authenticator,
	workspaceService workspaceService,
	documentServices ...documentService,
) *Server {
	var docs documentService
	if len(documentServices) > 0 {
		docs = documentServices[0]
	}
	return newServerWithFeatures(addr, db, redisClient, userService, tokenManager, authService, workspaceService, docs, nil)
}

func newServerWithFeatures(
	addr string,
	db databasePinger,
	redisClient redisPinger,
	userService userAuthenticator,
	tokenManager tokenManager,
	authService authenticator,
	workspaceService workspaceService,
	documentService documentService,
	realtimeHub *realtime.Hub,
	cookieConfigs ...cookieSessionConfig,
) *Server {
	s := &Server{
		db:               db,
		redis:            redisClient,
		userService:      userService,
		tokenManager:     tokenManager,
		authService:      authService,
		workspaceService: workspaceService,
		documentService:  documentService,
		realtimeHub:      realtimeHub,
	}
	if len(cookieConfigs) > 0 {
		s.csrfManager = cookieConfigs[0].manager
		s.cookieSessions = &cookieConfigs[0].options
	}

	mux := nethttp.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /ready", s.ready)
	mux.HandleFunc("POST /api/v1/auth/register", s.register)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("GET /api/v1/auth/csrf", s.issueCSRFToken)
	mux.HandleFunc("POST /api/v1/auth/refresh", s.refresh)
	mux.HandleFunc("POST /api/v1/auth/logout", s.logout)
	mux.Handle(
		"GET /api/v1/users/me",
		s.authenticate(nethttp.HandlerFunc(s.currentUser)),
	)
	mux.Handle(
		"POST /api/v1/workspaces",
		s.authenticate(nethttp.HandlerFunc(s.createWorkspace)),
	)
	mux.Handle(
		"GET /api/v1/workspaces",
		s.authenticate(nethttp.HandlerFunc(s.listWorkspaces)),
	)
	mux.Handle("GET /api/v1/workspaces/{workspaceID}", s.authenticate(nethttp.HandlerFunc(s.getWorkspace)))
	mux.Handle("PUT /api/v1/workspaces/{workspaceID}", s.authenticate(nethttp.HandlerFunc(s.updateWorkspace)))
	mux.Handle("DELETE /api/v1/workspaces/{workspaceID}", s.authenticate(nethttp.HandlerFunc(s.deleteWorkspace)))
	mux.Handle(
		"GET /api/v1/workspaces/{workspaceID}/members",
		s.authenticate(nethttp.HandlerFunc(s.listWorkspaceMembers)),
	)
	mux.Handle("PUT /api/v1/workspaces/{workspaceID}/members/{userID}", s.authenticate(nethttp.HandlerFunc(s.updateWorkspaceMemberRole)))
	mux.Handle("DELETE /api/v1/workspaces/{workspaceID}/members/{userID}", s.authenticate(nethttp.HandlerFunc(s.removeWorkspaceMember)))
	mux.Handle("POST /api/v1/workspaces/{workspaceID}/documents", s.authenticate(nethttp.HandlerFunc(s.createDocument)))
	mux.Handle("GET /api/v1/workspaces/{workspaceID}/documents", s.authenticate(nethttp.HandlerFunc(s.listDocuments)))
	mux.Handle("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}", s.authenticate(nethttp.HandlerFunc(s.getDocument)))
	mux.Handle("PUT /api/v1/workspaces/{workspaceID}/documents/{documentID}", s.authenticate(nethttp.HandlerFunc(s.updateDocument)))
	mux.Handle("DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}", s.authenticate(nethttp.HandlerFunc(s.deleteDocument)))
	mux.Handle("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/presence", s.authenticate(nethttp.HandlerFunc(s.documentPresence)))
	mux.Handle("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/live", s.authenticate(nethttp.HandlerFunc(s.documentLive)))
	mux.Handle(
		"POST /api/v1/workspaces/{workspaceID}/invitations",
		s.authenticate(nethttp.HandlerFunc(s.createWorkspaceInvitation)),
	)
	mux.Handle("POST /api/v1/workspace-invitations/accept", s.authenticate(nethttp.HandlerFunc(s.acceptWorkspaceInvitation)))
	mux.Handle("DELETE /api/v1/workspaces/{workspaceID}/invitations/{invitationID}", s.authenticate(nethttp.HandlerFunc(s.revokeWorkspaceInvitation)))

	s.server = &nethttp.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	return s
}

func (s *Server) Start() error {
	slog.Info("starting HTTP server", "addr", s.server.Addr)

	err := s.server.ListenAndServe()
	if errors.Is(err, nethttp.ErrServerClosed) {
		return nil
	}

	return err
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.server.Shutdown(ctx)
}

func (s *Server) health(w nethttp.ResponseWriter, r *nethttp.Request) {
	writeJSON(w, nethttp.StatusOK, map[string]string{
		"status": "ok",
	})
}

func (s *Server) ready(w nethttp.ResponseWriter, r *nethttp.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := s.db.Ping(ctx); err != nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{
			"status": "not ready",
		})
		return
	}

	if err := s.redis.Ping(ctx); err != nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{
			"status": "not ready",
		})
		return
	}

	writeJSON(w, nethttp.StatusOK, map[string]string{
		"status": "ready",
	})
}

func writeJSON(w nethttp.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Error("failed to write HTTP response", "error", err)
	}
}
