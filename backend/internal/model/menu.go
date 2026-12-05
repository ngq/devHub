package model

import (
	"time"

	"gorm.io/gorm"
)

// MenuPO 菜单表持久化对象（sys_menus）。
type MenuPO struct {
	ID        int64          `gorm:"primaryKey;autoIncrement" db:"id"`
	ParentID  int64          `gorm:"default:0;comment:父级ID, 0为顶级" db:"parent_id"`
	Name      string         `gorm:"type:varchar(64);not null" db:"name"`
	Path      string         `gorm:"type:varchar(256)" db:"path"`
	Component string         `gorm:"type:varchar(256)" db:"component"`
	Redirect  string         `gorm:"type:varchar(256)" db:"redirect"`
	Icon      string         `gorm:"type:varchar(64)" db:"icon"`
	Sort      int            `gorm:"default:0" db:"sort"`
	Type      int8           `gorm:"type:tinyint;not null;comment:1-目录 2-菜单 3-按钮" db:"type"`
	Visible   int8           `gorm:"type:tinyint;default:1;comment:1-显示 2-隐藏" db:"visible"`
	Status    int8           `gorm:"type:tinyint;default:1;comment:1-正常 2-禁用" db:"status"`
	CreatedAt time.Time      `gorm:"autoCreateTime" db:"created_at"`
	UpdatedAt time.Time      `gorm:"autoUpdateTime" db:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" db:"deleted_at"`
	Children  []MenuPO       `gorm:"-" db:"-"`
}

func (MenuPO) TableName() string { return "sys_menus" }
