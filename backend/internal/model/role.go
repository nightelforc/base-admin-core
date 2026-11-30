package model

import (
	"time"

	"gorm.io/gorm"
)

// Role 是挂到用户和菜单上的具名权限集合。
type Role struct {
	ID          int64          `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Code        string         `gorm:"column:code;size:64;not null" json:"code"`
	Name        string         `gorm:"column:name;size:64;not null" json:"name"`
	Description string         `gorm:"column:description;size:255;not null;default:''" json:"description"`
	Sort        int            `gorm:"column:sort;not null;default:0" json:"sort"`
	Status      int16          `gorm:"column:status;not null;default:1" json:"status"`
	BuiltIn     bool           `gorm:"column:built_in;not null;default:false" json:"builtIn"`
	CreatedAt   time.Time      `gorm:"column:created_at;not null" json:"createdAt"`
	UpdatedAt   time.Time      `gorm:"column:updated_at;not null" json:"updatedAt"`
	DeletedAt   gorm.DeletedAt `gorm:"column:deleted_at" json:"-"`
}

// IsBuiltIn 判断角色是否由 seeder 维护。内置角色是权限模型的锚点：
// 不可删除、code 只读，只有展示字段可以改。
func (r *Role) IsBuiltIn() bool { return r.BuiltIn }

// IsSuperAdmin 判断该角色是否绕过权限校验。
func (r *Role) IsSuperAdmin() bool { return r.Code == RoleCodeSuperAdmin }

// UserRole 把账号和角色关联起来。
type UserRole struct {
	UserID    int64     `gorm:"column:user_id;primaryKey" json:"userId"`
	RoleID    int64     `gorm:"column:role_id;primaryKey" json:"roleId"`
	CreatedAt time.Time `gorm:"column:created_at;not null" json:"createdAt"`
}

// RoleMenu 把角色和菜单（页面与权限按钮）关联起来。
type RoleMenu struct {
	RoleID    int64     `gorm:"column:role_id;primaryKey" json:"roleId"`
	MenuID    int64     `gorm:"column:menu_id;primaryKey" json:"menuId"`
	CreatedAt time.Time `gorm:"column:created_at;not null" json:"createdAt"`
}
