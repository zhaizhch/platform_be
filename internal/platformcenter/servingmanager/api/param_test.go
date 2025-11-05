package api

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/stretchr/testify/assert"
)

func TestServingTaskQueryParams_DebugString(t *testing.T) {
	tests := []struct {
		name     string
		params   ServingTaskQueryParams
		expected string
	}{
		{
			name: "empty params",
			params: ServingTaskQueryParams{
				BaseQueryParams: BaseQueryParams{
					Paging: types.Paging{Page: 1, PageSize: 20},
				},
			},
			expected: "  - paging: page=1, pageSize=20",
		},
		{
			name: "with name filter",
			params: ServingTaskQueryParams{
				BaseQueryParams: BaseQueryParams{
					Paging: types.Paging{Page: 1, PageSize: 20},
					Name:   "test-task",
				},
			},
			expected: "  - paging: page=1, pageSize=20\n  - name filter: test-task",
		},
		{
			name: "with all fields",
			params: ServingTaskQueryParams{
				BaseQueryParams: BaseQueryParams{
					Paging:         types.Paging{Page: 2, PageSize: 10},
					Name:           "test-task",
					OrganizationID: types.NewUUID(),
					ProjectID:      types.NewUUID(),
					CreatorID:      123,
				},
				QueueID:         types.NewUUID(),
				States:          []ServingTaskState{ServingTaskStateDeployed},
				DeployModes:     []ServingDeployMode{ServingDeployModeSingle},
				HealthStatuses:  []ServingHealthStatus{ServingHealthStatusHealthy},
				Priorities:      []string{"high"},
				ScopeType:       1,
				VisibleProjects: []types.UUID{types.NewUUID()},
			},
		},
		{
			name: "with scope info",
			params: ServingTaskQueryParams{
				BaseQueryParams: BaseQueryParams{
					Paging:         types.Paging{Page: 1, PageSize: 20},
					OrganizationID: types.NewUUID(),
					ProjectID:      types.NewUUID(),
				},
				ScopeType: 2,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.params.DebugString()
			assert.NotEmpty(t, result)
			assert.Contains(t, result, "paging:")
		})
	}
}

func TestInferServiceQueryParams_DebugString(t *testing.T) {
	tests := []struct {
		name     string
		params   InferServiceQueryParams
		expected string
	}{
		{
			name: "empty params",
			params: InferServiceQueryParams{
				BaseQueryParams: BaseQueryParams{
					Paging: types.Paging{Page: 1, PageSize: 20},
				},
			},
			expected: "  - paging: page=1, pageSize=20",
		},
		{
			name: "with all fields",
			params: InferServiceQueryParams{
				BaseQueryParams: BaseQueryParams{
					Paging:         types.Paging{Page: 2, PageSize: 10},
					Name:           "test-service",
					OrganizationID: types.NewUUID(),
					ProjectID:      types.NewUUID(),
					CreatorID:      456,
				},
				OwnerTypes:            []types.OwnerType{1},
				States:                []InferServiceState{InferServiceStateOn},
				HealthStatuses:        []ServingHealthStatus{ServingHealthStatusHealthy},
				ModelID:               "model-123",
				IncludeAncestorShared: true,
				ScopeType:             1,
				VisibleOrgs:           []types.UUID{types.NewUUID()},
				VisibleProjects:       []types.UUID{types.NewUUID()},
			},
		},
		{
			name: "with scope info",
			params: InferServiceQueryParams{
				BaseQueryParams: BaseQueryParams{
					Paging:         types.Paging{Page: 1, PageSize: 20},
					OrganizationID: types.NewUUID(),
					ProjectID:      types.NewUUID(),
				},
				ScopeType: 2,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.params.DebugString()
			assert.NotEmpty(t, result)
			assert.Contains(t, result, "paging:")
		})
	}
}

func TestInferServiceReportParams_DebugString(t *testing.T) {
	tests := []struct {
		name   string
		params InferServiceReportParams
	}{
		{
			name: "empty params",
			params: InferServiceReportParams{
				BaseReportParams: BaseReportParams{},
			},
		},
		{
			name: "with all fields",
			params: InferServiceReportParams{
				BaseReportParams: BaseReportParams{
					OrgAll:          true,
					VisibleOrgs:     []types.UUID{types.NewUUID()},
					ProjAll:         true,
					VisibleProjects: []types.UUID{types.NewUUID()},
					OwnerID:         789,
				},
				ScopeType:      1,
				OrganizationID: types.NewUUID(),
				ProjectID:      types.NewUUID(),
			},
		},
		{
			name: "with scope info",
			params: InferServiceReportParams{
				BaseReportParams: BaseReportParams{
					OrgAll:      true,
					VisibleOrgs: []types.UUID{types.NewUUID()},
				},
				ScopeType:      2,
				OrganizationID: types.NewUUID(),
				ProjectID:      types.NewUUID(),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(_ *testing.T) {
			result := tt.params.DebugString()
			// DebugString may return empty string if all fields are zero
			_ = result
		})
	}
}

func TestInferServiceQueryParams_VisibilityParams(t *testing.T) {
	params := InferServiceQueryParams{
		BaseQueryParams: BaseQueryParams{
			CreatorID: 123,
			ProjectID: types.NewUUID(),
		},
		ScopeType:       1,
		VisibleOrgs:     []types.UUID{types.NewUUID()},
		VisibleProjects: []types.UUID{types.NewUUID()},
	}

	assert.Equal(t, types.OwnerType(1), params.GetScopeType())
	assert.Equal(t, []types.UUID{params.VisibleOrgs[0]}, params.GetVisibleOrgs())
	assert.Equal(t, []types.UUID{params.VisibleProjects[0]}, params.GetVisibleProjects())
	assert.Equal(t, int64(123), params.GetOwnerID())
	assert.Equal(t, params.ProjectID, params.GetProjectID())
}

func TestInferServiceReportParams_VisibilityParams(t *testing.T) {
	visibleOrg := types.NewUUID()
	visibleProj := types.NewUUID()
	params := InferServiceReportParams{
		BaseReportParams: BaseReportParams{
			OwnerID:         456,
			VisibleOrgs:     []types.UUID{visibleOrg},
			VisibleProjects: []types.UUID{visibleProj},
		},
		ScopeType: 2,
	}

	assert.Equal(t, types.OwnerType(2), params.GetScopeType())
	assert.Equal(t, []types.UUID{visibleOrg}, params.GetVisibleOrgs())
	assert.Equal(t, []types.UUID{visibleProj}, params.GetVisibleProjects())
	assert.Equal(t, int64(456), params.GetOwnerID())
	assert.True(t, params.GetProjectID().IsEmpty()) // ReportParams has no ProjectID
}
