package model

import "time"

// OperationLogPO 操作日志表持久化对象（sys_operation_logs）。
type OperationLogPO struct {
	ID             int64     `gorm:"primaryKey;autoIncrement" db:"id"`
	UserID         int64     `gorm:"comment:操作用户ID" db:"user_id"`
	Username       string    `gorm:"type:varchar(64)" db:"username"`
	Method         string    `gorm:"type:varchar(16);not null" db:"method"`
	Path           string    `gorm:"type:varchar(256);not null" db:"path"`
	IP             string    `gorm:"type:varchar(45)" db:"ip"`
	UserAgent      string    `gorm:"type:varchar(256)" db:"user_agent"`
	RequestBody    string    `gorm:"type:text" db:"request_body"`
	ResponseStatus int       `gorm:"comment:HTTP响应状态码" db:"response_status"`
	LatencyMs      int       `gorm:"comment:请求耗时(毫秒)" db:"latency_ms"`
	CreatedAt      time.Time `gorm:"autoCreateTime;not null" db:"created_at"`
}

func (OperationLogPO) TableName() string { return "sys_operation_logs" }
