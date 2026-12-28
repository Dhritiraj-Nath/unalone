package safety

import (
	"encoding/json"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RouteClass identifies a rate-limiting bucket category.
type RouteClass string

const (
	RouteAuth     RouteClass = "auth"
	RouteReports  RouteClass = "reports"
	RouteMessages RouteClass = "messages"
	RouteDefault  RouteClass = "default"
)

// RateLimitRule defines the maximum number of requests permitted within Window.
type RateLimitRule struct {
	Limit  int
	Window time.Duration
}

// RateLimitResult reports the outcome of a single rate-limit check.
type RateLimitResult struct {
	Allowed    bool
	Limit      int
	Remaining  int
	RetryAfter time.Duration
	ResetAt    time.Time
}

// DefaultRateLimitRules returns baseline MVP rate limits per route class.
func DefaultRateLimitRules() map[RouteClass]RateLimitRule {
	return map[RouteClass]RateLimitRule{
		RouteAuth:     {Limit: 10, Window: time.Minute},
		RouteReports:  {Limit: 5, Window: time.Minute},
		RouteMessages: {Limit: 30, Window: time.Minute},
		RouteDefault:  {Limit: 60, Window: time.Minute},
	}
}

type bucket struct {
	hits   []time.Time
	window time.Duration
}

// RateLimiter is a thread-safe in-memory sliding-window rate limiter
// keyed by route class and caller identifier (user ID or client IP).
type RateLimiter struct {
	mu              sync.Mutex
	rules           map[RouteClass]RateLimitRule
	buckets         map[string]*bucket
	now             func() time.Time
	lastCleanup     time.Time
	cleanupInterval time.Duration
}

// NewRateLimiter creates a RateLimiter using the supplied rules merged on top of
// DefaultRateLimitRules(). If rules is nil, defaults are used.
func NewRateLimiter(rules map[RouteClass]RateLimitRule) *RateLimiter {
	merged := DefaultRateLimitRules()
	for class, rule := range rules {
		if rule.Limit > 0 && rule.Window > 0 {
			merged[class] = rule
		}
	}
	now := time.Now()
	return &RateLimiter{
		rules:           merged,
		buckets:         make(map[string]*bucket),
		now:             time.Now,
		lastCleanup:     now,
		cleanupInterval: time.Minute,
	}
}

// WithClock overrides the clock used for sliding-window calculations (primarily for tests).
func (rl *RateLimiter) WithClock(now func() time.Time) *RateLimiter {
	if now != nil {
		rl.mu.Lock()
		rl.now = now
		rl.lastCleanup = now()
		rl.mu.Unlock()
	}
	return rl
}

// Allow checks and records a request for the given route class and key (userID or IP).
func (rl *RateLimiter) Allow(class RouteClass, key string) RateLimitResult {
	rule := rl.ruleFor(class)
	key = strings.TrimSpace(key)
	if key == "" {
		key = "anonymous"
	}
	bucketKey := string(class) + ":" + key

	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.now()
	if now.Sub(rl.lastCleanup) >= rl.cleanupInterval {
		rl.cleanupExpiredLocked(now)
		rl.lastCleanup = now
	}

	b, ok := rl.buckets[bucketKey]
	if !ok {
		b = &bucket{window: rule.Window}
		rl.buckets[bucketKey] = b
	} else {
		b.window = rule.Window
	}

	cutoff := now.Add(-rule.Window)
	b.hits = pruneBefore(b.hits, cutoff)

	if len(b.hits) >= rule.Limit {
		resetAt := b.hits[0].Add(rule.Window)
		retryAfter := resetAt.Sub(now)
		if retryAfter < 0 {
			retryAfter = 0
		}
		return RateLimitResult{
			Allowed:    false,
			Limit:      rule.Limit,
			Remaining:  0,
			RetryAfter: retryAfter,
			ResetAt:    resetAt,
		}
	}

	b.hits = append(b.hits, now)
	return RateLimitResult{
		Allowed:   true,
		Limit:     rule.Limit,
		Remaining: rule.Limit - len(b.hits),
		ResetAt:   b.hits[0].Add(rule.Window),
	}
}

// Middleware wraps an http.Handler with sliding-window rate limiting.
// When keyFn is nil or returns an empty string, ClientIP(r) is used.
func (rl *RateLimiter) Middleware(class RouteClass, keyFn func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var key string
			if keyFn != nil {
				key = keyFn(r)
			}
			if strings.TrimSpace(key) == "" {
				key = ClientIP(r)
			}
			res := rl.Allow(class, key)
			writeRateLimitHeaders(w, res)
			if !res.Allowed {
				writeRateLimitExceeded(w, res)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (rl *RateLimiter) ruleFor(class RouteClass) RateLimitRule {
	if rule, ok := rl.rules[class]; ok {
		return rule
	}
	return rl.rules[RouteDefault]
}

func (rl *RateLimiter) cleanupExpiredLocked(now time.Time) {
	for k, b := range rl.buckets {
		cutoff := now.Add(-b.window)
		b.hits = pruneBefore(b.hits, cutoff)
		if len(b.hits) == 0 {
			delete(rl.buckets, k)
		}
	}
}

func pruneBefore(hits []time.Time, cutoff time.Time) []time.Time {
	idx := 0
	for idx < len(hits) && !hits[idx].After(cutoff) {
		idx++
	}
	if idx == 0 {
		return hits
	}
	remaining := copy(hits, hits[idx:])
	return hits[:remaining]
}

func writeRateLimitHeaders(w http.ResponseWriter, res RateLimitResult) {
	w.Header().Set("X-RateLimit-Limit", strconv.Itoa(res.Limit))
	w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(res.Remaining))
}

func writeRateLimitExceeded(w http.ResponseWriter, res RateLimitResult) {
	retrySecs := int(math.Ceil(res.RetryAfter.Seconds()))
	if retrySecs < 1 {
		retrySecs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(retrySecs))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusTooManyRequests)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "too many requests"})
}

// ClientIP extracts the remote IP address from r.RemoteAddr without trusting
// spoofable forwarding headers by default.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	if addr := strings.TrimSpace(r.RemoteAddr); addr != "" {
		return addr
	}
	return "unknown"
}
