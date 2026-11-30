// Package repository 是唯一直接访问数据库的层。它对外暴露语义明确的方法
// （每个查询一个），且从不把 *gorm.DB 泄露给调用方，因此服务层与 ORM
// 保持独立。
package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
)

// tableNames 保存带前缀的完整表名。它们在启动时从 GORM 的命名策略推导一次，
// 供手写 join 复用——手写 join 无法依赖 ORM 的自动加前缀。
type tableNames struct {
	users         string
	roles         string
	menus         string
	userRoles     string
	roleMenus     string
	loginLogs     string
	operationLogs string
}

// Base 承载每个仓储共享的依赖。
type Base struct {
	db     *gorm.DB
	tables tableNames
	prefix string
}

// NewBase 构造仓储基座，从 GORM schema 解析出带前缀的表名，
// 让 DB_TABLE_PREFIX 配置在所有地方都生效。
func NewBase(db *gorm.DB) Base {
	tables := tableNames{}
	assign := func(target *string, value any) {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(value); err != nil {
			panic(fmt.Sprintf("repository: resolve table name: %v", err))
		}
		*target = stmt.Schema.Table
	}
	assign(&tables.users, &model.User{})
	assign(&tables.roles, &model.Role{})
	assign(&tables.menus, &model.Menu{})
	assign(&tables.userRoles, &model.UserRole{})
	assign(&tables.roleMenus, &model.RoleMenu{})
	assign(&tables.loginLogs, &model.LoginLog{})
	assign(&tables.operationLogs, &model.OperationLog{})

	prefix := ""
	if strategy, ok := db.Config.NamingStrategy.(schema.NamingStrategy); ok {
		prefix = strategy.TablePrefix
	}
	return Base{db: db, tables: tables, prefix: prefix}
}

// WithTx 返回绑定到事务的基座副本。
func (b Base) WithTx(tx *gorm.DB) Base {
	return Base{db: tx, tables: b.tables, prefix: b.prefix}
}

// Transaction 在数据库事务中执行 fn，出错时回滚。
func (b Base) Transaction(ctx context.Context, fn func(tx Base) error) error {
	return b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(b.WithTx(tx))
	})
}

// DB 把请求作用域的 GORM 句柄暴露给 repository 的子包。
func (b Base) DB(ctx context.Context) *gorm.DB { return b.db.WithContext(ctx) }

// Tables 把解析好的表名暴露给 repository 的子包。
func (b Base) Tables() tableNames { return b.tables }

// Table 给没有模型的业务表（例如 seed 记账表）加前缀，
// 使用与有模型的表相同的命名策略。
func (b Base) Table(name string) string { return b.prefix + name }

// translate 把 GORM 错误转换成应用错误。
func translate(err error, notFound *apperr.Error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if notFound != nil {
			return notFound
		}
		return apperr.ErrNotFound
	}
	return apperr.ErrInternal.Wrap(err)
}

// hasSQLState 报告 err 是否携带给定的 PostgreSQL SQLSTATE。
func hasSQLState(err error, code string) bool {
	if err == nil {
		return false
	}
	type sqlState interface{ SQLState() string }
	var state sqlState
	if errors.As(err, &state) {
		return state.SQLState() == code
	}
	return false
}

// isUniqueViolation 报告 err 是否为 PostgreSQL 唯一约束冲突
// （SQLSTATE 23505）。
func isUniqueViolation(err error) bool { return hasSQLState(err, "23505") }

// Page 是仓储理解的分页窗口。
type Page struct {
	Offset int
	Limit  int
}

// Normalize 把窗口收敛到合理边界。
func (p Page) Normalize() Page {
	if p.Limit <= 0 {
		p.Limit = 20
	}
	if p.Limit > 200 {
		p.Limit = 200
	}
	if p.Offset < 0 {
		p.Offset = 0
	}
	return p
}
