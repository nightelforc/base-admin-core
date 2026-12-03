// Package session 把登录会话保存在 Redis 中。
//
// 会话是已签发令牌对的服务端那一半：令牌携带会话 id，因此删除该记录即可吊销
// 由它派生的全部令牌。登出和强制下线因此立即生效，而不必等待访问令牌过期。
//
// 刷新令牌的指纹也在这里维护：每个会话只认一枚"当前"刷新令牌，换取新令牌时
// 原子地把它替换掉，旧令牌随即失效。这样被复制的刷新令牌不能长期与正主并存。
package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
)

// RefreshGrace 是刷新令牌被替换后仍被接受的时间窗。
//
// 它只兜住"响应在网络上丢失、客户端拿旧令牌重试"这一种情况；跨标签页的并发
// 刷新必须由前端串行化，否则一个标签页会拿到已被下一个请求替换的令牌。
const RefreshGrace = time.Minute

// ErrRefreshReuse 表示提交的刷新令牌既不是当前令牌，也不在宽限窗口内。
//
// 出现它意味着同一枚令牌被两个不同的持有者使用过；会话已在 Redis 中吊销，
// 调用方应让用户重新登录并记录审计。
var ErrRefreshReuse = errors.New("session: refresh token reused")

// Session 是存储的记录。
//
// AuthVersion 是签发该会话时账号的凭据版本号。改密、重置密码或停用账号会
// 递增数据库里的版本号，鉴权与刷新时比对不一致即视为会话已失效。这样即使
// 会话清理与登录并发（BE-03），旧密码也换不回可用的登录态。
type Session struct {
	ID          string    `json:"id"`
	UserID      int64     `json:"user_id"`
	Username    string    `json:"username"`
	IP          string    `json:"ip"`
	UserAgent   string    `json:"user_agent"`
	AuthVersion int64     `json:"auth_version"`
	CreatedAt   time.Time `json:"created_at"`
}

// Store 把会话存在 "{prefix}session:{id}" 下，并在 "{prefix}user_sessions:{userID}"
// 中跟踪某用户的会话，以便修改密码时一次吊销全部会话。
//
// "{prefix}session_refresh:{id}" 保存该会话的刷新令牌状态（uid、cur、prev、
// prev_until）。它单独成 key 而不是塞进会话 JSON：Lua 用 cjson 重编码会把
// int64 的 user_id 变成 double，超出 2^53 后丢精度。
type Store struct {
	client *redis.Client
	prefix string
	ttl    time.Duration
}

// NewStore 返回会话存储；其记录比刷新令牌稍长寿，使与过期竞态的刷新仍能成功。
func NewStore(client *redis.Client, keyPrefix string, ttl time.Duration) *Store {
	return &Store{
		client: client,
		prefix: keyPrefix,
		ttl:    ttl + time.Minute,
	}
}

func (s *Store) key(id string) string { return s.prefix + "session:" + id }

func (s *Store) refreshKey(id string) string { return s.prefix + "session_refresh:" + id }

func (s *Store) userKey(userID int64) string {
	return s.prefix + "user_sessions:" + strconv.FormatInt(userID, 10)
}

// HashRefresh 返回刷新令牌的指纹，服务端只保存它而不是令牌本身。
func HashRefresh(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Create 存储一条新会话，并把它签发的刷新令牌指纹设为当前令牌。
func (s *Store) Create(ctx context.Context, record Session, refreshHash string) error {
	payload, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("session: encode: %w", err)
	}

	pipe := s.client.TxPipeline()
	pipe.Set(ctx, s.key(record.ID), payload, s.ttl)
	pipe.SAdd(ctx, s.userKey(record.UserID), record.ID)
	pipe.Expire(ctx, s.userKey(record.UserID), s.ttl)
	pipe.HSet(ctx, s.refreshKey(record.ID), "uid", record.UserID, "cur", refreshHash)
	pipe.Expire(ctx, s.refreshKey(record.ID), s.ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("session: create: %w", err)
	}
	return nil
}

// Get 返回会话；不存在时返回 apperr.ErrUnauthorized。
func (s *Store) Get(ctx context.Context, id string) (*Session, error) {
	if id == "" {
		return nil, apperr.ErrUnauthorized
	}

	raw, err := s.client.Get(ctx, s.key(id)).Result()
	if errors.Is(err, redis.Nil) {
		return nil, apperr.ErrUnauthorized
	}
	if err != nil {
		return nil, fmt.Errorf("session: get: %w", err)
	}

	var record Session
	if err := json.Unmarshal([]byte(raw), &record); err != nil {
		return nil, fmt.Errorf("session: decode: %w", err)
	}
	return &record, nil
}

// Delete 吊销一条会话。会话已经不在不算错误，因为登出必须保持幂等；基础设施
// 故障会被返回，避免令牌仍然有效时登出却声称成功。
func (s *Store) Delete(ctx context.Context, id string) error {
	record, err := s.Get(ctx, id)
	if err != nil {
		if apperr.Is(err, apperr.ErrUnauthorized) {
			return nil
		}
		return err
	}

	pipe := s.client.TxPipeline()
	pipe.Del(ctx, s.key(id))
	pipe.Del(ctx, s.refreshKey(id))
	pipe.SRem(ctx, s.userKey(record.UserID), id)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("session: delete: %w", err)
	}
	return nil
}

