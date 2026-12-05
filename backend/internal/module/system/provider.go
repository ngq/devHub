package system

import "github.com/google/wire"

// ProviderSet 系统模块 Wire 依赖集合。
var ProviderSet = wire.NewSet(
	NewParamStore,
	NewSystemQuery,
	NewParamHandler,
	NewSystemHandler,
)
