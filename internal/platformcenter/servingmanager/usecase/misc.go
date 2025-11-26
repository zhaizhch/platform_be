package usecase

import (
	"context"
	"fmt"
	"maps"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// executeInTx 是一个事务辅助函数，负责处理事务的开始、提交和回滚。
// 它接收一个业务逻辑函数作为参数，该函数会在事务内执行。
// 这种模式将事务管理的模板代码与具体的业务逻辑完全分离。
func executeInTx(ctx context.Context, db *gorm.DB, fn func(tx *gorm.DB) error) (err error) {
	tx := db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return fmt.Errorf("failed to begin transaction: %w", tx.Error)
	}

	defer func() {
		if p := recover(); p != nil {
			// 如果发生 panic，回滚事务并重新 panic
			tx.Rollback()
			panic(p)
		} else if err != nil {
			// 如果业务逻辑返回错误，回滚事务
			tx.Rollback()
		} else {
			// 如果一切正常，提交事务
			err = tx.Commit().Error
			if err != nil {
				err = fmt.Errorf("failed to commit transaction: %w", err)
			}
		}
	}()

	// 执行传入的业务逻辑
	err = fn(tx)

	return err
}

// ValidateReplicasDemand 校验部署模式与副本数量的匹配性
func ValidateReplicasDemand(
	mode api.ServingDeployMode,
	scaleInfo *api.ServingScaleInfo,
) error {
	if scaleInfo.Replicas <= 0 {
		return fmt.Errorf("%w: replicas is not set", api.ErrValidation)
	}
	switch mode {
	case api.ServingDeployModeSingleCPU, api.ServingDeployModeSingle, api.ServingDeployModeMulti:
		return nil
	case api.ServingDeployModeXpYdPool:
		if scaleInfo.Replicas != 1 {
			return fmt.Errorf("%w: xPyD pool mode only supports 1 instance, current instance count: %d",
				api.ErrValidation,
				scaleInfo.Replicas,
			)
		}
		if scaleInfo.PReplicas <= 0 {
			return fmt.Errorf("%w: p replicas is not set", api.ErrValidation)
		}
		if scaleInfo.DReplicas <= 0 {
			return fmt.Errorf("%w: d replicas is not set", api.ErrValidation)
		}
		return nil
	case api.ServingDeployModeXpYdMulti:
		if scaleInfo.PReplicas <= 0 {
			return fmt.Errorf("%w: p replicas is not set", api.ErrValidation)
		}
		if scaleInfo.DReplicas <= 0 {
			return fmt.Errorf("%w: d replicas is not set", api.ErrValidation)
		}
		return nil
	default:
		return fmt.Errorf("%w: unsupported deploy mode: %v", api.ErrValidation, mode)
	}
}

// BuildCurrentScaleInfo 构建当前的副本信息 (先不考虑autoscaling， 后续再考虑)
func BuildCurrentScaleInfo(task *api.ServingTaskPO) *api.ServingScaleInfo {
	scaleInfo := &api.ServingScaleInfo{
		Replicas:  task.DesiredReplicas,
		PReplicas: 0,
		DReplicas: 0,
	}

	// 根据部署模式设置P/D角色的副本数
	switch api.ServingDeployMode(task.DeployMode) {
	case api.ServingDeployModeXpYdMulti, api.ServingDeployModeXpYdPool:
		if task.Resources != nil && task.Resources.Roleset != nil {
			scaleInfo.PReplicas = task.Resources.Roleset.PReplicas
			scaleInfo.DReplicas = task.Resources.Roleset.DReplicas
		}
	default:
	}

	return scaleInfo
}

// ValidateResourceDemand 校验部署模式与资源配置的匹配性
func ValidateResourceDemand(
	mode api.ServingDeployMode,
	demand *api.ServingResourceDemand,
) ([]string, error) {
	switch mode {
	case api.ServingDeployModeSingleCPU:
		return nil, validateSingleCPUMode(demand.Resource)
	case api.ServingDeployModeSingle:
		mmodel, err := validateSingleMode(demand.Resource)
		return []string{mmodel}, err
	case api.ServingDeployModeMulti:
		mmodel, err := validateMultiMode(demand.Resource)
		return []string{mmodel}, err
	case api.ServingDeployModeXpYdPool:
		return validateXpYdPoolMode(demand.Roleset)
	default:
		return nil, fmt.Errorf("%w: unsupported deploy mode: %v", api.ErrValidation, mode)
	}
}

// validateSingleCPUMode 校验单节点CPU模式的资源配置
func validateSingleCPUMode(demand *api.InstanceResourceDemand) error {
	if demand == nil {
		return fmt.Errorf("%w: computing resource not configured", api.ErrValidation)
	}

	if demand.ResourcePerNode.AcceleratorCount > 0 {
		return fmt.Errorf("%w: accelerator configured in CPU mode", api.ErrValidation)
	}

	if demand.Nodes != 1 {
		return fmt.Errorf(
			"%w: wrong replica(%v) configured in single-node mode",
			api.ErrValidation,
			demand.Nodes,
		)
	}

	return nil
}

// validateSingleMode 校验单节点GPU模式的资源配置
func validateSingleMode(demand *api.InstanceResourceDemand) (string, error) {
	if demand == nil {
		return "", fmt.Errorf("%w: computing resource not configured", api.ErrValidation)
	}

	if demand.ResourcePerNode.AcceleratorCount == 0 {
		return "", fmt.Errorf("%w: accelerator not configured in GPU mode", api.ErrValidation)
	}

	if demand.Nodes != 1 {
		return "", fmt.Errorf(
			"%w: wrong replica(%v) configured in single-node mode",
			api.ErrValidation,
			demand.Nodes,
		)
	}

	return demand.AcceleratorMachineModel(), nil
}

