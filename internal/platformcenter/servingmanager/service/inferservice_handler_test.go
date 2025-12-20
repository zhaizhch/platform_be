package service

import (
	"context"
	stderrors "errors"
	"fmt"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/usecase"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// TestListInferenceService 测试查询推理服务列表
func TestListInferenceService(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  client.NewFakeExternalClient(),
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.ListInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			Name:         "test-service",
			State:        []int32{1, 2},
			HealthStatus: []int32{1},
			Paging:       &commonpb.PagingRequest{Page: 1, PageSize: 10},
		}

		mockServices := []*usecase.InferService{
			{
				InferServicePO: api.InferServicePO{
					BaseModel: types.BaseModel{ID: types.NewUUID()},
					Name:      "test-service-1",
					State:     int32(api.InferServiceStateOn),
				},
				Creator:      "testuser",
				Organization: "test-org",
				Project:      "test-project",
				Owner:        "testuser",
			},
		}

		mockSvcMgr.On("ListInferService", mock.Anything, mock.AnythingOfType("*api.InferServiceQueryParams")).Return(mockServices, int64(1), nil)

		resp, err := s.ListInferenceService(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.List, 1)
		assert.Equal(t, int64(1), resp.Paging.Total)
		assert.Equal(t, "test-service-1", resp.List[0].Name)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Permission Denied", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.ListInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			Paging: &commonpb.PagingRequest{Page: 1, PageSize: 10},
		}

		mockSvcMgr.On("ListInferService", mock.Anything, mock.AnythingOfType("*api.InferServiceQueryParams")).Return(nil, int64(0), api.ErrPermissionDenied)

		resp, err := s.ListInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PermissionDenied, rpcErr.ErrorCode)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Include Ancestor Shared - Invalid Scope", func(t *testing.T) {
		req := &pb.ListInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					OrganizationId:   orgID,
					InManagementMode: false,
				},
			},
			IncludeAncestorShared: true,
			Paging:                &commonpb.PagingRequest{Page: 1, PageSize: 10},
		}

		resp, err := s.ListInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Include Ancestor Shared - Management Mode", func(t *testing.T) {
		req := &pb.ListInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			IncludeAncestorShared: true,
			Paging:                &commonpb.PagingRequest{Page: 1, PageSize: 10},
		}

		resp, err := s.ListInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})
}

// TestListInferServiceByOpenai 测试查询推理服务openai /v1/models列表
func TestListInferServiceByOpenai(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  client.NewFakeExternalClient(),
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.ListInferenceServiceByOpenaiRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			Name:         "test-service",
			HealthStatus: []int32{1},
			DetailsMode:  true,
		}

		mockServices := []*usecase.InferService{
			{
				InferServicePO: api.InferServicePO{
					BaseModel: types.BaseModel{ID: types.NewUUID()},
					Name:      "test-service-1",
					State:     int32(api.InferServiceStateOn),
					ModelInfo: &api.ModelInfo{ID: types.NewUUID()},
				},
				Creator:      "testuser",
				Organization: "test-org",
				Project:      "test-project",
				Owner:        "testuser",
			},
		}

		mockSvcMgr.On("ListInferService2", mock.Anything, mock.AnythingOfType("*api.InferServiceQueryParams")).Return(mockServices, nil)

		resp, err := s.ListInferenceServiceByOpenai(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Data, 1)
		assert.Equal(t, "test-service-1", resp.Data[0].Name)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Success - Deduplication", func(t *testing.T) {
		req := &pb.ListInferenceServiceByOpenaiRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			Name:         "test-service",
			HealthStatus: []int32{1},
			DetailsMode:  true,
		}

		servedName := types.NewUUID().String()
		modelInfoID := types.NewUUID()
		mockServices := []*usecase.InferService{
			{
				InferServicePO: api.InferServicePO{
					BaseModel: types.BaseModel{ID: types.NewUUID()},
					Name:      "test-service-1",
					ScopeType: int32(types.OwnerTypeProject),
					State:     int32(api.InferServiceStateOn),
					ModelInfo: &api.ModelInfo{ID: modelInfoID, ServedName: servedName},
				},
				Creator:      "testuser",
				Organization: "test-org",
				Project:      "test-project",
				Owner:        "testuser",
			},
			{
				InferServicePO: api.InferServicePO{
					BaseModel: types.BaseModel{ID: types.NewUUID()},
					Name:      "test-service-2",
					ScopeType: int32(types.OwnerTypeOrganization),
					State:     int32(api.InferServiceStateOn),
					ModelInfo: &api.ModelInfo{ID: modelInfoID, ServedName: servedName},
				},
				Creator:      "testuser",
				Organization: "test-org",
				Project:      "test-project",
				Owner:        "testuser",
			},
		}

		mockSvcMgr.On("ListInferService2", mock.Anything, mock.AnythingOfType("*api.InferServiceQueryParams")).Return(mockServices, nil)

		resp, err := s.ListInferenceServiceByOpenai(context.Background(), req)
		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Data, 1)
		assert.Equal(t, "test-service-1", resp.Data[0].Name)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Permission Denied", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.ListInferenceServiceByOpenaiRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			DetailsMode: true,
		}

		mockSvcMgr.On("ListInferService2", mock.Anything, mock.AnythingOfType("*api.InferServiceQueryParams")).Return(nil, api.ErrPermissionDenied)

		resp, err := s.ListInferenceServiceByOpenai(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PermissionDenied, rpcErr.ErrorCode)
		mockSvcMgr.AssertExpectations(t)
	})
}

