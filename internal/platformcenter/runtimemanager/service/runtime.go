package service

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/api/helper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/store"
	pbcommon "gitlab.bjuci.io/platform-be/proto/platform/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/runtimemanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// Service is job manager external RESTful service
type Service struct {
	server.PlatformServiceBase
	pbcenter.UnimplementedRuntimeServiceServer

	runtimeService store.RuntimeServiceInterface
}

// NewService create service for runtime manager
func NewService(db *gorm.DB) (server.PlatformServiceWithGateway, error) {
	if db == nil {
		return nil, fmt.Errorf("DB instance is nil")
	}
	return &Service{
		runtimeService: store.NewRuntimeService(db),
	}, nil
}

// AttachToServer binds the RuntimeService to the given gRPC server.
func (s *Service) AttachToServer(server *grpc.Server) {
	pbcenter.RegisterRuntimeServiceServer(server, s)
}

// GetServiceHandlerRegisterFn returns the function to register the service as a grpc-gateway handler.
func (s *Service) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pbcenter.RegisterRuntimeServiceHandler
}

// CollectMetrics returns the Prometheus collectors for the service (currently empty).
func (s *Service) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// ShouldAuth indicates whether authentication is required for the given method.
func (s *Service) ShouldAuth(ctx context.Context, fullMethodName string) bool {
	return true
}

// ServiceName returns the name of the runtime manager service.
func (s *Service) ServiceName() string {
	return "RuntimeDefinitionService"
}

// isAllowed checks if operation is allowed or not based on the user and context.
func (s *Service) isAllowed(header *pbcommon.Header, op string) bool {
	if header.User != nil {
		// TODO - add checking system admin
		return true
	}
	return false
}

// ListRuntimes lists runtime definitions based on the request parameters.
func (s *Service) ListRuntimes(ctx context.Context, req *pbcenter.ListRuntimesRequest) (*pbcenter.ListRuntimesResponse, error) {
	// 仅校验操作
	if !s.isAllowed(req.Header, "ListRuntimes") {
		return nil, errors.NewRPCError(codes.PermissionDenied, "Only authenticated user is allowed")
	}
	name := req.GetName()
	runtimeType := req.GetRuntimeType()

	if name != "" && runtimeType != "" {
		return nil, errors.NewRPCError(codes.InvalidArguments, "name and runtime_type cannot be used together")
	}
	var runtimeDefs []*pbcenter.RuntimeDefinition
	if name != "" {
		runtimePO, err := s.runtimeService.GetRuntimeByName(name)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, errors.NewRPCError(codes.RuntimeNotFound, fmt.Sprintf("runtime with name not found: %v", name))
			}
			return nil, errors.NewRPCError(codes.GetRuntimeFailed, fmt.Sprintf("failed to get runtime by name: %v", err))
		}
		runtimeDef, err := helper.RuntimePOToSchema(runtimePO)
		if err != nil {
			return nil, errors.NewRPCError(codes.GetRuntimeFailed, fmt.Sprintf("failed to convert runtime: %v", err))
		}
		runtimeDefs = append(runtimeDefs, runtimeDef)
	} else {
		runtimePOs, err := s.runtimeService.GetRuntimes(runtimeType)
		if err != nil {
			return nil, errors.NewRPCError(codes.GetRuntimeFailed, fmt.Sprintf("failed to get runtimes: %v", err))
		}
		for _, po := range runtimePOs {
			def, err := helper.RuntimePOToSchema(po)
			if err != nil {
				return nil, errors.NewRPCError(codes.GetRuntimeFailed, fmt.Sprintf("failed to convert runtime: %v", err))
			}
			runtimeDefs = append(runtimeDefs, def)
		}
	}

	return &pbcenter.ListRuntimesResponse{Runtimes: runtimeDefs}, nil
}

