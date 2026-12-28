package db

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
	"github.com/redis/go-redis/v9"
)

const defaultRedisTimeout = 5 * time.Second

// ConnectRedis creates a Redis client from either a host:port address or a redis:// / rediss:// URL
// and verifies connectivity with Ping. Redis is strictly used for transient caching and Pub/Sub.
func ConnectRedis(ctx context.Context, addr string, timeout time.Duration) (*redis.Client, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return nil, fmt.Errorf("redis address is required: %w", domain.ErrValidation)
	}
	if timeout <= 0 {
		timeout = defaultRedisTimeout
	}

	var opts *redis.Options
	if strings.HasPrefix(addr, "redis://") || strings.HasPrefix(addr, "rediss://") {
		parsed, err := redis.ParseURL(addr)
		if err != nil {
			return nil, fmt.Errorf("parse redis url: %w", err)
		}
		opts = parsed
	} else {
		opts = &redis.Options{Addr: addr}
	}

	opts.DialTimeout = timeout
	opts.ReadTimeout = timeout
	opts.WriteTimeout = timeout

	client := redis.NewClient(opts)

	pingCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	return client, nil
}

// EventBus distributes transient real-time domain events over Redis Pub/Sub.
// It must never be treated as durable storage for chat history or meetup state.
type EventBus struct {
	client *redis.Client
	logger *slog.Logger
}

var _ domain.EventPublisher = (*EventBus)(nil)

// NewEventBus wraps an initialized Redis client as a transient event publisher/subscriber.
func NewEventBus(client *redis.Client) *EventBus {
	return &EventBus{
		client: client,
		logger: slog.Default(),
	}
}

// Publish serializes event as JSON and broadcasts it on channel via Redis Pub/Sub.
func (b *EventBus) Publish(ctx context.Context, channel string, event domain.Event) error {
	if b == nil || b.client == nil {
		return fmt.Errorf("redis event bus is not initialized")
	}
	channel = strings.TrimSpace(channel)
	if channel == "" {
		return fmt.Errorf("channel is required: %w", domain.ErrValidation)
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}

	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	if err := b.client.Publish(ctx, channel, data).Err(); err != nil {
		return fmt.Errorf("publish event to %s: %w", channel, err)
	}
	return nil
}

// Subscribe listens on channel and invokes handler for each valid JSON domain.Event received.
// It waits for the initial subscription confirmation before returning so immediate publishes
// are not dropped. Call the returned stop function (or cancel ctx) to unsubscribe cleanly.
func (b *EventBus) Subscribe(ctx context.Context, channel string, handler func(domain.Event)) (func() error, error) {
	if b == nil || b.client == nil {
		return nil, fmt.Errorf("redis event bus is not initialized")
	}
	channel = strings.TrimSpace(channel)
	if channel == "" {
		return nil, fmt.Errorf("channel is required: %w", domain.ErrValidation)
	}
	if handler == nil {
		return nil, fmt.Errorf("handler is required: %w", domain.ErrValidation)
	}

	subCtx, cancel := context.WithCancel(ctx)
	pubsub := b.client.Subscribe(subCtx, channel)

	// Confirm the subscription is active before returning.
	if _, err := pubsub.Receive(subCtx); err != nil {
		cancel()
		_ = pubsub.Close()
		return nil, fmt.Errorf("subscribe to %s: %w", channel, err)
	}

	msgCh := pubsub.Channel()
	done := make(chan struct{})

	go func() {
		defer close(done)
		for {
			select {
			case <-subCtx.Done():
				return
			case msg, ok := <-msgCh:
				if !ok {
					return
				}
				var event domain.Event
				if err := json.Unmarshal([]byte(msg.Payload), &event); err != nil {
					b.logger.Warn("dropping malformed pubsub event", "channel", channel, "error", err)
					continue
				}
				handler(event)
			}
		}
	}()

	var once sync.Once
	var closeErr error
	stop := func() error {
		once.Do(func() {
			cancel()
			closeErr = pubsub.Close()
			<-done
		})
		return closeErr
	}

	return stop, nil
}
