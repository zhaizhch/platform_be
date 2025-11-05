package usecase

import (
	"context"
	"errors"
	"testing"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Test ValidateResourceDemand
func TestValidateResourceDemand(t *testing.T) {
	t.Run("SingleCPU mode - valid", func(t *testing.T) {
		demand := &api.ServingResourceDemand{
			Resource: &api.InstanceResourceDemand{
				Nodes: 1,
				ResourcePerNode: &commonapi.ComputingResourceSpec{
					AcceleratorCount: 0,
				},
			},
		}
		mmodels, err := ValidateResourceDemand(api.ServingDeployModeSingleCPU, demand)
		assert.NoError(t, err)
		assert.Nil(t, mmodels)
	})

	t.Run("SingleCPU mode - invalid: has accelerator", func(t *testing.T) {
		demand := &api.ServingResourceDemand{
			Resource: &api.InstanceResourceDemand{
				Nodes: 1,
				ResourcePerNode: &commonapi.ComputingResourceSpec{
					AcceleratorCount: 1,
				},
			},
		}
		_, err := ValidateResourceDemand(api.ServingDeployModeSingleCPU, demand)
		assert.Error(t, err)
	})

	t.Run("Single mode - valid", func(t *testing.T) {
		demand := &api.ServingResourceDemand{
			Resource: &api.InstanceResourceDemand{
				Nodes: 1,
				ResourcePerNode: &commonapi.ComputingResourceSpec{
					AcceleratorCount: 1,
					MachineModel:     "A100",
				},
			},
		}
		mmodels, err := ValidateResourceDemand(api.ServingDeployModeSingle, demand)
		assert.NoError(t, err)
		assert.Equal(t, []string{"A100"}, mmodels)
	})

	t.Run("Single mode - invalid: no accelerator", func(t *testing.T) {
		demand := &api.ServingResourceDemand{
			Resource: &api.InstanceResourceDemand{
				Nodes: 1,
				ResourcePerNode: &commonapi.ComputingResourceSpec{
					AcceleratorCount: 0,
				},
			},
		}
		_, err := ValidateResourceDemand(api.ServingDeployModeSingle, demand)
		assert.Error(t, err)
	})

	t.Run("Multi mode - valid", func(t *testing.T) {
		demand := &api.ServingResourceDemand{
			Resource: &api.InstanceResourceDemand{
				Nodes: 2,
				ResourcePerNode: &commonapi.ComputingResourceSpec{
					AcceleratorCount: 1,
					MachineModel:     "A100",
				},
			},
		}
		mmodels, err := ValidateResourceDemand(api.ServingDeployModeMulti, demand)
		assert.NoError(t, err)
		assert.Equal(t, []string{"A100"}, mmodels)
	})

	t.Run("Multi mode - invalid: less than 2 nodes", func(t *testing.T) {
		demand := &api.ServingResourceDemand{
			Resource: &api.InstanceResourceDemand{
				Nodes: 1,
				ResourcePerNode: &commonapi.ComputingResourceSpec{
					AcceleratorCount: 1,
					MachineModel:     "A100",
				},
			},
		}
		_, err := ValidateResourceDemand(api.ServingDeployModeMulti, demand)
		assert.Error(t, err)
	})

	t.Run("XpYdPool mode - valid", func(t *testing.T) {
		demand := &api.ServingResourceDemand{
			Roleset: &api.PDInstanceResourceDemand{
				PReplicas: 1,
				DReplicas: 1,
				Prefill: &api.InstanceResourceDemand{
					Nodes: 1,
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						AcceleratorCount: 1,
						MachineModel:     "A100",
					},
				},
				Decoder: &api.InstanceResourceDemand{
					Nodes: 1,
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						AcceleratorCount: 1,
						MachineModel:     "A100",
					},
				},
			},
		}
		mmodels, err := ValidateResourceDemand(api.ServingDeployModeXpYdPool, demand)
		assert.NoError(t, err)
		assert.Equal(t, []string{"A100"}, mmodels)
	})

	t.Run("unsupported mode", func(t *testing.T) {
		demand := &api.ServingResourceDemand{}
		_, err := ValidateResourceDemand(api.ServingDeployMode(999), demand)
		assert.Error(t, err)
	})
}

// Test buildProjectLevelEntityNames
func TestBuildProjectLevelEntityNames(t *testing.T) {
	header := &commonpb.Header{
		Context: &commonpb.Context{
			OrganizationName: "test-org",
			ProjectName:      "test-project",
		},
	}
	orgID := types.NewUUID()
	projID := types.NewUUID()

	result := buildProjectLevelEntityNames(header, orgID, projID)
	assert.NotNil(t, result)
	assert.Equal(t, "test-org", result[commonapi.EntityIntOrganization][orgID])
	assert.Equal(t, "test-project", result[commonapi.EntityIntProject][projID])
}

