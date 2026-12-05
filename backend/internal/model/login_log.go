package model

import "time"

// LoginLogPO 登录日志表持久化对象（sys_login_logs）。
type LoginLogPO struct {
	ID        int64     `gorm:"primaryKey;autoIncrement" db:"id"`
	UserID    int64     `gorm:"comment:登录用户ID" db:"user_id"`
	Username  string    `gorm:"type:varchar(64)" db:"username"`
	IP        string    `gorm:"type:varchar(45)" db:"ip"`
	Location  string    `gorm:"type:varchar(128)" db:"location"`
	UserAgent string    `gorm:"type:varchar(256)" db:"user_agent"`
	Status    int8      `gorm:"type:tinyint;not null;comment:1-成功 2-失败" db:"status"`
	Message   string    `gorm:"type:varchar(256)" db:"message"`
	CreatedAt time.Time `gorm:"autoCreateTime" db:"created_at"`
}

func (LoginLogPO) TableName() string { return "sys_login_logs" }
