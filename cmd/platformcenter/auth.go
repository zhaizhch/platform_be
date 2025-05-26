package main

import (
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/authn"
)

func authFuncBuilder(components.PlatformComponents) (authn.AuthFunc, error) {
	//实现认证相关的逻辑
	return nil, nil
}
