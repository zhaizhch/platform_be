// Package service the project manager controller's fake client
package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	pbpmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/projectmanager"

	"google.golang.org/grpc"
)

// FakePMCClient the fake project manager controller's client
type FakePMCClient struct{}

// NewFakePMCClient new a fake client
func NewFakePMCClient() *FakePMCClient {
	return &FakePMCClient{}
}

// CreateOrgUnit the fake CreateOrgUnit
func (c *FakePMCClient) CreateOrgUnit(
	context.Context,
	*projectmanager.CreateOrgUnitRequest,
	...grpc.CallOption,
) (*common.SuccessResponse, error) {
	return &common.SuccessResponse{Id: types.NewUUID().String()}, nil
}

// UpdateOrgUnit the fake UpdateOrgUnit
func (c *FakePMCClient) UpdateOrgUnit(
	context.Context,
	*projectmanager.UpdateOrgUnitRequest,
	...grpc.CallOption,
) (*common.SuccessResponse, error) {
	return &common.SuccessResponse{}, nil
}

// ManageMembers the fake ManageMembers
func (c *FakePMCClient) ManageMembers(
	context.Context,
	*projectmanager.ManageMembersRequest,
	...grpc.CallOption,
) (*common.SuccessResponse, error) {
	return &common.SuccessResponse{}, nil
}

// DeleteOrgUnit the fake DeleteOrgUnit
func (c *FakePMCClient) DeleteOrgUnit(
	context.Context,
	*projectmanager.DeleteOrgUnitRequest,
	...grpc.CallOption,
) (*common.SuccessResponse, error) {
	return &common.SuccessResponse{}, nil
}

// CreateQueue the fake CreateQueue
func (c *FakePMCClient) CreateQueue(
	context.Context,
	*projectmanager.CreateQueueRequest,
	...grpc.CallOption,
) (*common.SuccessResponse, error) {
	return &common.SuccessResponse{}, nil
}

// UpdateQueue the fake UpdateQueue
func (c *FakePMCClient) UpdateQueue(
	context.Context,
	*projectmanager.UpdateQueueRequest,
	...grpc.CallOption,
) (*common.SuccessResponse, error) {
	return &common.SuccessResponse{}, nil
}

// ManageQueueMembers the fake ManageQueueMembers
func (c *FakePMCClient) ManageQueueMembers(
	context.Context,
	*projectmanager.ManageQueueMembersRequest,
	...grpc.CallOption,
) (*common.SuccessResponse, error) {
	return &common.SuccessResponse{}, nil
}

// DeleteQueue the fake DeleteQueue
func (c *FakePMCClient) DeleteQueue(
	context.Context,
	*projectmanager.DeleteQueueRequest,
	...grpc.CallOption,
) (*common.SuccessResponse, error) {
	return &common.SuccessResponse{}, nil
}

// FreezeUnfreeze the fake FreezeUnfreeze
func (c *FakePMCClient) FreezeUnfreeze(
	context.Context,
	*pbpmc.FreezeUnFreezeRequest,
	...grpc.CallOption,
) (*common.SuccessResponse, error) {
	return &common.SuccessResponse{}, nil
}

// DeleteStorageKeptItem the fake DeleteStorageKeptItem
func (c *FakePMCClient) DeleteStorageKeptItem(
	context.Context,
	*projectmanager.DeleteStorageKeptRequest,
	...grpc.CallOption,
) (*common.SuccessResponse, error) {
	out := new(common.SuccessResponse)
	return out, nil
}

// DeleteUserFromAllOrgUnits the fake DeleteUserFromAllOrgUnits
func (c *FakePMCClient) DeleteUserFromAllOrgUnits(
	context.Context,
	*pbpmc.DeleteUserRequest,
	...grpc.CallOption,
) (*common.SuccessResponse, error) {
	out := new(common.SuccessResponse)
	return out, nil
}
