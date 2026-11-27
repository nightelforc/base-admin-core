package migrate

import (
	"context"
	"fmt"
)

// NotReadyError 表示数据库 schema 与当前二进制期望的不一致：有迁移没应用、
// 已应用文件被改、或本地文件被删。调用方可以用 errors.As 取到明细。
type NotReadyError struct {
	State State
}

func (e *NotReadyError) Error() string {
	return "migrate: database schema is not up to date (" + e.State.Summary() + ")"
}

// Summary 返回一行计数，供日志、错误信息与 CLI 共用，避免各处各写一种格式。
func (s State) Summary() string {
	return fmt.Sprintf("pending=%d modified=%d missing=%d",
		len(s.Pending), len(s.Modified), len(s.Missing))
}

// Check 是部署前的只读自检：本地迁移必须全部应用，且已应用文件没有漂移。
// 它不建表、不加锁、不写数据；不一致时返回 *NotReadyError，其余错误原样返回。
//
// 与 Status 的区别是它带结论：Status 给报告，Check 给“能不能发布”。服务进程
// 不调用它——发布顺序由流水线保证；它供 `migrate check` 与外部发布前置检查使用。
func Check(ctx context.Context, opts Options) error {
	state, err := Status(ctx, opts)
	if err != nil {
		return err
	}
	if state.UpToDate() {
		return nil
	}
	return &NotReadyError{State: state}
}
