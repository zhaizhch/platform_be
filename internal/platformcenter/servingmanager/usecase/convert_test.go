package usecase

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"github.com/stretchr/testify/assert"
)

// Test servingTaskInfoToSchema
func TestServingTaskInfoToSchema(t *testing.T) {
	t.Run("nil input", func(t *testing.T) {
		result, err := servingTaskInfoToSchema(nil)
		assert.Error(t, err)
		assert.Nil(t, result)
	})

	t.Run("empty ID", func(t *testing.T) {
		task := &api.ServingTaskInfo{
			BaseModel: types.BaseModel{
				ID: types.UUID{},
			},
		}
		result, err := servingTaskInfoToSchema(task)
		assert.Error(t, err)
		assert.Nil(t, result)
	})

	t.Run("valid input", func(t *testing.T) {
		task := &api.ServingTaskInfo{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
		}
		result, err := servingTaskInfoToSchema(task)
		assert.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, task.ID, result.ServingTaskInfo.ID)
	})
}

// Test servingTaskToSchema
func TestServingTaskToSchema(t *testing.T) {
	t.Run("nil input", func(t *testing.T) {
		result, err := servingTaskToSchema(nil)
		assert.Error(t, err)
		assert.Nil(t, result)
	})

	t.Run("empty ID", func(t *testing.T) {
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{
					ID: types.UUID{},
				},
			},
		}
		result, err := servingTaskToSchema(task)
		assert.Error(t, err)
		assert.Nil(t, result)
	})

	t.Run("valid input", func(t *testing.T) {
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{
					ID: types.NewUUID(),
				},
			},
		}
		result, err := servingTaskToSchema(task)
		assert.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, task.ID, result.ServingTaskPO.ID)
	})
}

// Test inferServiceToSchema
func TestInferServiceToSchema(t *testing.T) {
	t.Run("nil input", func(t *testing.T) {
		result, err := inferServiceToSchema(nil)
		assert.Error(t, err)
		assert.Nil(t, result)
	})

	t.Run("empty ID", func(t *testing.T) {
		svc := &api.InferServicePO{
			BaseModel: types.BaseModel{
				ID: types.UUID{},
			},
		}
		result, err := inferServiceToSchema(svc)
		assert.Error(t, err)
		assert.Nil(t, result)
	})

	t.Run("valid input", func(t *testing.T) {
		svc := &api.InferServicePO{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
		}
		result, err := inferServiceToSchema(svc)
		assert.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, svc.ID, result.InferServicePO.ID)
	})
}

// Test InferService.ToDTO
func TestInferService_ToDTO(t *testing.T) {
	t.Run("with ModelInfo and Description", func(t *testing.T) {
		desc := "test description"
		svc := &InferService{
			InferServicePO: api.InferServicePO{
				BaseModel: types.BaseModel{
					ID: types.NewUUID(),
				},
				Name:           "test-service",
				InferServingID: types.NewUUID(),
				State:          1, // int32
				ScopeType:      int32(types.OwnerTypeProject),
				OrganizationID: types.NewUUID(),
				ProjectID:      types.NewUUID(),
				OwnerID:        1,
				CreatorID:      2,
				HealthStatus:   1, // int32
				ModelInfo: &api.ModelInfo{
					ID: types.NewUUID(),
				},
				Description: &desc,
			},
			Organization: "test-org",
			Project:      "test-project",
			Owner:        "owner",
			Creator:      "creator",
		}
		result := svc.ToDTO()
		assert.NotNil(t, result)
		assert.Equal(t, svc.InferServicePO.ID.String(), result.Id)
		assert.Equal(t, svc.InferServicePO.Name, result.Name)
		assert.NotNil(t, result.Model)
		assert.Equal(t, desc, result.Description)
	})

	t.Run("without ModelInfo and Description", func(t *testing.T) {
		svc := &InferService{
			InferServicePO: api.InferServicePO{
				BaseModel: types.BaseModel{
					ID: types.NewUUID(),
				},
				Name:           "test-service",
				InferServingID: types.NewUUID(),
				State:          1,
				ScopeType:      int32(types.OwnerTypeProject),
				OrganizationID: types.NewUUID(),
				ProjectID:      types.NewUUID(),
				OwnerID:        1,
				CreatorID:      2,
				HealthStatus:   1,
			},
			Organization: "test-org",
			Project:      "test-project",
			Owner:        "owner",
			Creator:      "creator",
		}
		result := svc.ToDTO()
		assert.NotNil(t, result)
		assert.Nil(t, result.Model)
		assert.Empty(t, result.Description)
	})
}

