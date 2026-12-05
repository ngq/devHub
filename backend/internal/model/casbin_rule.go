package model

// CasbinRulePO Casbin 策略规则持久化对象（casbin_rule）。
type CasbinRulePO struct {
	ID    int64  `gorm:"primaryKey;autoIncrement;column:id"`
	PType string `gorm:"type:varchar(12);column:ptype"`
	V0    string `gorm:"type:varchar(100);column:v0"`
	V1    string `gorm:"type:varchar(100);column:v1"`
	V2    string `gorm:"type:varchar(100);column:v2"`
	V3    string `gorm:"type:varchar(100);column:v3"`
	V4    string `gorm:"type:varchar(100);column:v4"`
	V5    string `gorm:"type:varchar(100);column:v5"`
}

func (CasbinRulePO) TableName() string { return "casbin_rule" }
