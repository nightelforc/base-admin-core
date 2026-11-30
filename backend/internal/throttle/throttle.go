// Package throttle 对登录接口的密码猜测行为进行限流。
//
// 失败次数记录在 Redis 中，使每个副本共享同一份状态：同一用户名/IP 组合
// 在窗口期内失败达到 maxAttempts 次后，后续尝试会在封禁时长内被拒绝。
package throttle

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Limiter 是登录限流器。
type Limiter struct {
	client      *redis.Client
	prefix      string
	maxAttempts int64
	window      time.Duration
	block       time.Duration
}

// NewLimiter 构建限流器；maxAttempts <= 0 表示关闭限流。
func NewLimiter(client *redis.Client, keyPrefix string, maxAttempts int, window, block time.Duration) *Limiter {
	return &Limiter{
		client:      client,
		prefix:      keyPrefix,
		maxAttempts: int64(maxAttempts),
		window:      window,
		block:       block,
	}
}

func (l *Limiter) attemptsKey(username, ip string) string {
	return l.prefix + "login:attempts:" + username + ":" + ip
}

func (l *Limiter) blockKey(username, ip string) string {
	return l.prefix + "login:block:" + username + ":" + ip
}

// Blocked 报告该组合当前是否已被锁定；若已锁定，同时返回剩余时长。
func (l *Limiter) Blocked(ctx context.Context, username, ip string) (bool, time.Duration, error) {
	if l.maxAttempts <= 0 {
		return false, 0, nil
	}

	ttl, err := l.client.TTL(ctx, l.blockKey(username, ip)).Result()
	if err != nil {
		return false, 0, fmt.Errorf("throttle: read block: %w", err)
	}
	// 键不存在时返回 -2，存在但没有过期时间时返回 -1。
	if ttl > 0 {
		return true, ttl, nil
	}
	return false, 0, nil
}

// Fail 记录一次失败尝试，达到上限后封锁该组合。
func (l *Limiter) Fail(ctx context.Context, username, ip string) error {
	if l.maxAttempts <= 0 {
		return nil
	}

	pipe := l.client.TxPipeline()
	countCmd := pipe.Incr(ctx, l.attemptsKey(username, ip))
	pipe.Expire(ctx, l.attemptsKey(username, ip), l.window)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("throttle: count failure: %w", err)
	}

	if countCmd.Val() >= l.maxAttempts {
		if err := l.client.Set(ctx, l.blockKey(username, ip), countCmd.Val(), l.block).Err(); err != nil {
			return fmt.Errorf("throttle: set block: %w", err)
		}
	}
	return nil
}

// Reset 在登录成功后清空失败计数器。
func (l *Limiter) Reset(ctx context.Context, username, ip string) error {
	if l.maxAttempts <= 0 {
		return nil
	}

	pipe := l.client.TxPipeline()
	pipe.Del(ctx, l.attemptsKey(username, ip))
	pipe.Del(ctx, l.blockKey(username, ip))
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("throttle: reset: %w", err)
	}
	return nil
}

// AttemptsLeft 报告在触发锁定前还剩多少次尝试机会。
func (l *Limiter) AttemptsLeft(ctx context.Context, username, ip string) (int, error) {
	if l.maxAttempts <= 0 {
		return 0, nil
	}

	raw, err := l.client.Get(ctx, l.attemptsKey(username, ip)).Result()
	if err == redis.Nil {
		return int(l.maxAttempts), nil
	}
	if err != nil {
		return 0, fmt.Errorf("throttle: read attempts: %w", err)
	}

	used, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("throttle: decode attempts: %w", err)
	}

	left := int(l.maxAttempts) - used
	if left < 0 {
		left = 0
	}
	return left, nil
}
