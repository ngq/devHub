package model

import (
	"time"

	"gorm.io/gorm"
)

// SysParamPO 系统参数表持久化对象（sys_params）。
type SysParamPO struct {
	ID          int64          `gorm:"primaryKey;autoIncrement" db:"id"`
	Key         string         `gorm:"type:varchar(128);uniqueIndex;not null" db:"key"`
	Value       string         `gorm:"type:text" db:"value"`
	Category    string         `gorm:"type:varchar(64);index" db:"category"`
	Description string         `gorm:"type:varchar(256)" db:"description"`
	Status      int8           `gorm:"type:tinyint;default:1;comment:1-正常 2-禁用" db:"status"`
	CreatedAt   time.Time      `gorm:"autoCreateTime" db:"created_at"`
	UpdatedAt   time.Time      `gorm:"autoUpdateTime" db:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" db:"deleted_at"`
}

func (SysParamPO) TableName() string { return "sys_params" }
