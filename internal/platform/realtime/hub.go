package realtime

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/redis/go-redis/v9"
)

const presenceTTL = 45 * time.Second

type PresenceMember struct {
	UserID   string `json:"user_id"`
	Sessions int    `json:"sessions"`
}

type Hub struct{ redis *redis.Client }

func NewHub(client *redis.Client) *Hub { return &Hub{redis: client} }

func documentChannel(documentID string) string  { return "document:" + documentID + ":events" }
func presenceKey(documentID string) string      { return "document:" + documentID + ":presence" }
func presenceUsersKey(documentID string) string { return "document:" + documentID + ":presence-users" }

func (h *Hub) Publish(ctx context.Context, documentID string, payload []byte) error {
	return h.redis.Publish(ctx, documentChannel(documentID), payload).Err()
}

func (h *Hub) Subscribe(ctx context.Context, documentID string) (*redis.PubSub, error) {
	sub := h.redis.Subscribe(ctx, documentChannel(documentID))
	if _, err := sub.Receive(ctx); err != nil {
		_ = sub.Close()
		return nil, fmt.Errorf("subscribe to document events: %w", err)
	}
	return sub, nil
}

func (h *Hub) Join(ctx context.Context, documentID, sessionID, userID string) error {
	return h.refresh(ctx, documentID, sessionID, userID)
}

func (h *Hub) Heartbeat(ctx context.Context, documentID, sessionID, userID string) error {
	return h.refresh(ctx, documentID, sessionID, userID)
}

func (h *Hub) refresh(ctx context.Context, documentID, sessionID, userID string) error {
	pipe := h.redis.TxPipeline()
	pipe.ZAdd(ctx, presenceKey(documentID), redis.Z{Score: float64(time.Now().Add(presenceTTL).Unix()), Member: sessionID})
	pipe.HSet(ctx, presenceUsersKey(documentID), sessionID, userID)
	pipe.Expire(ctx, presenceKey(documentID), 2*presenceTTL)
	pipe.Expire(ctx, presenceUsersKey(documentID), 2*presenceTTL)
	_, err := pipe.Exec(ctx)
	return err
}

func (h *Hub) Leave(ctx context.Context, documentID, sessionID string) error {
	pipe := h.redis.TxPipeline()
	pipe.ZRem(ctx, presenceKey(documentID), sessionID)
	pipe.HDel(ctx, presenceUsersKey(documentID), sessionID)
	_, err := pipe.Exec(ctx)
	return err
}

func (h *Hub) Presence(ctx context.Context, documentID string) ([]PresenceMember, error) {
	now := time.Now().Unix()
	pipe := h.redis.TxPipeline()
	pipe.ZRemRangeByScore(ctx, presenceKey(documentID), "-inf", fmt.Sprint(now))
	sessions := pipe.ZRange(ctx, presenceKey(documentID), 0, -1)
	users := pipe.HGetAll(ctx, presenceUsersKey(documentID))
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("read document presence: %w", err)
	}
	counts := make(map[string]int)
	for _, sessionID := range sessions.Val() {
		if userID := users.Val()[sessionID]; userID != "" {
			counts[userID]++
		}
	}
	result := make([]PresenceMember, 0, len(counts))
	for userID, count := range counts {
		result = append(result, PresenceMember{UserID: userID, Sessions: count})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].UserID < result[j].UserID })
	return result, nil
}