// TestAuthorizeInferenceService 测试推理服务权限
func TestAuthorizeInferenceService(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  client.NewFakeExternalClient(),
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.AuthorizeInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			ModelId: "test-model",
		}

		mockSvcMgr.On("AuthorizeInferenceService", mock.Anything, mock.AnythingOfType("*api.InferServiceQueryParams")).Return(true, int32(1), nil)
		resp, err := s.AuthorizeInferenceService(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		fmt.Println(err, resp)
		assert.Equal(t, resp.Success, true)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Permission Denied", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.AuthorizeInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			ModelId: "test-model",
		}

		mockSvcMgr.On("AuthorizeInferenceService", mock.Anything, mock.AnythingOfType("*api.InferServiceQueryParams")).Return(false, int32(0), api.ErrPermissionDenied)

		resp, err := s.AuthorizeInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PermissionDenied, rpcErr.ErrorCode)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("InvalidArguments - InManagementMode", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.AuthorizeInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			ModelId: "test-model",
		}

		resp, err := s.AuthorizeInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
		mockSvcMgr.AssertExpectations(t)
	})
}

// TestGetInferenceService 测试获取推理服务详情
func TestGetInferenceService(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()
	serviceID := types.NewUUID()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	fakeClient := client.NewFakeExternalClient()
	s := &Service{
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  fakeClient,
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: serviceID.String(),
		}

		mockServiceDetail := &usecase.InferServiceDetail{
			InferService: usecase.InferService{
				InferServicePO: api.InferServicePO{
					BaseModel: types.BaseModel{ID: serviceID},
					Name:      "test-service",
					State:     int32(api.InferServiceStateOn),
				},
				Creator:      "testuser",
				Organization: "test-org",
				Project:      "test-project",
				Owner:        "testuser",
			},
			RuntimeInfo: map[string]any{
				"model_name": "test-model",
			},
		}

		mockSvcMgr.On("GetInferService", mock.Anything, serviceID).Return(mockServiceDetail, nil)

		resp, err := s.GetInferenceService(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, serviceID.String(), resp.Service.Id)
		assert.Equal(t, "test-service", resp.Service.Name)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Not Found", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: serviceID.String(),
		}

		mockSvcMgr.On("GetInferService", mock.Anything, serviceID).Return(nil, api.ErrNotFound)

		resp, err := s.GetInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InferServiceNotFound, rpcErr.ErrorCode)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Permission Denied", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: serviceID.String(),
		}

		mockSvcMgr.On("GetInferService", mock.Anything, serviceID).Return(nil, api.ErrPermissionDenied)

		resp, err := s.GetInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PermissionDenied, rpcErr.ErrorCode)
		mockSvcMgr.AssertExpectations(t)
	})
}

// TestUpdateInferenceService 测试更新推理服务
func TestUpdateInferenceService(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()
	serviceID := types.NewUUID()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	fakeClient := client.NewFakeExternalClient()
	s := &Service{
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  fakeClient,
	}

	t.Run("Success", func(t *testing.T) {
		desc := "updated description"
		req := &pb.UpdateInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id:          serviceID.String(),
			Name:        "updated-service",
			Description: &desc,
		}

		mockSvcMgr.On("UpdateInferService", mock.Anything, serviceID, mock.AnythingOfType("*api.InferServiceUpdateParams")).Return(nil)

		resp, err := s.UpdateInferenceService(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, serviceID.String(), resp.Id)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Not Found", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.UpdateInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id:   serviceID.String(),
			Name: "updated-service",
		}

		mockSvcMgr.On("UpdateInferService", mock.Anything, serviceID, mock.AnythingOfType("*api.InferServiceUpdateParams")).Return(api.ErrNotFound)

		resp, err := s.UpdateInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InferServiceNotFound, rpcErr.ErrorCode)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Conflict - Non Share", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.UpdateInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id:   serviceID.String(),
			Name: "updated-service",
		}

		mockSvcMgr.On("UpdateInferService", mock.Anything, serviceID, mock.AnythingOfType("*api.InferServiceUpdateParams")).Return(api.ErrConflict)

		resp, err := s.UpdateInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.UpdateFailedByNonShare, rpcErr.ErrorCode)
		mockSvcMgr.AssertExpectations(t)
	})
}