// GetRuntime retrieves a runtime definition by its ID.
func (s *Service) GetRuntime(ctx context.Context, req *pbcenter.GetRuntimeRequest) (*pbcenter.RuntimeDefinition, error) {
	// 仅校验操作
	if !s.isAllowed(req.Header, "GetRuntime") {
		return nil, errors.NewRPCError(codes.PermissionDenied, "Only priviliged user is allowed")
	}

	id := req.GetId()
	if id == "" {
		return nil, errors.NewRPCError(codes.InvalidArguments, "id is required")
	}
	rtid, err := types.ParseUUID(id)
	if err != nil {
		return nil, errors.NewRPCError(codes.InvalidArguments, fmt.Sprintf("invalid id format: %v", err))
	}

	runtimePO, err := s.runtimeService.GetRuntimeByID(rtid)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.NewRPCError(codes.RuntimeNotFound, "runtime not found")
		}
		return nil, errors.NewRPCError(codes.GetRuntimeFailed, fmt.Sprintf("failed to get runtime: %v", err))
	}

	runtimeDef, err := helper.RuntimePOToSchema(runtimePO)
	if err != nil {
		return nil, errors.NewRPCError(codes.GetRuntimeFailed, fmt.Sprintf("failed to convert runtime: %v", err))
	}

	return runtimeDef, nil
}

// DeleteRuntime deletes a runtime definition by its ID.
func (s *Service) DeleteRuntime(ctx context.Context, req *pbcenter.DeleteRuntimeRequest) (*pbcommon.SuccessResponse, error) {
	// 仅校验操作
	if !s.isAllowed(req.Header, "DeleteRuntime") {
		return nil, errors.NewRPCError(codes.PermissionDenied, "Only priviliged user is allowed")
	}
	id := req.GetId()
	if id == "" {
		return nil, errors.NewRPCError(codes.InvalidArguments, "id is required")
	}
	rtid, err := types.ParseUUID(id)
	if err != nil {
		return nil, errors.NewRPCError(codes.InvalidArguments, fmt.Sprintf("invalid id format: %v", err))
	}

	err = s.runtimeService.DeleteRuntime(rtid)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.NewRPCError(codes.RuntimeNotFound, "runtime not found")
		} else if errors.Is(err, &helper.ValidationError{}) {
			return nil, errors.NewRPCError(codes.RuntimeBuiltinFailed, "cannot delete builtin runtime")
		}
		return nil, errors.NewRPCError(codes.DeleteRuntimeFailed, fmt.Sprintf("failed to delete runtime: %v", err))
	}
	return &pbcommon.SuccessResponse{}, nil
}

// UpdateRuntime updates a runtime definition by its ID.
func (s *Service) UpdateRuntime(ctx context.Context, req *pbcenter.UpdateRuntimeRequest) (*pbcommon.SuccessResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, errors.NewRPCError(codes.InvalidArguments, err.Error())
	}
	// 仅校验操作
	if !s.isAllowed(req.Header, "UpdateRuntime") {
		return nil, errors.NewRPCError(codes.PermissionDenied, "Only priviliged user is allowed")
	}
	id := req.GetId()
	if id == "" {
		return nil, errors.NewRPCError(codes.InvalidArguments, "id is required")
	}
	rtid, err := types.ParseUUID(id)
	if err != nil {
		return nil, errors.NewRPCError(codes.InvalidArguments, fmt.Sprintf("invalid id format: %v", err))
	}
	// 检查运行时是否存在
	runtimePO, err := s.runtimeService.GetRuntimeByID(rtid)
	if err != nil {
		return nil, errors.NewRPCError(codes.RuntimeNotFound, "runtime not found")
	}
	// 检查是否为内置运行时 （普通用户不允许， 注释掉是因为目前普通用户仅支持读操作）
	//if runtimePO.Builtin{
	//	//logger.Info("Cannot update builtin runtime", "id", id)
	//	return nil, errors.NewRPCError(codes.RuntimeBuiltinFailed, "cannot update builtin runtime")
	//}
	runtimeDef, err := helper.RuntimePOToSchema(runtimePO)
	if err != nil {
		return nil, errors.NewRPCError(codes.UpdateRuntimeFailed, fmt.Sprintf("failed to convert runtime from database: %v", err))
	}
	err = updateRuntimeDefinition(req, runtimeDef)
	if err != nil {
		if errors.Is(err, &helper.ValidationError{}) {
			return nil, errors.NewRPCError(codes.InvalidArguments, fmt.Sprintf("runtime validation failed: %v", err))
		}
		return nil, errors.NewRPCError(codes.UpdateRuntimeFailed, fmt.Sprintf("failed to update runtime: %v", err))
	}
	updatedPO, err := s.runtimeService.UpdateRuntime(runtimeDef)
	if err != nil {
		return nil, errors.NewRPCError(codes.UpdateRuntimeFailed, fmt.Sprintf("failed to update runtime: %v", err))
	}
	return &pbcommon.SuccessResponse{Id: updatedPO.ID.String()}, nil
}