// Test buildPlatformLevelEntityNames
func TestBuildPlatformLevelEntityNames(t *testing.T) {
	orgs := map[types.UUID]string{
		types.NewUUID(): "org1",
		types.NewUUID(): "org2",
	}
	projects := map[types.UUID]string{
		types.NewUUID(): "proj1",
	}

	result := buildPlatformLevelEntityNames(orgs, projects)
	assert.NotNil(t, result)
	assert.Equal(t, len(orgs), len(result[commonapi.EntityIntOrganization]))
	assert.Equal(t, len(projects), len(result[commonapi.EntityIntProject]))
}

// Test extractVisibleEntites
func TestExtractVisibleEntites(t *testing.T) {
	entityMap := map[types.UUID]string{
		types.NewUUID(): "name1",
		types.NewUUID(): "name2",
		types.NewUUID(): "name3",
	}

	result := extractVisibleEntites(entityMap)
	assert.Equal(t, 3, len(result))
}

// Test getVisibleOrgAndProjects
func TestGetVisibleOrgAndProjects(t *testing.T) {
	t.Run("project level", func(t *testing.T) {
		header := &commonpb.Header{
			Context: &commonpb.Context{
				OrganizationName: "test-org",
				ProjectName:      "test-project",
			},
		}
		fakeClient := client.NewFakeExternalClient()
		orgID := types.NewUUID()
		projID := types.NewUUID()

		result, err := getVisibleOrgAndProjects(
			context.Background(),
			header,
			fakeClient,
			types.OwnerTypeProject,
			orgID,
			projID,
		)
		assert.NoError(t, err)
		assert.NotNil(t, result)
	})

	t.Run("platform level", func(t *testing.T) {
		header := &commonpb.Header{}
		fakeClient := client.NewFakeExternalClient()
		fakeClient.UserTreeOrgs = map[types.UUID]string{types.NewUUID(): "org1"}
		fakeClient.UserTreeProjs = map[types.UUID]string{types.NewUUID(): "proj1"}

		result, err := getVisibleOrgAndProjects(
			context.Background(),
			header,
			fakeClient,
			types.OwnerTypePlatform,
			types.NewUUID(),
			types.NewUUID(),
		)
		assert.NoError(t, err)
		assert.NotNil(t, result)
	})

	t.Run("platform level - error", func(t *testing.T) {
		header := &commonpb.Header{}
		fakeClient := client.NewFakeExternalClient()
		fakeClient.UserTreeError = errors.New("client error")

		_, err := getVisibleOrgAndProjects(
			context.Background(),
			header,
			fakeClient,
			types.OwnerTypePlatform,
			types.NewUUID(),
			types.NewUUID(),
		)
		assert.Error(t, err)
	})
}

// Test fetchUserNames
func TestFetchUserNames(t *testing.T) {
	t.Run("empty list", func(t *testing.T) {
		fakeClient := client.NewFakeExternalClient()
		result, err := fetchUserNames(context.Background(), fakeClient, nil)
		assert.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, 0, len(result))
	})

	t.Run("success", func(t *testing.T) {
		fakeClient := client.NewFakeExternalClient()
		fakeClient.GetNamesByUserIDsResult = map[int64]string{
			1: "user1",
			2: "user2",
		}
		result, err := fetchUserNames(context.Background(), fakeClient, []int64{1, 2})
		assert.NoError(t, err)
		assert.Equal(t, "user1", result[1])
		assert.Equal(t, "user2", result[2])
	})

	t.Run("error", func(t *testing.T) {
		fakeClient := client.NewFakeExternalClient()
		fakeClient.GetNamesByUserIDsError = errors.New("client error")
		_, err := fetchUserNames(context.Background(), fakeClient, []int64{1})
		assert.Error(t, err)
	})
}

// Test executeInTx
func TestExecuteInTx(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		gormDB, _ := gorm.Open(postgres.New(postgres.Config{
			Conn: db,
		}), &gorm.Config{})

		mock.ExpectBegin()
		mock.ExpectCommit()

		err := executeInTx(context.Background(), gormDB, func(_ *gorm.DB) error {
			return nil
		})
		assert.NoError(t, err)
	})

	t.Run("error", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		gormDB, _ := gorm.Open(postgres.New(postgres.Config{
			Conn: db,
		}), &gorm.Config{})

		mock.ExpectBegin()
		mock.ExpectRollback()

		err := executeInTx(context.Background(), gormDB, func(_ *gorm.DB) error {
			return errors.New("business error")
		})
		assert.Error(t, err)
	})

	t.Run("panic", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		gormDB, _ := gorm.Open(postgres.New(postgres.Config{
			Conn: db,
		}), &gorm.Config{})

		mock.ExpectBegin()
		mock.ExpectRollback()

		assert.Panics(t, func() {
			_ = executeInTx(context.Background(), gormDB, func(_ *gorm.DB) error {
				panic("test panic")
			})
		})
	})
}