// TestDeleteInferenceService 测试删除推理服务
func TestDeleteInferenceService(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()
	serviceID := types.NewUUID()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	fakeClient := client.NewFakeExternalClient()
	s := &Service{
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  fakeClient,
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: serviceID.String(),
		}

		mockSvcMgr.On("DeleteInferService", mock.Anything, serviceID).Return(nil)

		resp, err := s.DeleteInferenceService(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Not Found", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: serviceID.String(),
		}

		mockSvcMgr.On("DeleteInferService", mock.Anything, serviceID).Return(api.ErrNotFound)

		resp, err := s.DeleteInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InferServiceNotFound, rpcErr.ErrorCode)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Conflict - Non Share", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: serviceID.String(),
		}

		mockSvcMgr.On("DeleteInferService", mock.Anything, serviceID).Return(api.ErrConflict)

		resp, err := s.DeleteInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.DeleteFailedByNonShare, rpcErr.ErrorCode)
		mockSvcMgr.AssertExpectations(t)
	})
}

// TestBatchDeleteInferenceService 测试批量删除推理服务
func TestBatchDeleteInferenceService(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()
	serviceID1 := types.NewUUID()
	serviceID2 := types.NewUUID()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	fakeClient := client.NewFakeExternalClient()
	s := &Service{
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  fakeClient,
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.BatchDeleteInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			Ids: []string{serviceID1.String(), serviceID2.String()},
		}

		mockResult := &commonpb.BatchResponse{
			SucceededIds: []string{serviceID1.String(), serviceID2.String()},
		}

		mockSvcMgr.On("BatchDeleteInferService", mock.Anything, mock.MatchedBy(func(ids []types.UUID) bool {
			return len(ids) == 2 && ids[0] == serviceID1 && ids[1] == serviceID2
		})).Return(mockResult, nil)

		resp, err := s.BatchDeleteInferenceService(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.SucceededIds, 2)
		assert.Contains(t, resp.SucceededIds, serviceID1.String())
		assert.Contains(t, resp.SucceededIds, serviceID2.String())
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Empty IDs List", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.BatchDeleteInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			Ids: []string{},
		}

		resp, err := s.BatchDeleteInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Not Management Mode", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.BatchDeleteInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: false,
				},
			},
			Ids: []string{serviceID1.String()},
		}

		resp, err := s.BatchDeleteInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Permission Denied - With ProjectID", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		// Create a client that will return permission denied
		denyClient := client.NewFakeExternalClient()
		denyClient.CheckAuthError = errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
		sWithDeny := &Service{
			taskMgr: mockTaskMgr,
			svcMgr:  mockSvcMgr,
			client:  denyClient,
		}

		req := &pb.BatchDeleteInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			Ids: []string{serviceID1.String()},
		}

		resp, err := sWithDeny.BatchDeleteInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PermissionDenied, rpcErr.ErrorCode)
	})

	t.Run("Business Layer Error", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.BatchDeleteInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			Ids: []string{serviceID1.String()},
		}

		mockSvcMgr.On("BatchDeleteInferService", mock.Anything, mock.MatchedBy(func(ids []types.UUID) bool {
			return len(ids) == 1 && ids[0] == serviceID1
		})).Return(nil, stderrors.New("database error"))

		resp, err := s.BatchDeleteInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.BatchDeleteInferServiceFailed, rpcErr.ErrorCode)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Partial Success", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.BatchDeleteInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			Ids: []string{serviceID1.String(), serviceID2.String()},
		}

		mockResult := &commonpb.BatchResponse{
			SucceededIds: []string{serviceID1.String()},
			Error: &commonpb.ErrorResponse{
				Code:    codes.InferServiceNotFound.Code,
				Message: "service not found",
			},
		}

		mockSvcMgr.On("BatchDeleteInferService", mock.Anything, mock.MatchedBy(func(ids []types.UUID) bool {
			return len(ids) == 2 && ids[0] == serviceID1 && ids[1] == serviceID2
		})).Return(mockResult, nil)

		resp, err := s.BatchDeleteInferenceService(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.SucceededIds, 1)
		assert.Equal(t, serviceID1.String(), resp.SucceededIds[0])
		assert.NotNil(t, resp.Error)
		mockSvcMgr.AssertExpectations(t)
	})
}