// CreateRuntime creates a new runtime definition.
func (s *Service) CreateRuntime(ctx context.Context, req *pbcenter.CreateRuntimeRequest) (*pbcommon.SuccessResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, errors.NewRPCError(codes.InvalidArguments, err.Error())
	}
	// 仅校验操作
	if !s.isAllowed(req.Header, "CreateRuntime") {
		return nil, errors.NewRPCError(codes.PermissionDenied, "Only priviliged user is allowed")
	}
	// create a new runtime
	runtimeDef, err := buildRuntimeDefinition(req)
	if err != nil {
		return nil, errors.NewRPCError(codes.InvalidArguments, fmt.Sprintf("runtime validation failed: %v", err))
	}
	runtimePO, err := s.runtimeService.CreateRuntime(runtimeDef)
	if err != nil {
		if errors.Is(err, &helper.ValidationError{}) {
			return nil, errors.NewRPCError(codes.InvalidArguments, fmt.Sprintf("runtime validation failed: %v", err))
		}
		return nil, errors.NewRPCError(codes.CreateRuntimeFailed, fmt.Sprintf("failed to create runtime: %v", err))
	}
	return &pbcommon.SuccessResponse{Id: runtimePO.ID.String()}, nil

}

// CopyCreateRuntime creates a new runtime definition by copying an existing one.
func (s *Service) CopyCreateRuntime(ctx context.Context, req *pbcenter.CopyCreateRuntimeRequest) (*pbcommon.SuccessResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, errors.NewRPCError(codes.InvalidArguments, err.Error())
	}
	// 仅校验操作
	if !s.isAllowed(req.Header, "CopyCreateRuntime") {
		return nil, errors.NewRPCError(codes.PermissionDenied, "Only priviliged user is allowed")
	}
	targetID := req.CopyFrom
	// copy from parent id, create a new runtime
	rtid, err := types.ParseUUID(targetID)
	if err != nil {
		return nil, errors.NewRPCError(codes.InvalidArguments, fmt.Sprintf("invalid copy_from format: %v", err))
	}
	// 检查被拷贝运行时是否存在
	runtimePO, err := s.runtimeService.GetRuntimeByID(rtid)
	if err != nil {
		return nil, errors.NewRPCError(codes.RuntimeNotFound, "runtime not found")
	}
	runtimeDef, err := helper.RuntimePOToSchema(runtimePO)
	if err != nil {
		return nil, errors.NewRPCError(codes.CreateRuntimeFailed, fmt.Sprintf("failed to convert runtime from database for copying: %v", err))
	}

	newDef, err := copyRuntimeDefinition(req, runtimeDef)
	if err != nil {
		return nil, errors.NewRPCError(codes.InvalidArguments, fmt.Sprintf("runtime validation failed: %v", err))
	}
	// 执行拷贝创建
	newPO, err := s.runtimeService.CreateRuntime(newDef)
	if err != nil {
		if errors.Is(err, &helper.ValidationError{}) {
			return nil, errors.NewRPCError(codes.InvalidArguments, fmt.Sprintf("runtime validation failed: %v", err))
		}
		return nil, errors.NewRPCError(codes.CreateRuntimeFailed, fmt.Sprintf("failed to copy create runtime: %v", err))
	}
	return &pbcommon.SuccessResponse{Id: newPO.ID.String()}, nil
}
