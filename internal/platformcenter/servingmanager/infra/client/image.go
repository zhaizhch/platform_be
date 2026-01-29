package client

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbimage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"

	grpcCodes "google.golang.org/grpc/codes"
)

// GetImageFQIN resolves a platform image UUID to pullable FQIN.
func (c *realExternalClient) GetImageFQIN(
	ctx context.Context,
	h *common.Header,
	imageID types.UUID,
) (string, error) {
	if c.platformConn == nil {
		return "", api.NewErrInternalWithMessage("platform connection is not available")
	}

	imageClient := pbimage.NewImageServiceClient(c.platformConn)
	resp, err := imageClient.GetImageFQIN(ctx, &pbimage.GetImageFQINRequest{
		Header: h,
		Id:     imageID.String(),
	})
	if err != nil {
		// gRPC error is converted to RPCError by client interceptor (if installed).
		if rpcErr := errors.AsRPCError(err); rpcErr != nil {
			switch rpcErr.RPCCode {
			case grpcCodes.PermissionDenied, grpcCodes.Unauthenticated:
				return "", fmt.Errorf("%w: %s", api.ErrPermissionDenied, rpcErr.Message)
			case grpcCodes.NotFound, grpcCodes.InvalidArgument, grpcCodes.FailedPrecondition:
				return "", api.NewErrValidation(
					"serving_config.custom_backend.runtime_image",
					rpcErr.Message,
				)
			}
		}
		return "", api.NewErrInternal(err)
	}

	return resp.GetFqin(), nil
}