// TestDeleteScopedInferenceService 测试批量删除推理服务
func TestDeleteScopedInferenceService(t *testing.T) {
	// DeleteScopedInferenceService 需要 service token，service-user 的 ID 是 2
	serviceUserID := int64(2)
	userID := int64(123) // 用于测试中的 UserId 字段（要删除的用户ID）
	orgID := types.NewUUID()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  client.NewFakeExternalClient(),
	}

	t.Run("Success - Delete User", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		// SCOPE_PLATFORM (1) maps to OwnerTypePlatform (4) via conversion
		// Repo will handle it as deleting user's private services when isRemoveMember=true
		req := &commonpb.DeleteWithScopeRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: serviceUserID, Username: "service-user"},
			},
			ScopeType:      commonpb.ScopeType_SCOPE_PLATFORM, // Maps to OwnerTypePlatform (4) via conversion
			ScopeId:        "",
			IsRemoveMember: true,
			UserId:         userID,
		}

		mockSvcMgr.On("DeleteScopedInferService", mock.Anything, types.OwnerTypePlatform, types.UUID{}, true, userID).Return(nil)

		resp, err := s.DeleteScopedInferenceService(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Success - Remove Member from Organization", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		// SCOPE_ORGANIZATION (2) maps to OwnerTypeOrganization (3) via conversion
		req := &commonpb.DeleteWithScopeRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: serviceUserID, Username: "service-user"},
			},
			ScopeType:      commonpb.ScopeType_SCOPE_ORGANIZATION, // Maps to OwnerTypeOrganization (3) via conversion
			ScopeId:        orgID.String(),
			IsRemoveMember: true,
			UserId:         userID,
		}

		mockSvcMgr.On("DeleteScopedInferService", mock.Anything, types.OwnerTypeOrganization, orgID, true, userID).Return(nil)

		resp, err := s.DeleteScopedInferenceService(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Success - Delete Organization", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		// SCOPE_ORGANIZATION (2) maps to OwnerTypeOrganization (3) via conversion
		req := &commonpb.DeleteWithScopeRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: serviceUserID, Username: "service-user"},
			},
			ScopeType:      commonpb.ScopeType_SCOPE_ORGANIZATION, // Maps to OwnerTypeOrganization (3) via conversion
			ScopeId:        orgID.String(),
			IsRemoveMember: false,
			UserId:         0,
		}

		mockSvcMgr.On("DeleteScopedInferService", mock.Anything, types.OwnerTypeOrganization, orgID, false, int64(0)).Return(nil)

		resp, err := s.DeleteScopedInferenceService(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Success - Delete Project", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		projectID := types.NewUUID()
		// SCOPE_PROJECT (3) maps to OwnerTypeProject (2) via conversion
		req := &commonpb.DeleteWithScopeRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: serviceUserID, Username: "service-user"},
			},
			ScopeType:      commonpb.ScopeType_SCOPE_PROJECT, // Maps to OwnerTypeProject (2) via conversion
			ScopeId:        projectID.String(),
			IsRemoveMember: false,
			UserId:         0,
		}

		mockSvcMgr.On("DeleteScopedInferService", mock.Anything, types.OwnerTypeProject, projectID, false, int64(0)).Return(nil)

		resp, err := s.DeleteScopedInferenceService(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Invalid Scope Type", func(t *testing.T) {
		req := &commonpb.DeleteWithScopeRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: serviceUserID, Username: "service-user"},
			},
			ScopeType:      999, // Invalid scope type
			ScopeId:        orgID.String(),
			IsRemoveMember: false,
			UserId:         0,
		}

		resp, err := s.DeleteScopedInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Invalid Scope ID - Empty for Organization", func(t *testing.T) {
		// SCOPE_PROJECT (3) maps to OwnerTypeOrganization (3)
		req := &commonpb.DeleteWithScopeRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: serviceUserID, Username: "service-user"},
			},
			ScopeType:      commonpb.ScopeType_SCOPE_PROJECT, // Maps to OwnerTypeOrganization (3)
			ScopeId:        "",
			IsRemoveMember: false,
			UserId:         0,
		}

		resp, err := s.DeleteScopedInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Invalid User ID - Remove Member without UserID", func(t *testing.T) {
		// SCOPE_PROJECT (3) maps to OwnerTypeOrganization (3)
		req := &commonpb.DeleteWithScopeRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: serviceUserID, Username: "service-user"},
			},
			ScopeType:      commonpb.ScopeType_SCOPE_PROJECT, // Maps to OwnerTypeOrganization (3)
			ScopeId:        orgID.String(),
			IsRemoveMember: true,
			UserId:         0,
		}

		resp, err := s.DeleteScopedInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Invalid User ID - User Scope without UserID", func(t *testing.T) {
		// SCOPE_PLATFORM (1) maps to OwnerTypeUser (1)
		req := &commonpb.DeleteWithScopeRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: serviceUserID, Username: "service-user"},
			},
			ScopeType:      commonpb.ScopeType_SCOPE_PLATFORM, // Maps to OwnerTypeUser (1)
			ScopeId:        "",
			IsRemoveMember: false,
			UserId:         0,
		}

		resp, err := s.DeleteScopedInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Business Layer Error", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		projectID := types.NewUUID()
		// SCOPE_PROJECT (3) maps to OwnerTypeProject (2) via conversion
		req := &commonpb.DeleteWithScopeRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: serviceUserID, Username: "service-user"},
			},
			ScopeType:      commonpb.ScopeType_SCOPE_PROJECT, // Maps to OwnerTypeProject (2) via conversion
			ScopeId:        projectID.String(),
			IsRemoveMember: false,
			UserId:         0,
		}

		mockSvcMgr.On("DeleteScopedInferService", mock.Anything, types.OwnerTypeProject, projectID, false, int64(0)).Return(stderrors.New("database error"))

		resp, err := s.DeleteScopedInferenceService(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ScopedDeleteServiceFailed, rpcErr.ErrorCode)
		mockSvcMgr.AssertExpectations(t)
	})
}