// validateMultiMode 校验多节点模式的资源配置
func validateMultiMode(demand *api.InstanceResourceDemand) (string, error) {
	if demand == nil {
		return "", fmt.Errorf("%w: computing resource not configured", api.ErrValidation)
	}

	if demand.Nodes < 2 {
		return "", fmt.Errorf(
			"%w: less replicas(%v) configured in multi-nodes mode",
			api.ErrValidation,
			demand.Nodes,
		)
	}

	mmodel := demand.AcceleratorMachineModel()
	if mmodel == "" {
		return "", fmt.Errorf(
			"%w: computing resource not configured with accelerator in multi-nodes mode",
			api.ErrValidation,
		)
	}
	return mmodel, nil
}

// validateXpYdPoolMode 校验XpYdPool模式的资源配置
func validateXpYdPoolMode(demand *api.PDInstanceResourceDemand) ([]string, error) {
	if demand == nil || demand.Prefill == nil || demand.Decoder == nil {
		return nil, fmt.Errorf("%w: computing resource not configured", api.ErrValidation)
	}

	if demand.PReplicas < 1 {
		return nil, fmt.Errorf(
			"%w: less replicas(%v) configured in xPyD pool mode",
			api.ErrValidation,
			demand.PReplicas,
		)
	}

	if demand.DReplicas < 1 {
		return nil, fmt.Errorf(
			"%w: less replicas(%v) configured in xPyD pool mode",
			api.ErrValidation,
			demand.DReplicas,
		)
	}

	mmodels, err := demand.AcceleratorMachineModel()
	if err != nil {
		return nil, fmt.Errorf("%w: failed to get accelerator machine model: %w", api.ErrValidation, err)
	}

	if len(mmodels) != 1 {
		return nil, fmt.Errorf(
			"%w: computing resource not configured with accelerator in xPyD pool mode",
			api.ErrValidation,
		)
	}

	return mmodels, nil
}

// buildProjectLevelEntityNames 构建项目级别的实体名称映射
func buildProjectLevelEntityNames(
	header *common.Header,
	organizationID, projectID types.UUID,
) types.EntityNameMap {
	entityNames := make(types.EntityNameMap)
	entityNames[types.OwnerTypeOrganization] = make(map[types.UUID]string, 1)
	entityNames[types.OwnerTypeProject] = make(map[types.UUID]string, 1)

	entityNames[types.OwnerTypeOrganization][organizationID] = header.GetContext().OrganizationName
	entityNames[types.OwnerTypeProject][projectID] = header.GetContext().ProjectName

	return entityNames
}

// buildPlatformLevelEntityNames 构建平台或组织级别的实体名称映射
func buildPlatformLevelEntityNames(
	orgs, projects map[types.UUID]string,
) types.EntityNameMap {
	entityNames := make(types.EntityNameMap)
	entityNames[types.OwnerTypeOrganization] = make(map[types.UUID]string, len(orgs))
	entityNames[types.OwnerTypeProject] = make(map[types.UUID]string, len(projects))

	// 添加组织名称
	maps.Copy(entityNames[types.OwnerTypeOrganization], orgs)

	// 添加项目名称
	maps.Copy(entityNames[types.OwnerTypeProject], projects)

	return entityNames
}

// extractVisibleEntites 从组织单元字典中提取可见组织或项目ID列表
func extractVisibleEntites(entityMap map[types.UUID]string) []types.UUID {
	visibleEntites := make([]types.UUID, 0, len(entityMap))
	for entityID := range entityMap {
		visibleEntites = append(visibleEntites, entityID)
	}
	return visibleEntites
}

// getVisibleOrgAndProjects 通用的获取可见项目和实体名称映射的函数
// 这个函数可以被 servingTaskMgr 和 inferServiceMgr 共同使用
func getVisibleOrgAndProjects(
	ctx context.Context,
	header *common.Header,
	client client.ExternalClient,
	scopeType types.OwnerType,
	organizationID, projectID types.UUID,
) (types.EntityNameMap, error) {
	// 项目级别查询，直接构造包含当前context中组织和项目的map
	if scopeType == types.OwnerTypeProject {
		entityNames := buildProjectLevelEntityNames(header, organizationID, projectID)
		return entityNames, nil
	}

	// 平台或组织级别查询需要获取组织树
	orgs, projects, err := client.GetOrgUnitUserTree(ctx, header, scopeType)
	if err != nil {
		return nil, fmt.Errorf("failed to get org unit user tree: %w", err)
	}

	// 构建实体名称映射
	entityNames := buildPlatformLevelEntityNames(orgs, projects)

	if len(projects) == 0 {
		// 如果用户没有任何可见项目，返回空结果（安全考虑）
		return entityNames, nil
	}

	return entityNames, nil
}

// fetchUserNames 批量获取用户名称
func fetchUserNames(ctx context.Context,
	client client.ExternalClient,
	userIDList []int64,
) (map[int64]string, error) {
	if len(userIDList) == 0 {
		return make(map[int64]string), nil
	}

	userNames, err := client.GetNamesByUserIDs(ctx, userIDList)
	if err != nil {
		trace.GetLogger(ctx).Errorw("failed to get user names", "error", err)
		return nil, api.NewErrInternal(err)
	}
	return userNames, nil
}
