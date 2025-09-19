package usecase

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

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
