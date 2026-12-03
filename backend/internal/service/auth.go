// Package service 承载应用的用例层。Handler 把 HTTP 请求转换成这里的调用并渲染结果；
// repository 不感知传输层。业务规则（RBAC、归属关系、不变量）都属于这一层。
package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
	"github.com/nightelforc/base-admin-core/backend/internal/repository"
	"github.com/nightelforc/base-admin-core/backend/internal/throttle"
	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
	"github.com/nightelforc/base-admin-core/backend/pkg/jwt"
	"github.com/nightelforc/base-admin-core/backend/pkg/password"
	"github.com/nightelforc/base-admin-core/backend/pkg/session"
)

// TokenPair 是登录或刷新成功后由客户端保存的令牌对。
type TokenPair struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	TokenType    string `json:"tokenType"`
	ExpiresIn    int64  `json:"expiresIn"`
}

// Profile 是已认证的身份信息，字段结构对齐前端 store 的期望（包含
// userId、username、realName、roles、homePath 等字段）。
type Profile struct {
	UserID   int64    `json:"userId"`
	Username string   `json:"username"`
	RealName string   `json:"realName"`
	Nickname string   `json:"nickname"`
	Email    string   `json:"email"`
	Phone    string   `json:"phone"`
	Avatar   string   `json:"avatar"`
	Roles    []string `json:"roles"`
	HomePath string   `json:"homePath"`
}

// AuthService 实现登录、令牌轮换和账号自助管理。
type AuthService struct {
	users    *repository.UserRepository
	logs     *repository.LogRepository
	menus    *MenuService
	hasher   *password.Hasher
	tokens   *jwt.Manager
	sessions *session.Store
	throttle *throttle.Limiter
	now      func() time.Time
}

// AuthDeps 汇总 AuthService 的协作组件。
type AuthDeps struct {
	Users    *repository.UserRepository
	Logs     *repository.LogRepository
	Menus    *MenuService
	Hasher   *password.Hasher
	Tokens   *jwt.Manager
	Sessions *session.Store
	Throttle *throttle.Limiter
}

// NewAuthService 装配认证相关的用例。
func NewAuthService(deps AuthDeps) *AuthService {
	return &AuthService{
		users:    deps.Users,
		logs:     deps.Logs,
		menus:    deps.Menus,
		hasher:   deps.Hasher,
		tokens:   deps.Tokens,
		sessions: deps.Sessions,
		throttle: deps.Throttle,
		now:      func() time.Time { return time.Now().UTC() },
	}
}

// LoginInput 携带凭证以及需要记录到审计日志中的请求上下文。
type LoginInput struct {
	Username  string
	Password  string
	IP        string
	UserAgent string
}