// TestReportScopedInferenceServices 测试统计推理服务
func TestReportScopedInferenceServices(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  client.NewFakeExternalClient(),
	}

	t.Run("Success - Platform Scope", func(t *testing.T) {
		req := &pb.ScopedInferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					InManagementMode: false,
				},
			},
			ScopeType: commonpb.Ownership_platform,
		}

		mockReport := map[string]int64{
			"active": 5,
			"stale":  2,
		}

		mockSvcMgr.On("ReportScopedInferServices", mock.Anything, mock.AnythingOfType("*api.InferServiceReportParams")).Return(mockReport, nil)

		resp, err := s.ReportScopedInferenceServices(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, int64(5), resp.Stats["active"])
		assert.Equal(t, int64(2), resp.Stats["stale"])
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Success - Organization Scope", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.ScopedInferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					OrganizationId:   orgID,
					InManagementMode: false,
				},
			},
			ScopeType: commonpb.Ownership_organization,
		}

		mockReport := map[string]int64{
			"active": 3,
		}

		mockSvcMgr.On("ReportScopedInferServices", mock.Anything, mock.AnythingOfType("*api.InferServiceReportParams")).Return(mockReport, nil)

		resp, err := s.ReportScopedInferenceServices(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, int64(3), resp.Stats["active"])
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Success - Project Scope", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.ScopedInferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: false,
				},
			},
			ScopeType: commonpb.Ownership_project,
		}

		mockReport := map[string]int64{
			"active": 2,
		}

		mockSvcMgr.On("ReportScopedInferServices", mock.Anything, mock.AnythingOfType("*api.InferServiceReportParams")).Return(mockReport, nil)

		resp, err := s.ReportScopedInferenceServices(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, int64(2), resp.Stats["active"])
		mockSvcMgr.AssertExpectations(t)
	})

	t.Run("Invalid - Management Mode", func(t *testing.T) {
		req := &pb.ScopedInferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			ScopeType: commonpb.Ownership_project,
		}

		resp, err := s.ReportScopedInferenceServices(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Invalid - Organization Scope without OrgID", func(t *testing.T) {
		req := &pb.ScopedInferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					InManagementMode: false,
				},
			},
			ScopeType: commonpb.Ownership_organization,
		}

		resp, err := s.ReportScopedInferenceServices(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Invalid - Project Scope without ProjectID", func(t *testing.T) {
		req := &pb.ScopedInferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					OrganizationId:   orgID,
					InManagementMode: false,
				},
			},
			ScopeType: commonpb.Ownership_project,
		}

		resp, err := s.ReportScopedInferenceServices(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Invalid - Unsupported Scope Type", func(t *testing.T) {
		req := &pb.ScopedInferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					InManagementMode: false,
				},
			},
			ScopeType: 999, // Unsupported scope type
		}

		resp, err := s.ReportScopedInferenceServices(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Business Layer Error", func(t *testing.T) {
		mockSvcMgr.ExpectedCalls = nil // Reset mock expectations
		mockSvcMgr.Calls = nil

		req := &pb.ScopedInferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					InManagementMode: false,
				},
			},
			ScopeType: commonpb.Ownership_platform,
		}

		mockSvcMgr.On("ReportScopedInferServices", mock.Anything, mock.AnythingOfType("*api.InferServiceReportParams")).Return(nil, stderrors.New("database error"))

		resp, err := s.ReportScopedInferenceServices(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ReportInferServiceFailed, rpcErr.ErrorCode)
		mockSvcMgr.AssertExpectations(t)
	})
}

