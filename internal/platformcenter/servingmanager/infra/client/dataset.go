package client

import (
	"context"
	"fmt"

	localerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbdataset "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"

	grpcCodes "google.golang.org/grpc/codes"
)

// PrecheckDatasetVersions 调用 DatasetManager.BatchGetVersions，与训练 CheckDatasetStatus 对齐。
func (c *realExternalClient) PrecheckDatasetVersions(
	ctx context.Context,
	h *common.Header,
	refs []api.DatasetVersionRef,
) error {
	if len(refs) == 0 {
		return nil
	}
	if c.platformConn == nil {
		return api.NewErrInternalWithMessage("platform connection is not available")
	}

	versionIDs, wantDatasetByVersion := nonZeroDatasetVersionIndex(refs)
	if len(versionIDs) == 0 {
		return nil
	}

	dsClient := pbdataset.NewDatasetManagerServiceClient(c.platformConn)
	logger := trace.GetLogger(ctx)
	logger.Debugw("[DatasetManager] batch get versions", "count", len(versionIDs))

	resp, err := dsClient.BatchGetVersions(ctx, &pbdataset.BatchGetVersionsRequest{
		Header:    h,
		VersionId: versionIDs,
	})
	if err != nil {
		logger.Errorw("[DatasetManager] batch get versions failed", "error", err)
		return mapDatasetGRPCError(err)
	}

	if err := validateBatchDatasetResponse(resp.GetVersionsBasic(), versionIDs, wantDatasetByVersion); err != nil {
		return err
	}
	return nil
}

func nonZeroDatasetVersionIndex(refs []api.DatasetVersionRef) ([]string, map[string]string) {
	versionIDs := make([]string, 0, len(refs))
	wantDatasetByVersion := make(map[string]string, len(refs))
	for i := range refs {
		r := &refs[i]
		if r.IsZero() {
			continue
		}
		vid := r.Revision.String()
		versionIDs = append(versionIDs, vid)
		wantDatasetByVersion[vid] = r.ID.String()
	}
	return versionIDs, wantDatasetByVersion
}

func mapDatasetGRPCError(err error) error {
	if rpcErr := localerrors.AsRPCError(err); rpcErr != nil {
		switch rpcErr.RPCCode {
		case grpcCodes.PermissionDenied, grpcCodes.Unauthenticated:
			return fmt.Errorf("%w: %s", api.ErrPermissionDenied, rpcErr.Message)
		case grpcCodes.InvalidArgument, grpcCodes.NotFound, grpcCodes.FailedPrecondition:
			return api.NewErrValidation("serving_config.dataset_refs", rpcErr.Message)
		}
	}
	return api.NewErrInternal(err)
}

func validateBatchDatasetResponse(
	basics []*pbdataset.DatasetVersionBasic,
	versionIDs []string,
	wantDatasetByVersion map[string]string,
) error {
	if len(basics) != len(versionIDs) {
		return api.NewErrValidation(
			"serving_config.dataset_refs",
			"dataset version count mismatch or inaccessible version",
		)
	}

	seen := make(map[string]struct{}, len(basics))
	for _, vb := range basics {
		if err := recordOneDatasetBasic(vb, wantDatasetByVersion, seen); err != nil {
			return err
		}
	}

	for _, vid := range versionIDs {
		if _, ok := seen[vid]; !ok {
			return api.NewErrValidation(
				"serving_config.dataset_refs",
				"dataset version not found or no permission",
			)
		}
	}
	return nil
}

func recordOneDatasetBasic(
	vb *pbdataset.DatasetVersionBasic,
	wantDatasetByVersion map[string]string,
	seen map[string]struct{},
) error {
	if vb == nil {
		return api.NewErrValidation("serving_config.dataset_refs", "empty dataset version in response")
	}
	vid := vb.GetId()
	if vid == "" {
		return api.NewErrValidation("serving_config.dataset_refs", "empty version id in response")
	}
	if _, ok := seen[vid]; ok {
		return api.NewErrValidation("serving_config.dataset_refs", "duplicate version in response")
	}
	seen[vid] = struct{}{}

	wantDS, ok := wantDatasetByVersion[vid]
	if !ok {
		return api.NewErrValidation("serving_config.dataset_refs", "unexpected dataset version in response")
	}
	if vb.GetDatasetId() != wantDS {
		return api.NewErrValidation(
			"serving_config.dataset_refs",
			"dataset id does not match the requested version",
		)
	}
	return nil
}
