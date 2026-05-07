package service

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	"github.com/stretchr/testify/require"
)

func TestGetModelTaxonomy_StableAndNonEmpty(t *testing.T) {
	svc := &ModelRepoService{}

	ctx := context.Background()
	req := &pb.GetModelTaxonomyRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "svc",
			},
		},
	}

	resp1, err := svc.GetModelTaxonomy(ctx, req)
	require.NoError(t, err)
	require.NotNil(t, resp1)
	require.NotEmpty(t, resp1.Categories)

	resp2, err := svc.GetModelTaxonomy(ctx, req)
	require.NoError(t, err)
	require.NotNil(t, resp2)

	// should be stable-sorted: two calls must match
	require.Equal(t, resp1, resp2)

	// sanity: NLP/LLM/text-generation should exist (core path)
	found := false
	for _, c := range resp1.Categories {
		if c.GetCategory() != pb.ModelCategory_NLP {
			continue
		}
		for _, ty := range c.Types {
			if ty.GetType() != pb.ModelType_LLM {
				continue
			}
			for i, u := range ty.Usages {
				require.Equal(t, types.UsageDisplayZH(types.Usage(u)), ty.UsagesZh[i])
				if u == string(types.UsageTextGeneration) {
					found = true
					require.NotEmpty(t, ty.GetTypeZh())
					require.NotEmpty(t, c.GetCategoryZh())
					break
				}
			}
		}
	}
	require.True(t, found, "expected NLP->LLM contains text-generation usage")
}
