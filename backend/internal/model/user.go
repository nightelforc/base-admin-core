package model

import (
	"time"

	"gorm.io/gorm"
)

// User 是一个管理员账号。
//
// 已删除的行保留其用户名（唯一索引是 deleted_at IS NULL 上的部分索引），
// 因此删除后的账号可以用同一个用户名重建。
type User struct {
	ID           int64          `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Username     string         `gorm:"column:username;size:64;not null" json:"username"`
	PasswordHash string         `gorm:"column:password_hash;size:255;not null" json:"-"`
	AuthVersion  int64          `gorm:"column:auth_version;not null;default:0" json:"-"`
	Nickname     string         `gorm:"column:nickname;size:64;not null;default:''" json:"nickname"`
	Email        string         `gorm:"column:email;size:128;not null;default:''" json:"email"`
	Phone        string         `gorm:"column:phone;size:32;not null;default:''" json:"phone"`
	Avatar       string         `gorm:"column:avatar;size:512;not null;default:''" json:"avatar"`
	Remark       string         `gorm:"column:remark;size:255;not null;default:''" json:"remark"`
	Status       int16          `gorm:"column:status;not null;default:1" json:"status"`
	LastLoginAt  *time.Time     `gorm:"column:last_login_at" json:"lastLoginAt"`
	LastLoginIP  string         `gorm:"column:last_login_ip;size:45;not null;default:''" json:"lastLoginIp"`
	CreatedAt    time.Time      `gorm:"column:created_at;not null" json:"createdAt"`
	UpdatedAt    time.Time      `gorm:"column:updated_at;not null" json:"updatedAt"`
	DeletedAt    gorm.DeletedAt `gorm:"column:deleted_at" json:"-"`
}

// IsEnabled 报告该账号是否允许登录。
func (u *User) IsEnabled() bool { return u.Status == StatusEnabled }

// DisplayName 返回昵称，昵称为空时回落到用户名。
func (u *User) DisplayName() string {
	if u.Nickname != "" {
		return u.Nickname
	}
	return u.Username
}
