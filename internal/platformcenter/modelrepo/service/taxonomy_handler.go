package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
)

// GetModelTaxonomy returns a read-only taxonomy tree for front-end consumption.
func (s *ModelRepoService) GetModelTaxonomy(
	ctx context.Context,
	req *pb.GetModelTaxonomyRequest,
) (*pb.GetModelTaxonomyResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}
	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, _, _, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	snapshot := types.GetModelTaxonomySnapshot()
	categories := make([]*pb.ModelTaxonomyCategory, 0, len(snapshot))
	for _, c := range snapshot {
		pbTypes := make([]*pb.ModelTaxonomyType, 0, len(c.Types))
		for _, t := range c.Types {
			usages := make([]string, 0, len(t.Usages))
			usagesZh := make([]string, 0, len(t.Usages))
			for _, u := range t.Usages {
				usages = append(usages, string(u))
				usagesZh = append(usagesZh, types.UsageDisplayZH(u))
			}
			pbTypes = append(pbTypes, &pb.ModelTaxonomyType{
				Type:     convertAPIModelTypeToPB(t.Type),
				Usages:   usages,
				TypeZh:   types.ModelTypeDisplayZH(t.Type),
				UsagesZh: usagesZh,
			})
		}
		categories = append(categories, &pb.ModelTaxonomyCategory{
			Category:   pb.ModelCategory(pb.ModelCategory_value[string(c.Category)]),
			Types:      pbTypes,
			CategoryZh: types.ModelCategoryDisplayZH(c.Category),
		})
	}

	trace.GetLogger(ctx).Infof("GetModelTaxonomy: categories=%d", len(categories))
	return &pb.GetModelTaxonomyResponse{Categories: categories}, nil
}
