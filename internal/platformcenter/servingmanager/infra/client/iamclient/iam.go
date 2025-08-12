package iamclient

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// Cache is the root interface aggregating caching functionalities
func CheckAuth(ctx context.Context, h *common.Header, action string, project *types.UUID) (bool, error) {
	// TODO - 调用IAM的接口，并在需要时转换错误返回
	return false, nil
}
