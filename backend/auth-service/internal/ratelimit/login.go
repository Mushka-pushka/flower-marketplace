// Package ratelimit limits the rate of sensitive requests using Valkey.
package ratelimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

const opTimeout = 300 * time.Millisecond

// LoginLimiter counts failed logins per account+IP and per IP. It is optional: with a nil
// client or when Valkey is unavailable it never blocks anybody.
type LoginLimiter struct {
	client     *redis.Client
	window     time.Duration
	perAccount int
	perIP      int
}

// NewLoginLimiter creates a limiter; client may be nil to disable limiting.
func NewLoginLimiter(client *redis.Client, window time.Duration, perAccount, perIP int) *LoginLimiter {
	return &LoginLimiter{client: client, window: window, perAccount: perAccount, perIP: perIP}
}

func (l *LoginLimiter) enabled() bool { return l != nil && l.client != nil }

func accountKey(ip, email string) string {
	sum := sha256.Sum256([]byte(email))
	return fmt.Sprintf("login:fail:acc:%s:%s", ip, hex.EncodeToString(sum[:8]))
}

func ipKey(ip string) string { return "login:fail:ip:" + ip }

// Blocked reports whether the login attempt must be rejected and for how long.
func (l *LoginLimiter) Blocked(ctx context.Context, ip, email string) (time.Duration, bool) {
	if !l.enabled() {
		return 0, false
	}
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()

	checks := []struct {
		key string
		max int
	}{
		{accountKey(ip, email), l.perAccount},
		{ipKey(ip), l.perIP},
	}
	for _, c := range checks {
		count, err := l.client.Get(ctx, c.key).Int()
		if errors.Is(err, redis.Nil) {
			continue
		}
		if err != nil {
			slog.Warn("login rate limiter unavailable", "error", err)
			return 0, false
		}
		if count >= c.max {
			ttl, err := l.client.TTL(ctx, c.key).Result()
			if err != nil || ttl <= 0 {
				ttl = l.window
			}
			return ttl, true
		}
	}
	return 0, false
}

// Fail records a failed login attempt.
func (l *LoginLimiter) Fail(ctx context.Context, ip, email string) {
	if !l.enabled() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()

	pipe := l.client.TxPipeline()
	for _, key := range []string{accountKey(ip, email), ipKey(ip)} {
		pipe.Incr(ctx, key)
		pipe.ExpireNX(ctx, key, l.window)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		slog.Warn("failed to record login failure", "error", err)
	}
}

// Reset clears the account counter after a successful login.
func (l *LoginLimiter) Reset(ctx context.Context, ip, email string) {
	if !l.enabled() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()

	if err := l.client.Del(ctx, accountKey(ip, email)).Err(); err != nil {
		slog.Warn("failed to reset login counter", "error", err)
	}
}