// Login 校验凭证、创建会话并返回令牌对。
//
// 每次尝试（无论成功与否）都会写入登录审计日志；失败会累加到按用户名/IP
// 的限流器中，使在线猜测受到约束。
func (s *AuthService) Login(ctx context.Context, in LoginInput) (*TokenPair, error) {
	username := strings.TrimSpace(in.Username)
	if username == "" || in.Password == "" {
		return nil, apperr.ErrInvalidParams.WithMessage("请输入用户名和密码")
	}

	if blocked, wait, err := s.throttle.Blocked(ctx, username, in.IP); err != nil {
		return nil, err
	} else if blocked {
		s.recordLogin(ctx, 0, username, in, false, "登录失败次数过多，请稍后再试")
		return nil, apperr.ErrLoginBlocked.WithMessage("登录失败次数过多，请 %s 后再试", humanizeDuration(wait))
	}

	user, err := s.users.FindByUsername(ctx, username)
	if err != nil {
		if apperr.Is(err, apperr.ErrUserNotFound) {
			s.fail(ctx, 0, username, in, "用户名或密码错误")
			return nil, apperr.ErrBadCredentials
		}
		return nil, err
	}

	if !user.IsEnabled() {
		s.recordLogin(ctx, user.ID, username, in, false, "账号已被禁用")
		return nil, apperr.ErrAccountDisabled
	}

	if !s.hasher.Verify(user.PasswordHash, in.Password) {
		s.fail(ctx, user.ID, username, in, "用户名或密码错误")
		return nil, apperr.ErrBadCredentials
	}

	// 登录成功后透明升级过期的 bcrypt cost。写回必须是条件更新：若期间密码
	// 已被重置/修改，旧密码的新摘要不能再覆盖新密码（BE-03）。
	if s.hasher.NeedsRehash(user.PasswordHash) {
		digest, err := s.hasher.Rehash(in.Password)
		if err != nil {
			return nil, err
		}
		updated, err := s.users.CompareAndSwapPasswordHash(ctx, user.ID, user.PasswordHash, digest)
		if err != nil {
			return nil, err
		}
		if !updated {
			s.recordLogin(ctx, user.ID, username, in, false, "登录凭据已变更")
			return nil, apperr.ErrBadCredentials.WithMessage("登录凭据已变更，请重新登录")
		}
		user.PasswordHash = digest
	}

	if err := s.throttle.Reset(ctx, username, in.IP); err != nil {
		return nil, err
	}

	sessionID, err := session.NewID()
	if err != nil {
		return nil, err
	}

	pair, err := s.issueTokenPair(user, sessionID)
	if err != nil {
		return nil, err
	}

	record := session.Session{
		ID:          sessionID,
		UserID:      user.ID,
		Username:    user.Username,
		IP:          in.IP,
		UserAgent:   truncate(in.UserAgent, 255),
		AuthVersion: user.AuthVersion,
		CreatedAt:   s.now(),
	}
	if err := s.sessions.Create(ctx, record, session.HashRefresh(pair.RefreshToken)); err != nil {
		_ = s.sessions.Delete(ctx, sessionID)
		return nil, err
	}

	if err := s.users.TouchLogin(ctx, user.ID, in.IP, s.now()); err != nil {
		return nil, err
	}
	s.recordLogin(ctx, user.ID, username, in, true, "登录成功")

	return pair, nil
}

// Refresh 把有效的刷新令牌轮换为新的令牌对。会话记录是权威依据：
// 即使令牌本身尚未过期，已撤销的会话也不能刷新。
//
// 刷新令牌一次性使用：指纹既不是当前令牌、也不在宽限窗口内时，视为被复制后
// 重放，立刻吊销该会话并写入登录审计。
func (s *AuthService) Refresh(ctx context.Context, refreshToken, ip, userAgent string) (*TokenPair, error) {
	claims, err := s.tokens.Parse(refreshToken, jwt.TypeRefresh)
	if err != nil {
		return nil, err
	}

	record, err := s.sessions.Get(ctx, claims.SessionID)
	if err != nil {
		if apperr.Is(err, apperr.ErrUnauthorized) {
			return nil, apperr.ErrTokenInvalid.WithMessage("登录状态已失效，请重新登录")
		}
		// Redis 故障不是"会话失效"：原样上抛，让响应层按 500 记录并暴露为服务器错误。
		return nil, err
	}
	if record.UserID != claims.UserID {
		return nil, apperr.ErrTokenInvalid
	}

	user, err := s.users.FindByID(ctx, claims.UserID)
	if err != nil {
		_ = s.sessions.Delete(ctx, claims.SessionID)
		return nil, apperr.ErrTokenInvalid
	}
	if !user.IsEnabled() {
		_ = s.sessions.Delete(ctx, claims.SessionID)
		return nil, apperr.ErrAccountDisabled
	}
	// 会话必须由当前凭据版本签发。改密/重置/停用之后旧版本会话立即失效，
	// 不依赖 Redis 里的撤销动作是否赶在并发登录之前完成（BE-03）。
	if record.AuthVersion != user.AuthVersion {
		_ = s.sessions.Delete(ctx, claims.SessionID)
		return nil, apperr.ErrTokenInvalid.WithMessage("登录状态已失效，请重新登录")
	}

	pair, err := s.issueTokenPair(user, claims.SessionID)
	if err != nil {
		return nil, err
	}
	if err := s.sessions.RotateRefresh(ctx, claims.SessionID,
		session.HashRefresh(refreshToken), session.HashRefresh(pair.RefreshToken)); err != nil {
		if errors.Is(err, session.ErrRefreshReuse) {
			s.recordLogin(ctx, claims.UserID, claims.Username,
				LoginInput{IP: ip, UserAgent: userAgent}, false, "刷新令牌被重复使用，会话已吊销")
			return nil, apperr.ErrTokenInvalid.WithMessage("登录状态已失效，请重新登录")
		}
		if apperr.Is(err, apperr.ErrUnauthorized) {
			return nil, apperr.ErrTokenInvalid.WithMessage("登录状态已失效，请重新登录")
		}
		return nil, err
	}
	return pair, nil
}