// TestBuildInferenceServiceQueryParams 测试构建查询参数
func TestBuildInferenceServiceQueryParams(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()

	t.Run("Success - Management Mode", func(t *testing.T) {
		req := &pb.ListInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			Name:         "test-service",
			State:        []int32{1, 2},
			HealthStatus: []int32{1},
			Paging:       &commonpb.PagingRequest{Page: 1, PageSize: 10},
		}

		params, err := buildInferenceServiceQueryParams(req)

		assert.NoError(t, err)
		assert.NotNil(t, params)
		assert.Equal(t, "test-service", params.Name)
		assert.Equal(t, types.OwnerTypeProject, params.ScopeType)
		assert.Len(t, params.States, 2)
		assert.Len(t, params.HealthStatuses, 1)
		assert.Equal(t, int64(0), params.CreatorID) // Management mode should not set CreatorID
	})

	t.Run("Success - Non Management Mode", func(t *testing.T) {
		req := &pb.ListInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: false,
				},
			},
			Paging: &commonpb.PagingRequest{Page: 1, PageSize: 10},
		}

		params, err := buildInferenceServiceQueryParams(req)

		assert.NoError(t, err)
		assert.NotNil(t, params)
		assert.Equal(t, userID, params.CreatorID)
	})

	t.Run("Invalid - Nil Request", func(t *testing.T) {
		params, err := buildInferenceServiceQueryParams(nil)

		assert.Error(t, err)
		assert.Nil(t, params)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.UnknownInternalError, rpcErr.ErrorCode)
	})

	t.Run("Invalid - Nil Header", func(t *testing.T) {
		req := &pb.ListInferenceServiceRequest{
			Header: nil,
		}

		params, err := buildInferenceServiceQueryParams(req)

		assert.Error(t, err)
		assert.Nil(t, params)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.UnknownInternalError, rpcErr.ErrorCode)
	})

	t.Run("Invalid - Include Ancestor Shared at Organization Level", func(t *testing.T) {
		req := &pb.ListInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					OrganizationId:   orgID,
					InManagementMode: false,
				},
			},
			IncludeAncestorShared: true,
			Paging:                &commonpb.PagingRequest{Page: 1, PageSize: 10},
		}

		params, err := buildInferenceServiceQueryParams(req)

		assert.Error(t, err)
		assert.Nil(t, params)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Invalid - Include Ancestor Shared in Management Mode", func(t *testing.T) {
		req := &pb.ListInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			IncludeAncestorShared: true,
			Paging:                &commonpb.PagingRequest{Page: 1, PageSize: 10},
		}

		params, err := buildInferenceServiceQueryParams(req)

		assert.Error(t, err)
		assert.Nil(t, params)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Success - Include Ancestor Shared at Project Level", func(t *testing.T) {
		req := &pb.ListInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: false,
				},
			},
			IncludeAncestorShared: true,
			Paging:                &commonpb.PagingRequest{Page: 1, PageSize: 10},
		}

		params, err := buildInferenceServiceQueryParams(req)

		assert.NoError(t, err)
		assert.NotNil(t, params)
		assert.True(t, params.IncludeAncestorShared)
		assert.Contains(t, params.OwnerTypes, types.OwnerTypePlatform)
		assert.Contains(t, params.OwnerTypes, types.OwnerTypeOrganization)
	})
}

