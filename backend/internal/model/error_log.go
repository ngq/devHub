package model

import "time"

// ErrorLogPO 错误日志表持久化对象（sys_error_logs）。
type ErrorLogPO struct {
	ID           int64     `gorm:"primaryKey;autoIncrement" db:"id"`
	UserID       int64     `gorm:"comment:关联用户ID" db:"user_id"`
	Username     string    `gorm:"type:varchar(64)" db:"username"`
	Method       string    `gorm:"type:varchar(16)" db:"method"`
	Path         string    `gorm:"type:varchar(256)" db:"path"`
	ErrorMessage string    `gorm:"type:text" db:"error_message"`
	Stack        string    `gorm:"type:text" db:"stack"`
	Status       int8      `gorm:"type:tinyint;default:1;comment:1-未处理 2-已处理" db:"status"`
	CreatedAt    time.Time `gorm:"autoCreateTime" db:"created_at"`
	UpdatedAt    time.Time `gorm:"autoUpdateTime" db:"updated_at"`
}

func (ErrorLogPO) TableName() string { return "sys_error_logs" }