// Test InferServiceDetail.ToDTO
func TestInferServiceDetail_ToDTO(t *testing.T) {
	t.Run("with RuntimeInfo", func(t *testing.T) {
		detail := &InferServiceDetail{
			InferService: InferService{
				InferServicePO: api.InferServicePO{
					BaseModel: types.BaseModel{
						ID: types.NewUUID(),
					},
					Name:           "test-service",
					InferServingID: types.NewUUID(),
				},
			},
			RuntimeInfo: map[string]any{
				"key1": "value1",
				"key2": 123,
			},
		}
		result := detail.ToDTO()
		assert.NotNil(t, result)
		assert.NotNil(t, result.Service)
		assert.NotNil(t, result.RuntimeInfo)
	})

	t.Run("without RuntimeInfo", func(t *testing.T) {
		detail := &InferServiceDetail{
			InferService: InferService{
				InferServicePO: api.InferServicePO{
					BaseModel: types.BaseModel{
						ID: types.NewUUID(),
					},
					Name:           "test-service",
					InferServingID: types.NewUUID(),
				},
			},
			RuntimeInfo: nil,
		}
		result := detail.ToDTO()
		assert.NotNil(t, result)
		assert.Nil(t, result.RuntimeInfo)
	})

	t.Run("invalid RuntimeInfo", func(t *testing.T) {
		// Create an invalid map that cannot be converted to structpb
		invalidMap := make(map[string]any)
		invalidMap["invalid"] = make(chan int) // channels cannot be converted

		detail := &InferServiceDetail{
			InferService: InferService{
				InferServicePO: api.InferServicePO{
					BaseModel: types.BaseModel{
						ID: types.NewUUID(),
					},
					Name:           "test-service",
					InferServingID: types.NewUUID(),
				},
			},
			RuntimeInfo: invalidMap,
		}
		result := detail.ToDTO()
		assert.NotNil(t, result)
		assert.Nil(t, result.RuntimeInfo) // Should be nil due to conversion error
	})
}

// Test ServingTaskListItem.ToDTO
func TestServingTaskListItem_ToDTO(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		item := &ServingTaskListItem{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{
					ID: types.NewUUID(),
				},
			},
			Organization: "test-org",
			Project:      "test-project",
			Creator:      "test-creator",
		}
		result := item.ToDTO()
		assert.NotNil(t, result)
		assert.Equal(t, "test-org", result.OrganizationName)
		assert.Equal(t, "test-project", result.ProjectName)
		assert.Equal(t, "test-creator", result.UserName)
	})
}

// Test ServingTask.ToDTO
func TestServingTask_ToDTO(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		task := &ServingTask{
			ServingTaskPO: api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel: types.BaseModel{
						ID: types.NewUUID(),
					},
				},
			},
			Organization: "test-org",
			Project:      "test-project",
			Creator:      "test-creator",
		}
		result := task.ToDTO()
		assert.NotNil(t, result)
		if result.Task != nil {
			assert.Equal(t, "test-org", result.Task.OrganizationName)
			assert.Equal(t, "test-project", result.Task.ProjectName)
			assert.Equal(t, "test-creator", result.Task.UserName)
		}
	})
}