// TestBuildInferenceServiceByOpenaiQueryParams 测试构建openai查询参数
func TestBuildInferenceServiceByOpenaiQueryParams(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()

	t.Run("Success - Management Mode", func(t *testing.T) {
		req := &pb.ListInferenceServiceByOpenaiRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			Name:         "test-service",
			HealthStatus: []int32{1},
		}

		params, err := buildInferenceServiceByOpenaiQueryParams(req)

		assert.NoError(t, err)
		assert.NotNil(t, params)
		assert.Equal(t, "test-service", params.Name)
		assert.Equal(t, types.OwnerTypeProject, params.ScopeType)
		assert.Len(t, params.States, 1)
		assert.Equal(t, params.States[0], api.InferServiceStateOn)
		assert.Len(t, params.HealthStatuses, 1)
		assert.Equal(t, int64(0), params.CreatorID) // Management mode should not set CreatorID
	})

	t.Run("Success - Non Management Mode", func(t *testing.T) {
		req := &pb.ListInferenceServiceByOpenaiRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: false,
				},
			},
		}

		params, err := buildInferenceServiceByOpenaiQueryParams(req)

		assert.NoError(t, err)
		assert.NotNil(t, params)
		assert.Equal(t, userID, params.CreatorID)
	})

	t.Run("Invalid - Nil Request", func(t *testing.T) {
		params, err := buildInferenceServiceByOpenaiQueryParams(nil)

		assert.Error(t, err)
		assert.Nil(t, params)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.UnknownInternalError, rpcErr.ErrorCode)
	})

	t.Run("Invalid - Nil Header", func(t *testing.T) {
		req := &pb.ListInferenceServiceByOpenaiRequest{
			Header: nil,
		}

		params, err := buildInferenceServiceByOpenaiQueryParams(req)

		assert.Error(t, err)
		assert.Nil(t, params)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.UnknownInternalError, rpcErr.ErrorCode)
	})
}

// TestBuildInferenceServicePermissionVerifyQueryParams 测试构建openai查询参数
func TestBuildAuthorizeInferenceServiceRequestQueryParams(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()

	t.Run("Success", func(t *testing.T) {
		req := &pb.AuthorizeInferenceServiceRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			ModelId: "test-model",
		}

		params, err := buildAuthorizeInferenceServiceRequestQueryParams(req)

		assert.NoError(t, err)
		assert.NotNil(t, params)
		assert.Equal(t, userID, params.GetOwnerID())
		assert.Equal(t, projectID, params.ProjectID.String())
		assert.Equal(t, "test-model", params.ModelID)
		assert.Equal(t, orgID, params.OrganizationID.String())
	})

	t.Run("Invalid - Nil Request", func(t *testing.T) {
		params, err := buildAuthorizeInferenceServiceRequestQueryParams(nil)

		assert.Error(t, err)
		assert.Nil(t, params)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.UnknownInternalError, rpcErr.ErrorCode)
	})

	t.Run("Invalid - Nil Header", func(t *testing.T) {
		req := &pb.AuthorizeInferenceServiceRequest{
			Header: nil,
		}

		params, err := buildAuthorizeInferenceServiceRequestQueryParams(req)

		assert.Error(t, err)
		assert.Nil(t, params)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.UnknownInternalError, rpcErr.ErrorCode)
	})
}

// TestBuildScopedInferenceOpParams 测试构建范围操作参数
func TestBuildScopedInferenceOpParams(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()

	t.Run("Success - Platform Scope", func(t *testing.T) {
		req := &pb.ScopedInferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					InManagementMode: false,
				},
			},
			ScopeType: commonpb.Ownership_platform,
		}

		params, err := buildScopedInferenceOpParams(req)

		assert.NoError(t, err)
		assert.NotNil(t, params)
		assert.Equal(t, types.OwnerTypePlatform, params.ScopeType)
		assert.Equal(t, userID, params.OwnerID)
	})

	t.Run("Success - Organization Scope", func(t *testing.T) {
		req := &pb.ScopedInferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					OrganizationId:   orgID,
					InManagementMode: false,
				},
			},
			ScopeType: commonpb.Ownership_organization,
		}

		params, err := buildScopedInferenceOpParams(req)

		assert.NoError(t, err)
		assert.NotNil(t, params)
		assert.Equal(t, types.OwnerTypeOrganization, params.ScopeType)
		assert.Equal(t, userID, params.OwnerID)
		assert.False(t, params.OrganizationID.IsEmpty())
	})

	t.Run("Success - Project Scope", func(t *testing.T) {
		req := &pb.ScopedInferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: false,
				},
			},
			ScopeType: commonpb.Ownership_project,
		}

		params, err := buildScopedInferenceOpParams(req)

		assert.NoError(t, err)
		assert.NotNil(t, params)
		assert.Equal(t, types.OwnerTypeProject, params.ScopeType)
		assert.Equal(t, userID, params.OwnerID)
		assert.False(t, params.ProjectID.IsEmpty())
	})

	t.Run("Invalid - Organization Scope without OrgID", func(t *testing.T) {
		req := &pb.ScopedInferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					InManagementMode: false,
				},
			},
			ScopeType: commonpb.Ownership_organization,
		}

		params, err := buildScopedInferenceOpParams(req)

		assert.Error(t, err)
		assert.Nil(t, params)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Invalid - Project Scope without ProjectID", func(t *testing.T) {
		req := &pb.ScopedInferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					OrganizationId:   orgID,
					InManagementMode: false,
				},
			},
			ScopeType: commonpb.Ownership_project,
		}

		params, err := buildScopedInferenceOpParams(req)

		assert.Error(t, err)
		assert.Nil(t, params)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Invalid - Unsupported Scope Type", func(t *testing.T) {
		req := &pb.ScopedInferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					InManagementMode: false,
				},
			},
			ScopeType: 999, // Unsupported scope type
		}

		params, err := buildScopedInferenceOpParams(req)

		assert.Error(t, err)
		assert.Nil(t, params)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})
}

