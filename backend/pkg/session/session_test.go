package session

import (
	"context"
	"encoding/base64"
	"testing"
	"time"

	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
)

// TestNewID 钉住会话 ID 的形态：24 字节随机数、URL 安全编码、无填充。
// 这些性质同时影响 Redis key 安全与令牌体积，改动时应有明确理由。
func TestNewID(t *testing.T) {
	seen := make(map[string]struct{}, 100)
	for i := 0; i < 100; i++ {
		id, err := NewID()
		if err != nil {
			t.Fatalf("NewID() error = %v", err)
		}
		if len(id) != 32 {
			t.Fatalf("len(NewID()) = %d, want 32", len(id))
		}
		if _, err := base64.RawURLEncoding.DecodeString(id); err != nil {
			t.Fatalf("NewID() = %q is not raw URL-safe base64: %v", id, err)
		}
		raw, _ := base64.RawURLEncoding.DecodeString(id)
		if len(raw) != 24 {
			t.Fatalf("decoded length = %d, want 24 bytes", len(raw))
		}
		if _, ok := seen[id]; ok {
			t.Fatalf("NewID() returned duplicate %q", id)
		}
		seen[id] = struct{}{}
	}
}

// TestNewStoreTTL 说明会话记录必须比刷新令牌稍长，给"令牌恰好到期"的
// 刷新竞态留出余量。
func TestNewStoreTTL(t *testing.T) {
	store := NewStore(nil, "base:admin:", time.Hour)
	if want := time.Hour + time.Minute; store.ttl != want {
		t.Fatalf("store.ttl = %v, want %v", store.ttl, want)
	}
}

// TestKeyLayout 钉住两端前缀的拼接方式；改 key 形态会让已登录会话全部失联。
func TestKeyLayout(t *testing.T) {
	store := NewStore(nil, "base:admin:", time.Hour)
	if got, want := store.key("abc"), "base:admin:session:abc"; got != want {
		t.Fatalf("key() = %q, want %q", got, want)
	}
	if got, want := store.userKey(42), "base:admin:user_sessions:42"; got != want {
		t.Fatalf("userKey() = %q, want %q", got, want)
	}
	if got, want := store.refreshKey("abc"), "base:admin:session_refresh:abc"; got != want {
		t.Fatalf("refreshKey() = %q, want %q", got, want)
	}
}

// TestHashRefresh 钉住刷新令牌指纹：只存 SHA-256 十六进制摘要，同一令牌稳定，
// 不同令牌不碰撞。
func TestHashRefresh(t *testing.T) {
	first := HashRefresh("refresh-token-a")
	if len(first) != 64 {
		t.Fatalf("len(HashRefresh()) = %d, want 64 hex chars", len(first))
	}
	if again := HashRefresh("refresh-token-a"); again != first {
		t.Fatalf("HashRefresh() is not deterministic: %q != %q", again, first)
	}
	if other := HashRefresh("refresh-token-b"); other == first {
		t.Fatalf("HashRefresh() collided for different tokens: %q", other)
	}
}

// TestGetEmptyID 确认空会话 ID 在触达 Redis 之前就被拒绝：
// 既避免无意义往返，也避免把空 key 当成"未登录"之外的语义。
func TestGetEmptyID(t *testing.T) {
	store := NewStore(nil, "base:admin:", time.Hour)
	if _, err := store.Get(context.Background(), ""); !apperr.Is(err, apperr.ErrUnauthorized) {
		t.Fatalf("Get(\"\") error = %v, want ErrUnauthorized", err)
	}
}
