package store

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/api/helper"
	pb "gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/runtimemanager"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// RuntimeService 运行时服务
type RuntimeService struct {
	db *gorm.DB
}

// NewRuntimeService 创建运行时服务实例
func NewRuntimeService(db *gorm.DB) *RuntimeService {
	return &RuntimeService{db: db}
}

// GetRuntimes 获取运行时列表
func (s *RuntimeService) GetRuntimes(runtimeType string) ([]*api.RuntimePO, error) {
	//logger.Debug("Querying runtimes", "type", runtimeType)

	var runtimes []*api.RuntimePO
	db := s.db.Model(&api.RuntimePO{})

	// 构建查询条件
	if runtimeType != "" {
		//logger.Debug("Adding runtime type condition", "type", runtimeType)
		db = db.Where("runtime_type = ?", runtimeType)
	}

	// 执行查询
	if err := db.Find(&runtimes).Error; err != nil {
		//logger.Error(err, "Failed to query runtimes")
		return nil, fmt.Errorf("failed to query runtimes: %w", err)
	}

	return runtimes, nil
}

// GetRuntimeByName 根据Name获取运行时
func (s *RuntimeService) GetRuntimeByName(name string) (*api.RuntimePO, error) {
	if name == "" {
		return nil, helper.NewValidationError("name", "name is required")
	}
	runtime := &api.RuntimePO{}
	if err := s.db.First(runtime, "name = ?", name).Error; err != nil {
		return nil, err
	}
	return runtime, nil
}

// GetRuntimeByID 根据ID获取运行时
func (s *RuntimeService) GetRuntimeByID(id types.UUID) (*api.RuntimePO, error) {

	var runtime api.RuntimePO
	if err := s.db.First(&runtime, "id = ?", id.String()).Error; err != nil {
		return nil, err
	}

	return &runtime, nil
}

// DeleteRuntime 删除运行时
func (s *RuntimeService) DeleteRuntime(id types.UUID) error {

	runtime, err := s.GetRuntimeByID(id)
	if err != nil {
		return err
	}
	if runtime.Builtin {
		//logger.Info("Cannot delete builtin runtime", "id", id)
		return helper.NewValidationError("builtin", "cannot delete builtin runtime")
	}
	//执行删除
	if err := s.db.Delete(&api.RuntimePO{}, "id = ?", id).Error; err != nil {
		//logger.Error(err, "Failed to delete runtime", "id", id)
		return err
	}
	return nil
}

// CreateRuntime 创建运行时
func (s *RuntimeService) CreateRuntime(rtdef *pb.RuntimeDefinition) (*api.RuntimePO, error) {

	zap.S().Debugf("Creating runtime: name=%v", rtdef.Name)

	// 检查name是否已存在
	var count int64
	if err := s.db.Model(&api.RuntimePO{}).Where("name = ?", rtdef.Name).Count(&count).Error; err != nil {
		return nil, fmt.Errorf("failed to check runtime name: %w", err)
	}
	if count > 0 {
		return nil, helper.NewResourceExistsError("runtime", rtdef.Name)
	}

	// 检查display_name(project为空)或display_name+projct_id是否已存在
	if rtdef.ProjectId == "" {
		if err := s.db.Model(&api.RuntimePO{}).Where("display_name = ?", rtdef.DisplayName).Count(&count).Error; err != nil {
			return nil, fmt.Errorf("failed to check runtime display name: %w", err)
		}
	} else {
		if err := s.db.Model(&api.RuntimePO{}).Where("display_name = ? AND project_id = ?", rtdef.DisplayName, rtdef.ProjectId).Count(&count).Error; err != nil {
			return nil, fmt.Errorf("failed to check runtime display name in project: %w", err)
		}
	}
	if count > 0 {
		return nil, helper.NewResourceExistsError("runtime display name", rtdef.DisplayName)
	}

	// 转换为持久化对象
	runtimePO, err := helper.RuntimePOFromSchema(rtdef)
	if err != nil {
		return nil, fmt.Errorf("failed to convert runtime: %w", err)
	}

	if err := s.db.Create(runtimePO).Error; err != nil {
		return nil, err
	}

	return runtimePO, nil
}

// UpdateRuntime 更新运行时
func (s *RuntimeService) UpdateRuntime(rtdef *pb.RuntimeDefinition) (*api.RuntimePO, error) {

	runtimePO, err := helper.RuntimePOFromSchema(rtdef)
	if err != nil {
		return nil, err
	}
	// 执行更新
	if err := s.db.Save(runtimePO).Error; err != nil {
		return nil, err
	}

	return runtimePO, nil
}
