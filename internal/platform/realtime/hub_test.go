package realtime

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func setupHub(t *testing.T) *Hub {
	t.Helper()
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		t.Skip("REDIS_ADDR is not set")
	}
	client := redis.NewClient(&redis.Options{Addr: addr, Password: os.Getenv("REDIS_PASSWORD")})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		t.Skipf("Redis is unavailable: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return NewHub(client)
}

func TestHubPresenceAndPubSub(t *testing.T) {
	hub := setupHub(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	documentID := "test-" + t.Name()
	sub, err := hub.Subscribe(ctx, documentID)
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	defer func() {
		if err := sub.Close(); err != nil {
			t.Errorf("close subscription: %v", err)
		}
	}()
	if err := hub.Join(ctx, documentID, "session-1", "user-1"); err != nil {
		t.Fatalf("join: %v", err)
	}
	if err := hub.Heartbeat(ctx, documentID, "session-2", "user-1"); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	presence, err := hub.Presence(ctx, documentID)
	if err != nil || len(presence) != 1 || presence[0].UserID != "user-1" || presence[0].Sessions != 2 {
		t.Fatalf("presence=%+v err=%v", presence, err)
	}
	if err := hub.Publish(ctx, documentID, []byte("event")); err != nil {
		t.Fatalf("publish: %v", err)
	}
	message, err := sub.ReceiveMessage(ctx)
	if err != nil || message.Payload != "event" {
		t.Fatalf("message=%+v err=%v", message, err)
	}
	if err := hub.Leave(ctx, documentID, "session-1"); err != nil {
		t.Fatalf("leave: %v", err)
	}
	presence, err = hub.Presence(ctx, documentID)
	if err != nil || len(presence) != 1 || presence[0].Sessions != 1 {
		t.Fatalf("presence after leave=%+v err=%v", presence, err)
	}
}
