package model

import "time"

// ButtonPO 按钮权限表持久化对象（sys_buttons）。
type ButtonPO struct {
	ID          int64     `gorm:"primaryKey;autoIncrement" db:"id"`
	MenuID      int64     `gorm:"not null;uniqueIndex:idx_menu_button_code" db:"menu_id"`
	Name        string    `gorm:"type:varchar(64);not null" db:"name"`
	Code        string    `gorm:"type:varchar(64);not null;uniqueIndex:idx_menu_button_code" db:"code"`
	Description string    `gorm:"type:varchar(256)" db:"description"`
	CreatedAt   time.Time `gorm:"autoCreateTime" db:"created_at"`
	UpdatedAt   time.Time `gorm:"autoUpdateTime" db:"updated_at"`
}

func (ButtonPO) TableName() string { return "sys_buttons" }