// Logout 撤销所出示访问令牌背后的会话。
func (s *AuthService) Logout(ctx context.Context, sessionID string) error {
	if sessionID == "" {
		return nil
	}
	return s.sessions.Delete(ctx, sessionID)
}

// Profile 返回当前用户的身份信息，供前端 store 使用。
func (s *AuthService) Profile(ctx context.Context, userID int64) (*Profile, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	roles, err := s.users.RolesOfUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	codes := make([]string, 0, len(roles))
	for _, role := range roles {
		codes = append(codes, role.Code)
	}

	// 落地页必须来自该账号实际可见的路由：超管有工作台权限，
	// 只拿到部分页面的角色则落到它自己的第一个页面。
	// 一个可访问页面都没有时返回空串，由前端展示“无可用菜单”；
	// 不能用默认工作台兜底，那个路由对该账号并不存在，跳过去只会 404。
	homePath, err := s.menus.HomePathFor(ctx, userID)
	if err != nil {
		return nil, err
	}

	return &Profile{
		UserID:   user.ID,
		Username: user.Username,
		RealName: user.DisplayName(),
		Nickname: user.Nickname,
		Email:    user.Email,
		Phone:    user.Phone,
		Avatar:   user.Avatar,
		Roles:    codes,
		HomePath: homePath,
	}, nil
}

// UpdateProfile 修改允许用户自助编辑的字段。
func (s *AuthService) UpdateProfile(ctx context.Context, userID int64, nickname, email, phone string) (*Profile, error) {
	if err := s.users.UpdateFields(ctx, userID, map[string]any{
		"nickname": strings.TrimSpace(nickname),
		"email":    strings.TrimSpace(email),
		"phone":    strings.TrimSpace(phone),
	}); err != nil {
		return nil, err
	}
	return s.Profile(ctx, userID)
}

// ChangePassword 校验当前密码、保存新哈希，并撤销全部会话（含当前会话），
// 让所有设备上的登录一并失效。
func (s *AuthService) ChangePassword(ctx context.Context, userID int64, current, next string) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	if !s.hasher.Verify(user.PasswordHash, current) {
		return apperr.ErrPasswordMismatch
	}
	if err := s.hasher.Validate(next); err != nil {
		return err
	}
	if current == next {
		return apperr.ErrSamePassword
	}

	hash, err := s.hasher.Hash(next)
	if err != nil {
		return err
	}
	if err := s.users.UpdatePassword(ctx, userID, hash); err != nil {
		return err
	}
	return s.sessions.DeleteAllForUser(ctx, userID)
}

func (s *AuthService) issueTokenPair(user *model.User, sessionID string) (*TokenPair, error) {
	access, _, err := s.tokens.Issue(user.ID, user.Username, sessionID, jwt.TypeAccess)
	if err != nil {
		return nil, err
	}
	refresh, _, err := s.tokens.Issue(user.ID, user.Username, sessionID, jwt.TypeRefresh)
	if err != nil {
		return nil, err
	}

	return &TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.tokens.AccessTTL().Seconds()),
	}, nil
}

func (s *AuthService) fail(ctx context.Context, userID int64, username string, in LoginInput, message string) {
	if err := s.throttle.Fail(ctx, username, in.IP); err != nil {
		// 限流器故障不能把密码错误变成 500。
		_ = err
	}
	s.recordLogin(ctx, userID, username, in, false, message)
}

func (s *AuthService) recordLogin(ctx context.Context, userID int64, username string, in LoginInput, success bool, message string) {
	entry := &model.LoginLog{
		UserID:    userID,
		Username:  username,
		IP:        in.IP,
		UserAgent: truncate(in.UserAgent, 512),
		Success:   success,
		Message:   message,
		CreatedAt: s.now(),
	}
	// 审计绝不能中断请求链路。
	_ = s.logs.CreateLogin(ctx, entry)
}

func humanizeDuration(d time.Duration) string {
	if d <= 0 {
		return "稍后"
	}
	minutes := int(d.Round(time.Minute).Minutes())
	if minutes <= 1 {
		return "1 分钟"
	}
	return strconv.Itoa(minutes) + " 分钟"
}

func truncate(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}
