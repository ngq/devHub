package model

import (
	"time"

	"gorm.io/gorm"
)

// AdminUserPO 管理员用户表持久化对象（sys_users）。
type AdminUserPO struct {
	ID          int64          `gorm:"primaryKey;autoIncrement" db:"id"`
	Username    string         `gorm:"type:varchar(64);uniqueIndex;not null" db:"username"`
	Password    string         `gorm:"type:varchar(128);not null" db:"password"`
	Nickname    string         `gorm:"type:varchar(64)" db:"nickname"`
	DeptID      int64          `gorm:"default:0;index" db:"dept_id"`
	DeptName    string         `gorm:"-" db:"-"`
	Email       string         `gorm:"type:varchar(128)" db:"email"`
	Phone       string         `gorm:"type:varchar(20)" db:"phone"`
	Avatar      string         `gorm:"type:varchar(256)" db:"avatar"`
	Status      int8           `gorm:"type:tinyint;default:1;comment:1-正常 2-禁用 3-锁定" db:"status"`
	LastLoginAt *time.Time     `gorm:"type:datetime" db:"last_login_at"`
	LastLoginIP string         `gorm:"type:varchar(45)" db:"last_login_ip"`
	CreatedAt   time.Time      `gorm:"autoCreateTime" db:"created_at"`
	UpdatedAt   time.Time      `gorm:"autoUpdateTime" db:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" db:"deleted_at"`
	Roles       []RolePO       `gorm:"many2many:sys_user_roles;foreignKey:ID;joinForeignKey:user_id;References:ID;joinReferences:role_id" db:"-"`
}

func (AdminUserPO) TableName() string { return "sys_users" }

// UserRolePO 用户-角色关联表持久化对象（sys_user_roles）。
type UserRolePO struct {
	UserID int64 `gorm:"primaryKey" db:"user_id"`
	RoleID int64 `gorm:"primaryKey" db:"role_id"`
}

func (UserRolePO) TableName() string { return "sys_user_roles" }
