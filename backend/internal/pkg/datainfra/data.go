// Package datainfra 封装所有持久化依赖，提供统一的数据库与 Casbin 访问入口。
package datainfra

import (
	"context"
	"os"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	po "github.com/ngq/admin-platform/internal/model"
	datacontract "github.com/ngq/gorp/framework/contract/data"
	"gorm.io/gorm"
)

// defaultCasbinRBACModel 内置默认 RBAC 模型定义，当外部配置文件不存在时作为高可用兜底。
const defaultCasbinRBACModel = `
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.sub, p.sub) && r.obj == p.obj && r.act == p.act
`

type gormDBWrapper struct {
	db *gorm.DB
}

func (w *gormDBWrapper) WithContext(ctx context.Context) any {
	return w.db.WithContext(ctx)
}

// Data 数据层基础设施，封装所有持久化依赖。
type Data struct {
	db     datacontract.GormDB
	rawDB  *gorm.DB
	Casbin *casbin.SyncedEnforcer
}

// NewData 创建数据层实例，初始化 GORM 适配器并创建 Casbin 同步执行器。
func NewData(db *gorm.DB, modelPath ...string) *Data {
	adapter, err := gormadapter.NewAdapterByDBWithCustomTable(db, &po.CasbinRulePO{})
	if err != nil {
		panic("failed to create casbin adapter: " + err.Error())
	}

	var enforcer *casbin.SyncedEnforcer
	customPath := "config/casbin_model.conf"
	if len(modelPath) > 0 && modelPath[0] != "" {
		customPath = modelPath[0]
	}

	if _, statErr := os.Stat(customPath); statErr == nil {
		enforcer, err = casbin.NewSyncedEnforcer(customPath, adapter)
	} else {
		m, modelErr := model.NewModelFromString(defaultCasbinRBACModel)
		if modelErr != nil {
			panic("failed to parse default casbin model: " + modelErr.Error())
		}
		enforcer, err = casbin.NewSyncedEnforcer(m, adapter)
	}
	if err != nil {
		panic("failed to create casbin synced enforcer: " + err.Error())
	}

	_ = enforcer.LoadPolicy()

	return &Data{
		db:     &gormDBWrapper{db: db},
		rawDB:  db,
		Casbin: enforcer,
	}
}

// DB 返回绑定 context 的数据库连接。
func (d *Data) DB(ctx context.Context) *gorm.DB {
	return d.db.WithContext(ctx).(*gorm.DB)
}

// RawDB 返回原始数据库连接（不绑定 context）。
func (d *Data) RawDB() *gorm.DB {
	return d.rawDB
}

// WithTx returns a transaction-scoped copy without changing the shared connection.
func (d *Data) WithTx(tx *gorm.DB) *Data {
	return &Data{db: &gormDBWrapper{db: tx}, rawDB: tx, Casbin: d.Casbin}
}
