package service

import (
	"context"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
	"github.com/nightelforc/base-admin-core/backend/pkg/password"
)

// recordingRevoker 记录被要求踢下线的账号，避免测试依赖真实 Redis。
type recordingRevoker struct {
	userID int64
	calls  int
}

func (r *recordingRevoker) DeleteAllForUser(_ context.Context, userID int64) error {
	r.userID = userID
	r.calls++
	return nil
}

func testHasher() *password.Hasher {
	return password.NewHasher(password.Options{Cost: bcrypt.MinCost, MinLength: 8})
}

func createUserForTest(t *testing.T, h *integrationHarness, svc *UserService, plain string) int64 {
	t.Helper()
	role := newTestRole(t, h.tx, "cred")
	id, err := svc.Create(context.Background(), Actor{SuperAdmin: true}, CreateUserInput{
		Username: newTestUsername(),
		Password: plain,
		Status:   model.StatusEnabled,
		RoleIDs:  []int64{role.ID},
	})
	if err != nil {
		t.Fatalf("create test account: %v", err)
	}
	return id
}

// TestCompareAndSwapPasswordHashRejectsStaleDigest 复刻 BE-03 的登录 rehash 竞态：
// 登录已经用旧密码验密，期间密码被重置；此时登录侧基于旧摘要的写回必须失败，
// 不能把刚写入的新密码覆盖回旧密码。
func TestCompareAndSwapPasswordHashRejectsStaleDigest(t *testing.T) {
	h := newIntegrationHarness(t)
	ctx := context.Background()
	hasher := testHasher()
	id := createUserForTest(t, h, h.service, "OldPassw0rd!")

	loginSnapshot, err := h.users.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("load account for login: %v", err)
	}

	// 并发重置：新密码先落库，版本号同时递增。
	newHash, err := hasher.Hash("NewPassw0rd!")
	if err != nil {
		t.Fatalf("hash new password: %v", err)
	}
	if err := h.users.UpdatePassword(ctx, id, newHash); err != nil {
		t.Fatalf("reset password: %v", err)
	}

	// 登录侧拿着旧摘要做透明 rehash 并尝试写回：条件更新必须返回 false。
	staleDigest, err := hasher.Rehash("OldPassw0rd!")
	if err != nil {
		t.Fatalf("rehash old password: %v", err)
	}
	updated, err := h.users.CompareAndSwapPasswordHash(ctx, id, loginSnapshot.PasswordHash, staleDigest)
	if err != nil {
		t.Fatalf("compare-and-swap: %v", err)
	}
	if updated {
		t.Fatal("stale login overwrote the reset password")
	}

	after, err := h.users.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("reload account: %v", err)
	}
	if after.PasswordHash != newHash {
		t.Fatal("stored hash is not the reset password hash")
	}
	if after.AuthVersion != loginSnapshot.AuthVersion+1 {
		t.Fatalf("auth_version = %d, want %d", after.AuthVersion, loginSnapshot.AuthVersion+1)
	}
	if !hasher.Verify(after.PasswordHash, "NewPassw0rd!") {
		t.Fatal("new password does not verify after the race")
	}
	if hasher.Verify(after.PasswordHash, "OldPassw0rd!") {
		t.Fatal("old password still verifies after the race")
	}
}

// TestUpdatePasswordBumpsAuthVersion 钉住"密码与版本号同一条 UPDATE"：
// 版本必须递增，旧会话才会在鉴权时被拒绝。
func TestUpdatePasswordBumpsAuthVersion(t *testing.T) {
	h := newIntegrationHarness(t)
	ctx := context.Background()
	hasher := testHasher()
	id := createUserForTest(t, h, h.service, "OldPassw0rd!")

	before, err := h.users.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("load account: %v", err)
	}
	newHash, err := hasher.Hash("NewPassw0rd!")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if err := h.users.UpdatePassword(ctx, id, newHash); err != nil {
		t.Fatalf("update password: %v", err)
	}

	after, err := h.users.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("reload account: %v", err)
	}
	if after.AuthVersion != before.AuthVersion+1 {
		t.Fatalf("auth_version = %d, want %d", after.AuthVersion, before.AuthVersion+1)
	}
}

// TestResetPasswordBumpsAuthVersionAndRevokesSessions 覆盖管理员重置密码：
// 版本号递增 + 会话清理都要发生。
func TestResetPasswordBumpsAuthVersionAndRevokesSessions(t *testing.T) {
	h := newIntegrationHarness(t)
	ctx := context.Background()
	hasher := testHasher()
	revoker := &recordingRevoker{}
	svc := NewUserService(h.users, nil, hasher, revoker)

	id := createUserForTest(t, h, h.service, "OldPassw0rd!")
	before, err := h.users.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("load account: %v", err)
	}

	if err := svc.ResetPassword(ctx, Actor{SuperAdmin: true}, id, "Reset0Pass!"); err != nil {
		t.Fatalf("reset password: %v", err)
	}

	after, err := h.users.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("reload account: %v", err)
	}
	if after.AuthVersion != before.AuthVersion+1 {
		t.Fatalf("auth_version = %d, want %d", after.AuthVersion, before.AuthVersion+1)
	}
	if !hasher.Verify(after.PasswordHash, "Reset0Pass!") {
		t.Fatal("reset password does not verify")
	}
	if revoker.calls != 1 || revoker.userID != id {
		t.Fatalf("session revoke calls = %d user = %d, want 1 and %d", revoker.calls, revoker.userID, id)
	}
}

// TestDisableAndEnableBumpAuthVersion 覆盖停用/恢复启用：两个方向都要递增，
// 防止在会话清理之后并发写入的旧版本会话"复活"。
func TestDisableAndEnableBumpAuthVersion(t *testing.T) {
	h := newIntegrationHarness(t)
	ctx := context.Background()
	revoker := &recordingRevoker{}
	svc := NewUserService(h.users, nil, testHasher(), revoker)

	id := createUserForTest(t, h, h.service, "OldPassw0rd!")
	before, err := h.users.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("load account: %v", err)
	}

	if err := svc.SetStatus(ctx, 424242, id, model.StatusDisabled); err != nil {
		t.Fatalf("disable account: %v", err)
	}
	disabled, err := h.users.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("reload disabled account: %v", err)
	}
	if disabled.Status != model.StatusDisabled || disabled.AuthVersion != before.AuthVersion+1 {
		t.Fatalf("status = %d version = %d, want disabled and %d", disabled.Status, disabled.AuthVersion, before.AuthVersion+1)
	}

	if err := svc.SetStatus(ctx, 424242, id, model.StatusEnabled); err != nil {
		t.Fatalf("enable account: %v", err)
	}
	enabled, err := h.users.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("reload enabled account: %v", err)
	}
	if enabled.Status != model.StatusEnabled || enabled.AuthVersion != before.AuthVersion+2 {
		t.Fatalf("status = %d version = %d, want enabled and %d", enabled.Status, enabled.AuthVersion, before.AuthVersion+2)
	}
}
