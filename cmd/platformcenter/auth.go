package main

import (
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/authn"
)

func authFuncBuilder(comps components.PlatformComponents) (authn.AuthFunc, error) {
	// do auth related initialization
	if err := authn.Init(comps.GetDB()); err != nil {
		return nil, err
	}
	// 实现认证相关的逻辑
	return authn.ValidateAuth, nil
}
