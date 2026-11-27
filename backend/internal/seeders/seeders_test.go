package seeders

import (
	"testing"

	"github.com/nightelforc/base-admin-core/backend/pkg/seed"
)

// 注册表本身必须合法：名称唯一、Run 非空。执行器会在跑任何 seeder 之前再校验
// 一次，这个测试让 CI/本地编译期就能发现注册错误。
func TestAllSeedersAreValid(t *testing.T) {
	t.Parallel()

	if err := seed.Validate(All); err != nil {
		t.Fatalf("seeders.All is invalid: %v", err)
	}
}