// deleteAllForUserScript 原子地读取用户会话索引、删除其中每个会话及其刷新状态，
// 最后删除索引。
//
// 分成 SMembers + pipeline 两步时，并发登录的 SAdd 可能落在随后被删除的索引里，
// 会话本身却仍然有效，变成既不在索引、也无法被后续批量吊销的"影子会话"。
//
// 脚本一次触及多个 key，只适用于单实例 Redis；将来上集群时，这些 key 需要用
// hash tag 落进同一槽。
var deleteAllForUserScript = redis.NewScript(`
local ids = redis.call('SMEMBERS', KEYS[1])
for i = 1, #ids do
  redis.call('DEL', ARGV[1] .. 'session:' .. ids[i])
  redis.call('DEL', ARGV[1] .. 'session_refresh:' .. ids[i])
end
redis.call('DEL', KEYS[1])
return #ids
`)

// DeleteAllForUser 吊销某用户的全部会话，用于修改密码之后或账号被禁用时。
func (s *Store) DeleteAllForUser(ctx context.Context, userID int64) error {
	if _, err := deleteAllForUserScript.Run(ctx, s.client, []string{s.userKey(userID)}, s.prefix).Result(); err != nil {
		return fmt.Errorf("session: delete user sessions: %w", err)
	}
	return nil
}

// rotateRefreshScript 原子地校验刷新令牌指纹并把它替换为新指纹。
//
// 返回值：1 表示正常轮换，2 表示命中宽限窗口（重试），0 表示会话不存在，
// -1 表示令牌重放（会话与指纹已一并删除）。
//
// 时间取 Redis 的 TIME，避免各实例时钟漂移让宽限窗口失效。宽限分支同样轮换，
// 因为该分支只应在"新令牌没送达客户端"时出现：客户端手里仍只有旧令牌。
var rotateRefreshScript = redis.NewScript(`
local session = KEYS[1]
local refresh = KEYS[2]
local prefix = ARGV[1]
local presented = ARGV[2]
local next_hash = ARGV[3]
local grace_ms = tonumber(ARGV[4]) * 1000
local ttl = tonumber(ARGV[5])
local sid = ARGV[6]

if redis.call('EXISTS', session) == 0 then
  return 0
end

local clock = redis.call('TIME')
local now_ms = tonumber(clock[1]) * 1000 + math.floor(tonumber(clock[2]) / 1000)
local cur = redis.call('HGET', refresh, 'cur')
local prev = redis.call('HGET', refresh, 'prev')
local prev_until = tonumber(redis.call('HGET', refresh, 'prev_until') or '0')
local uid = redis.call('HGET', refresh, 'uid')

local rotated = 1
if cur == false then
  -- 指纹状态上线前创建的会话没有 cur：接受一次以完成平滑过渡。
  rotated = 1
elseif cur == presented then
  rotated = 1
elseif prev == presented and now_ms <= prev_until then
  rotated = 2
else
  rotated = -1
end

if rotated == -1 then
  redis.call('DEL', session)
  redis.call('DEL', refresh)
  if uid then
    redis.call('SREM', prefix .. 'user_sessions:' .. uid, sid)
  end
  return -1
end

redis.call('HSET', refresh, 'cur', next_hash, 'prev', presented, 'prev_until', now_ms + grace_ms)
redis.call('EXPIRE', refresh, ttl)
redis.call('EXPIRE', session, ttl)
if uid then
  local user_key = prefix .. 'user_sessions:' .. uid
  redis.call('SADD', user_key, sid)
  redis.call('EXPIRE', user_key, ttl)
end
return rotated
`)

// RotateRefresh 把会话的当前刷新令牌指纹从 presentedHash 换成 nextHash。
//
// 会话不存在返回 apperr.ErrUnauthorized；令牌重放返回 ErrRefreshReuse，并且
// 会话已被吊销。其余错误是基础设施故障。
func (s *Store) RotateRefresh(ctx context.Context, id, presentedHash, nextHash string) error {
	if id == "" || presentedHash == "" || nextHash == "" {
		return apperr.ErrUnauthorized
	}

	code, err := rotateRefreshScript.Run(ctx, s.client,
		[]string{s.key(id), s.refreshKey(id)},
		s.prefix, presentedHash, nextHash,
		int64(RefreshGrace.Seconds()), int64(s.ttl.Seconds()), id,
	).Int64()
	if err != nil {
		return fmt.Errorf("session: rotate refresh: %w", err)
	}

	switch code {
	case 1, 2:
		return nil
	case 0:
		return apperr.ErrUnauthorized
	default:
		return ErrRefreshReuse
	}
}

// NewID 返回一个随机、URL 安全的会话标识。
func NewID() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate session id: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