// TestSetOwnerTypes 测试设置所有者类型
func TestSetOwnerTypes(t *testing.T) {
	t.Run("With Owner Types Provided", func(t *testing.T) {
		params := &api.InferServiceQueryParams{
			ScopeType: types.OwnerTypeProject,
		}
		ownerTypes := []commonpb.Ownership{
			commonpb.Ownership_platform,
			commonpb.Ownership_organization,
		}

		setOwnerTypes(params, ownerTypes)

		assert.Len(t, params.OwnerTypes, 2)
		assert.Contains(t, params.OwnerTypes, types.OwnerTypePlatform)
		assert.Contains(t, params.OwnerTypes, types.OwnerTypeOrganization)
	})

	t.Run("Platform Scope - Default Owner Types", func(t *testing.T) {
		params := &api.InferServiceQueryParams{
			ScopeType: types.OwnerTypePlatform,
		}

		setOwnerTypes(params, nil)

		assert.Contains(t, params.OwnerTypes, types.OwnerTypePlatform)
		assert.Contains(t, params.OwnerTypes, types.OwnerTypeOrganization)
		assert.Contains(t, params.OwnerTypes, types.OwnerTypeProject)
		assert.Contains(t, params.OwnerTypes, types.OwnerTypeUser)
	})

	t.Run("Organization Scope - Default Owner Types", func(t *testing.T) {
		params := &api.InferServiceQueryParams{
			ScopeType: types.OwnerTypeOrganization,
		}

		setOwnerTypes(params, nil)

		assert.Contains(t, params.OwnerTypes, types.OwnerTypeOrganization)
		assert.Contains(t, params.OwnerTypes, types.OwnerTypeProject)
		assert.Contains(t, params.OwnerTypes, types.OwnerTypeUser)
		assert.NotContains(t, params.OwnerTypes, types.OwnerTypePlatform)
	})

	t.Run("Project Scope - Default Owner Types", func(t *testing.T) {
		params := &api.InferServiceQueryParams{
			ScopeType: types.OwnerTypeProject,
		}

		setOwnerTypes(params, nil)

		assert.Contains(t, params.OwnerTypes, types.OwnerTypeProject)
		assert.Contains(t, params.OwnerTypes, types.OwnerTypeUser)
		assert.NotContains(t, params.OwnerTypes, types.OwnerTypePlatform)
		assert.NotContains(t, params.OwnerTypes, types.OwnerTypeOrganization)
	})

	t.Run("Project Scope - With Include Ancestor Shared", func(t *testing.T) {
		params := &api.InferServiceQueryParams{
			ScopeType:             types.OwnerTypeProject,
			IncludeAncestorShared: true,
		}

		setOwnerTypes(params, nil)

		assert.Contains(t, params.OwnerTypes, types.OwnerTypeProject)
		assert.Contains(t, params.OwnerTypes, types.OwnerTypePlatform)
		assert.Contains(t, params.OwnerTypes, types.OwnerTypeOrganization)
		assert.NotContains(t, params.OwnerTypes, types.OwnerTypeUser)
	})
}

// TestConvertToOwnerTypes 测试转换所有者类型
func TestConvertToOwnerTypes(t *testing.T) {
	t.Run("Convert Success", func(t *testing.T) {
		ownerTypes := []commonpb.Ownership{
			commonpb.Ownership_platform,
			commonpb.Ownership_organization,
			commonpb.Ownership_project,
			commonpb.Ownership_user,
		}

		result := convertToOwnerTypes(ownerTypes)

		assert.Len(t, result, 4)
		assert.Contains(t, result, types.OwnerTypePlatform)
		assert.Contains(t, result, types.OwnerTypeOrganization)
		assert.Contains(t, result, types.OwnerTypeProject)
		assert.Contains(t, result, types.OwnerTypeUser)
	})

	t.Run("Empty Input", func(t *testing.T) {
		ownerTypes := []commonpb.Ownership{}

		result := convertToOwnerTypes(ownerTypes)

		assert.Len(t, result, 0)
	})
}
