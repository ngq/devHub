package setup

import "github.com/google/wire"

// ProviderSet 初始化引导模块 Wire 依赖集合。
var ProviderSet = wire.NewSet(
	NewService,
	NewHandler,
)
