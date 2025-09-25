// Package business 模型仓库业务逻辑层工具函数
// 包含模型业务逻辑的辅助函数和工具方法
package business

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
)

// 组织单元类型常量
// 注意：组织单元类型常量已移动到 types.OrgUnitType* 中统一管理

// ============================================================================
// 数据处理工具函数
// ============================================================================

// processPagingParams 处理分页参数
// 复用common.types.NewPagingFromRequest逻辑，确保一致性
func (b *modelBusiness) processPagingParams(
	paging *common.PagingRequest,
) (pageNo, pageSize int32, sort, order string) {
	// 复用通用的分页处理逻辑
	pagingParams := types.NewPagingFromRequest(paging)

	return pagingParams.Page, pagingParams.PageSize, pagingParams.Sort, pagingParams.Order
}

// calculateTotalFileSize 计算文件列表的总大小
// 遍历JobFile数组，累加所有文件的大小
// 参数:
//   - files: JobFile数组，包含文件信息
//
// 返回:
//   - int64: 所有文件的总大小（字节）
// func (b *modelBusiness) calculateTotalFileSize(files []*api.JobFile) int64 {
// 	var totalSize int64
// 	for _, file := range files {
// 		if file != nil {
// 			totalSize += file.Size
// 		}
// 	}
// 	return totalSize
// }

// processMultiValueStrings 处理多值字符串参数
// 将可能包含逗号的字符串拆分成数组，并去除空白字符
// 参数:
//   - values: 字符串数组，每个字符串可能包含逗号分隔的多个值
//
// 返回:
//   - []string: 处理后的字符串数组
func (b *modelBusiness) processMultiValueStrings(values []string) []string {
	var result []string
	for _, value := range values {
		// 拆分可能包含逗号的字符串
		splitValues := strings.Split(value, ",")
		// 处理每个拆分后的值
		for _, sv := range splitValues {
			// 去除空白字符
			sv = strings.TrimSpace(sv)
			if sv != "" {
				result = append(result, sv)
			}
		}
	}
	return result
}

// calculateOwnerType 计算模型的拥有者类型
// 根据owner id、project id和organization id的值来确定拥有者类型
// 规则:
// - owner id、project id和organization id都有值时为OwnerTypeUser
// - 只有project id和organization id有值时为OwnerTypeProject
// - 只有organization id有值时为OwnerTypeOrganization
// - 所有都为空时为OwnerTypePlatform
func (b *modelBusiness) calculateOwnerType(apiModel *api.Model) {
	hasOwnerID := apiModel.OwnerID != nil && *apiModel.OwnerID != 0
	hasProjectID := apiModel.ProjectID != nil && *apiModel.ProjectID != ""
	hasOrganizationID := apiModel.OrganizationID != nil && *apiModel.OrganizationID != ""

	if hasOwnerID && hasProjectID && hasOrganizationID {
		apiModel.OwnerType = types.OwnerTypeUser
	} else if hasProjectID && hasOrganizationID {
		apiModel.OwnerType = types.OwnerTypeProject
	} else if hasOrganizationID {
		apiModel.OwnerType = types.OwnerTypeOrganization
	} else {
		apiModel.OwnerType = types.OwnerTypePlatform
	}
}

// ============================================================================
// 模型信息补全函数
// ============================================================================

// enrichModelWithAdditionalInfo 补全模型的附加信息
// 根据模型实体中的ID字段，查询并补全对应的名称字段
// 容错性 : 每个方法都有空值检查，避免不必要的gRPC调用
// 阻断性 : 单个字段补全失败会阻断整个流程并返回错误
// 参数:
//   - ctx: 上下文
//   - apiModel: API模型对象
//
// 返回:
//   - error: 处理失败时的错误信息
func (b *modelBusiness) enrichModelWithAdditionalInfo(
	ctx context.Context,
	apiModel *api.Model,
) error {
	// 使用批量接口处理单个模型
	return b.batchEnrichModelsWithAdditionalInfo(ctx, []*api.Model{apiModel})
}

// batchEnrichModelsWithAdditionalInfo 批量补充模型的额外信息，避免N+1查询问题
// 通过批量预加载所有需要的额外信息，然后一次性填充到所有模型中
// 参数:
//   - ctx: 上下文
//   - apiModels: 已包含基本信息的API模型对象列表
//
// 返回:
//   - error: 处理失败时的错误信息
//

func (b *modelBusiness) batchEnrichModelsWithAdditionalInfo(
	ctx context.Context,
	apiModels []*api.Model,
) error {
	if len(apiModels) == 0 {
		return nil
	}

	// 1. 使用批量名称补全函数补全CreatorName、OwnerName、OrganizationName、ProjectName
	err := b.batchEnrichNamesWithExternalAPIs(ctx, apiModels)
	if err != nil {
		return fmt.Errorf("failed to enrich names: %w", err)
	}

	// 2. 计算所有模型的OwnerType
	for _, model := range apiModels {
		b.calculateOwnerType(model)
	}

	return nil
}

// batchEnrichNamesWithExternalAPIs 批量补全用户、组织、项目名称
// 通过调用外部服务的批量接口来优化性能，避免N+1查询问题
//
// 参数:
//   - ctx: 上下文
//   - apiModels: 需要补全名称的模型列表
//
// 返回:
//   - error: 补全过程中的错误
//
//nolint:gocyclo // 批量处理逻辑复杂度较高，但为了性能优化是必要的
func (b *modelBusiness) batchEnrichNamesWithExternalAPIs(
	ctx context.Context,
	apiModels []*api.Model,
) error {
	if len(apiModels) == 0 {
		return nil
	}

	// 1. 收集所有需要查询的ID
	creatorIDs := make(map[int64]bool)
	ownerIDs := make(map[int64]bool)
	orgIDs := make(map[string]bool)
	projectIDs := make(map[string]bool)

	for _, model := range apiModels {
		if model.CreatorID != 0 {
			creatorIDs[model.CreatorID] = true
		}
		if model.OwnerID != nil && *model.OwnerID != 0 {
			ownerIDs[*model.OwnerID] = true
		}
		if model.OrganizationID != nil && *model.OrganizationID != "" {
			orgIDs[*model.OrganizationID] = true
		}
		if model.ProjectID != nil && *model.ProjectID != "" {
			projectIDs[*model.ProjectID] = true
		}
	}

	// 2. 批量查询用户名称
	userNames, err := b.batchGetUserNames(ctx, creatorIDs, ownerIDs)
	if err != nil {
		return fmt.Errorf("failed to batch get user names: %w", err)
	}

	// 3. 批量查询组织和项目名称
	orgNames, projectNames, err := b.batchGetOrgUnitNames(ctx, orgIDs, projectIDs)
	if err != nil {
		return fmt.Errorf("failed to batch get org unit names: %w", err)
	}

	// 4. 批量填充所有模型的名称信息
	for _, model := range apiModels {
		// 填充创建者名称
		if model.CreatorID != 0 {
			if name, exists := userNames[model.CreatorID]; exists {
				model.CreatorName = name
			}
		}

		// 填充拥有者名称
		if model.OwnerID != nil && *model.OwnerID != 0 {
			if name, exists := userNames[*model.OwnerID]; exists {
				model.OwnerName = name
			}
		}

		// 填充组织名称
		if model.OrganizationID != nil && *model.OrganizationID != "" {
			if name, exists := orgNames[*model.OrganizationID]; exists {
				model.OrganizationName = name
			}
		}

		// 填充项目名称
		if model.ProjectID != nil && *model.ProjectID != "" {
			if name, exists := projectNames[*model.ProjectID]; exists {
				model.ProjectName = name
			}
		}
	}

	return nil
}

// ============================================================================
// 外部服务集成函数
// ============================================================================

// batchGetUserNames 批量获取用户名称
// 通过AuthManager的批量接口获取用户名称，如果没有批量接口则逐个调用
//
//nolint:unparam // TODO实现中暂时总是返回nil
func (b *modelBusiness) batchGetUserNames(
	ctx context.Context,
	creatorIDs, ownerIDs map[int64]bool,
) (map[int64]string, error) {
	_ = ctx // 标记未使用的参数

	// 合并所有用户ID
	allUserIDs := make(map[int64]bool)
	for id := range creatorIDs {
		allUserIDs[id] = true
	}
	for id := range ownerIDs {
		allUserIDs[id] = true
	}

	if len(allUserIDs) == 0 {
		return make(map[int64]string), nil
	}

	// TODO: 未来调用AuthManager的批量接口
	// 如果AuthManager提供了BatchGetUsers或GetNamesByUserIds接口，使用批量查询

	// 临时实现：批量接口未实现，使用模拟数据
	userNames := make(map[int64]string)
	for id := range allUserIDs {
		userNames[id] = fmt.Sprintf("User-%d", id)
	}

	return userNames, nil
}

// batchGetOrgUnitNames 批量获取组织和项目名称
// 通过ProjectManager的GetOrgUnitsWithIDs接口批量获取组织和项目名称
//
// 参数:
//   - ctx: 上下文
//   - orgIDs: 组织ID集合
//   - projectIDs: 项目ID集合
//
// 返回:
//   - map[string]string: 组织ID到组织名称的映射
//   - map[string]string: 项目ID到项目名称的映射
//   - error: 批量查询过程中的错误
//
//nolint:unparam // TODO: 未来调用外部接口会返回有意义的error
func (b *modelBusiness) batchGetOrgUnitNames(
	ctx context.Context,
	orgIDs, projectIDs map[string]bool,
) (orgNames map[string]string, projectNames map[string]string, err error) {
	_ = ctx // 标记未使用的参数

	orgNames = make(map[string]string)
	projectNames = make(map[string]string)

	if len(orgIDs) == 0 && len(projectIDs) == 0 {
		return orgNames, projectNames, nil
	}

	// TODO: 调用ProjectManager的GetOrgUnitsWithIDs接口
	// 根据project.go中的GetOrgUnitsWithIDs函数，可以批量查询组织和项目信息
	// 示例代码:
	// import "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	// import "gitlab.bjuci.io/platform-be/internal/common/types"
	//
	// var orgUnits []*internalapi.OrgUnit
	// for orgID := range orgIDs {
	//     uuid, err := types.ParseUUID(orgID)
	//     if err != nil {
	//         continue
	//     }
	//     orgUnits = append(orgUnits, &internalapi.OrgUnit{
	//         Type: "organization",
	//         ID:   uuid,
	//     })
	// }
	// for projectID := range projectIDs {
	//     uuid, err := types.ParseUUID(projectID)
	//     if err != nil {
	//         continue
	//     }
	//     orgUnits = append(orgUnits, &internalapi.OrgUnit{
	//         Type: "project",
	//         ID:   uuid,
	//     })
	// }
	//
	// orgUnitMap, badIDs, err := internalapi.GetOrgUnitsWithIDs(b.db, orgUnits, false)
	// if err != nil {
	//     return nil, nil, err
	// }
	//
	// for id, orgUnit := range orgUnitMap {
	//     if orgUnit.Type == "organization" {
	//         orgNames[id] = orgUnit.Name
	//     } else if orgUnit.Type == "project" {
	//         projectNames[id] = orgUnit.Name
	//     }
	// }

	// 临时实现：使用模拟数据
	for id := range orgIDs {
		orgNames[id] = fmt.Sprintf("Org-%s", id[:8])
	}
	for id := range projectIDs {
		projectNames[id] = fmt.Sprintf("Project-%s", id[:8])
	}

	return orgNames, projectNames, nil
}

// ============================================================================
// 文件存储路径拼写函数
// ============================================================================

// BuildModelMountPath 构建模型逻辑挂载路径
// 根据不同的共享级别生成对应的路径格式
// 路径格式: <mount_point>/model_targets/0/organization_id/project_id/user_id/target_model_id/target_version_id
func BuildModelMountPath(
	organizationID, projectID *types.UUID,
	userID *int64,
	targetModelID, targetVersionID types.UUID,
) (string, error) {
	mountPoint := types.ModelStorageMountPoint
	modelTargets := types.ModelTargetsDir // 区分于model soource的"models"
	clusterID := types.DefaultClusterID   // 未来可能会有多个cluster，路径中预留cluster id以备扩展

	var pathComponents []string
	pathComponents = append(pathComponents, mountPoint, modelTargets)

	// 根据参数判断共享级别并设置路径组件
	if organizationID == nil && projectID == nil && userID == nil {
		// 平台级共享模型：organization_id、project_id和user_id都为空
		// 不添加任何额外组件
		_ = clusterID // 增加有意的空操作，避免lint empty-block error
	} else if organizationID != nil && projectID == nil && userID == nil {
		// 组织级共享模型：organization_id是共享组织的uuid，project_id、user_id为空
		pathComponents = append(pathComponents, clusterID, organizationID.String())
	} else if organizationID != nil && projectID != nil && userID == nil {
		// 项目级共享模型：organization_id和project_id是共享项目所在的组织和项目uuid，user_id为空
		pathComponents = append(pathComponents, clusterID, organizationID.String(), projectID.String())
	} else if organizationID != nil && projectID != nil && userID != nil {
		// 私人模型：organization_id、project_id和user_id是owner所在的组织、项目uuid和个人id
		pathComponents = append(pathComponents, clusterID, organizationID.String(), projectID.String(), fmt.Sprintf("%d", *userID))
	} else {
		// 其他情况，参数组合无效
		return "", fmt.Errorf("invalid parameter combination for model mount path")
	}

	// 添加目标模型ID和版本ID
	pathComponents = append(pathComponents, targetModelID.String(), targetVersionID.String())

	// 使用strings.Join避免空字符串导致的连续斜杠
	return "/" + strings.Join(pathComponents, "/"), nil
}

// BuildPlatformModelMountPath 构建平台级共享模型挂载路径
func BuildPlatformModelMountPath(targetModelID, targetVersionID types.UUID) (string, error) {
	return BuildModelMountPath(nil, nil, nil, targetModelID, targetVersionID)
}

// BuildOrganizationModelMountPath 构建组织级共享模型挂载路径
func BuildOrganizationModelMountPath(organizationID, targetModelID, targetVersionID types.UUID) (string, error) {
	return BuildModelMountPath(&organizationID, nil, nil, targetModelID, targetVersionID)
}

// BuildProjectModelMountPath 构建项目级共享模型挂载路径
func BuildProjectModelMountPath(organizationID, projectID, targetModelID, targetVersionID types.UUID) (string, error) {
	return BuildModelMountPath(&organizationID, &projectID, nil, targetModelID, targetVersionID)
}

// BuildPrivateModelMountPath 构建私人模型挂载路径
func BuildPrivateModelMountPath(
	organizationID, projectID, targetModelID, targetVersionID types.UUID,
	userID int64,
) (string, error) {
	return BuildModelMountPath(&organizationID, &projectID, &userID, targetModelID, targetVersionID)
}

// BuildDownloadModelStoragePath 构建下载方式的模型文件存储路径
// 参数:
//   - sourceModelID: 源模型标识（包含组织和模型信息， 格式xx/xx）
//   - sourceVersion: 源版本标识
//
// 返回: /data/models/sourceModelID/sourceVersion
func BuildDownloadModelStoragePath(sourceModelID, sourceVersion string) string {
	mountPoint := types.ModelStorageMountPoint
	objectRoot := types.ModelSourcesDir
	return fmt.Sprintf("/%s/%s/%s/%s", mountPoint, objectRoot, sourceModelID, sourceVersion)
}

// BuildUploadModelStoragePath 构建大文件上传和另存为的模型文件存储路径
// 参数:
//   - objectUUID: 模型版本源ID（由系统生成的UUID）
//
// 返回: /data/models/objectUUID
func BuildUploadModelStoragePath(objectUUID types.UUID) string {
	mountPoint := types.ModelStorageMountPoint
	objectRoot := types.ModelSourcesDir
	return fmt.Sprintf("/%s/%s/%s", mountPoint, objectRoot, objectUUID.String())
}

// ============================================================================
// 作业状态管理函数
// ============================================================================

// UpdateJobStatus 更新作业状态
// 更新模型相关作业的状态，如下载任务、训练任务等
// 参数:
//   - ctx: 上下文
//   - req: 更新作业状态请求，包含作业信息和新状态
//
// 返回:
//   - error: 更新失败时的错误信息
func (b *modelBusiness) UpdateJobStatus(ctx context.Context, req *api.UpdateJobStatusRequest) error {
	if req == nil {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "update job status request is nil")
	}

	if len(req.Jobs) == 0 {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "jobs list is empty")
	}

	// 验证每个作业信息
	for i, job := range req.Jobs {
		if job == nil {
			return commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"job at index %d is nil",
				i,
			)
		}
		if job.SourceID == "" {
			return commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"source id at index %d is empty",
				i,
			)
		}
	}

	// 处理作业状态更新
	for _, job := range req.Jobs {
		// 验证作业的TotalSize和Files字段
		if job.Files != nil {
			filesBytes, err := json.Marshal(job.Files)
			if err != nil {
				return commonerrors.NewRPCErrorf(
					codes.InvalidArguments,
					"failed to marshal job files: %v",
					err,
				)
			}

			// 验证Files字段格式
			if err := domain.ValidateFiles(filesBytes); err != nil {
				if domain.IsValidationError(err) {
					return commonerrors.NewRPCErrorf(
						codes.InvalidArguments,
						"job files validation failed: %v",
						err,
					)
				}
				return commonerrors.NewRPCErrorf(
					codes.ModelRepoFailOnDBOperations,
					"job files validation error: %v",
					err,
				)
			}
		}

		// 验证TotalSize字段
		if err := domain.ValidateTotalSize(job.TotalSize); err != nil {
			if domain.IsValidationError(err) {
				return commonerrors.NewRPCErrorf(
					codes.InvalidArguments,
					"job total size validation failed: %v",
					err,
				)
			}
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"job total size validation error: %v",
				err,
			)
		}

		// TODO: 根据SourceID确定作业类型并处理
		// 目前简化处理，直接更新状态
		if err := b.updateJobStatusInternal(ctx, job); err != nil {
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to update job %s: %v",
				job.SourceID,
				err,
			)
		}
	}

	return nil
}

// updateJobStatusInternal 内部作业状态更新方法
//
//nolint:unparam // TODO实现中暂时总是返回nil
func (b *modelBusiness) updateJobStatusInternal(ctx context.Context, job *api.JobStatus) error {
	_ = ctx
	// TODO: 根据SourceID确定具体的作业类型并调用相应的处理方法
	// 目前简化处理，仅记录日志
	zap.S().Infof("Updating job %s to status %s", job.SourceID, job.Status)

	// 当作业完成时，记录文件信息
	if job.Status == "SUCCESS" && job.Files != nil && len(job.Files) > 0 {
		zap.S().Infof("Job %s completed with %d files, total size: %d bytes",
			job.SourceID, len(job.Files), job.TotalSize)
		// TODO: 根据SourceID更新对应的ModelRevisionSource实体的Files和TotalSize字段
		// 这里需要调用Repository层来更新数据库记录
	}

	return nil
}

// func (b *modelBusiness) updateModelDownloadJobStatus(ctx context.Context, job *api.JobStatus) error {
// 	_ = ctx
// 	// TODO: 根据作业状态更新对应的模型版本源状态
// 	// 1. 根据JobID查找对应的模型版本源
// 	// 2. 根据作业状态更新版本源状态
// 	// 3. 如果下载完成，更新文件存储路径

// 	zap.S().Infof("Updating model download job %s to status %s", job.SourceID, job.Status)
// 	return nil
// }

// // updateModelImportJobStatus 更新模型导入作业状态
// func (b *modelBusiness) updateModelImportJobStatus(ctx context.Context, job *api.JobStatus) error {
// 	_ = ctx
// 	// TODO: 根据作业状态更新对应的模型版本状态
// 	// 1. 根据JobID查找对应的模型版本
// 	// 2. 根据作业状态更新版本状态
// 	// 3. 如果导入完成，更新版本为可用状态

// 	zap.S().Infof("Updating model import job %s to status %s", job.SourceID, job.Status)
// 	return nil
// }

// ============================================================================
// 权限控制函数
// ============================================================================

// isModelAccessible 检查用户是否有权限访问指定模型
// 使用GetOrgUnitsUserHasPermission接口检查用户的view权限
// 参数:
//   - entity: 模型实体
//   - userInfo: 用户信息
//   - currentOrgID: 当前组织ID（可选，用于验证一致性）
//   - currentProjectID: 当前项目ID（可选，用于验证一致性）
//
// 返回:
//   - bool: 是否有权限访问
//
//nolint:gocyclo // 权限检查逻辑复杂度较高，但为了安全性是必要的
func (b *modelBusiness) isModelAccessible(
	entity *domain.ModelEntity,
	userInfo map[string]string,
	currentOrgID *string,
	currentProjectID *string,
) bool {
	// 如果没有用户信息，默认拒绝访问
	if userInfo == nil || userInfo["id"] == "" {
		return false
	}

	// 检查模型是否为平台级别（公开模型）
	if entity.OrganizationID == nil && entity.ProjectID == nil {
		return true // 平台级别模型，所有用户都可以访问
	}

	// 验证当前组织ID和项目ID与模型的一致性（如果提供了的话）
	if currentOrgID != nil && entity.OrganizationID != nil && !entity.OrganizationID.IsEmpty() {
		if *currentOrgID != entity.OrganizationID.String() {
			return false // 组织ID不一致
		}
	}
	if currentProjectID != nil && entity.ProjectID != nil && !entity.ProjectID.IsEmpty() {
		if *currentProjectID != entity.ProjectID.String() {
			return false // 项目ID不一致
		}
	}

	// 临时实现：直接给与所有权限，跳过GetOrgUnitsUserHasPermission调用
	// TODO: 等GetOrgUnitsUserHasPermission实现后，恢复原有逻辑
	// 解析用户ID
	// userIDStr := userInfo["id"]
	// userID, err := strconv.ParseInt(userIDStr, 10, 64)
	// if err != nil {
	//	return false
	// }
	// 获取用户在管理模式下的权限信息
	// inManagementMode := userInfo["inManagementMode"] == "true"
	// orgUnits, err := internalapi.GetOrgUnitsUserHasPermission(userID, string(domain.PermissionView), inManagementMode)
	// if err != nil {
	//	return false
	// }
	// 临时返回平台级别权限
	orgUnits := []internalapi.OrgUnit{{Type: types.OrgUnitTypePlatform}}

	// 检查模型所在的组织或项目是否在用户有权限的列表中
	for _, orgUnit := range orgUnits {
		// 检查平台级别权限 - 平台管理员可以访问所有模型
		if orgUnit.Type == types.OrgUnitTypePlatform {
			return true
		}

		// TODO 这里应该是嵌套的检查，项目和组织都要对才行
		// 检查项目级别权限
		if entity.ProjectID != nil && !entity.ProjectID.IsEmpty() {
			if orgUnit.Type == types.OrgUnitTypeProject && !orgUnit.ID.IsEmpty() &&
				orgUnit.ID.String() == entity.ProjectID.String() {
				return true
			}
		}
		// 检查组织级别权限
		if entity.OrganizationID != nil && !entity.OrganizationID.IsEmpty() {
			if orgUnit.Type == types.OrgUnitTypeOrganization && !orgUnit.ID.IsEmpty() &&
				orgUnit.ID.String() == entity.OrganizationID.String() {
				return true
			}
		}

	}

	// 默认拒绝访问
	return false
}

// hasModelPermission 检查用户是否有指定模型的特定权限
// 使用GetOrgUnitsUserHasPermission接口检查用户的特定权限
// 参数:
//   - ctx: 上下文
//   - modelID: 模型ID
//   - userInfo: 用户信息
//   - permission: 权限类型（ModelPermission，如domain.PermissionView等）
//   - currentOrgID: 当前组织ID（可选，用于验证一致性）
//   - currentProjectID: 当前项目ID（可选，用于验证一致性）
//
// 返回:
//   - bool: 是否有权限
//   - error: 检查过程中的错误
//
//nolint:gocyclo // 权限验证逻辑复杂度较高，但为了安全性是必要的
func (b *modelBusiness) hasModelPermission(
	ctx context.Context,
	modelID string,
	userInfo map[string]string,
	permission domain.ModelPermission,
	currentOrgID *string,
	currentProjectID *string,
) (bool, error) {
	// 解析模型ID
	uuid, err := types.ParseUUID(modelID)
	if err != nil {
		return false, commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", err)
	}

	// 获取模型实体
	entity, err := b.modelRepo.GetModelByID(ctx, b.db, &uuid)
	if err != nil {
		return false, err
	}

	if entity == nil {
		return false, commonerrors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
	}

	// 如果没有用户信息，默认拒绝
	if userInfo == nil || userInfo["id"] == "" {
		return false, nil
	}

	// 检查模型是否为平台级别（公开模型）
	if entity.OrganizationID == nil && entity.ProjectID == nil {
		// 平台级别模型，普通用户只允许view和use权限，平台管理员可以更多权限
		// 临时实现：平台级别模型允许所有权限 // TODO 等权限系统完善后再细化
		return true, nil
	}

	// 验证当前组织ID和项目ID与模型的一致性（如果提供了的话）
	if currentOrgID != nil && entity.OrganizationID != nil && !entity.OrganizationID.IsEmpty() {
		if *currentOrgID != entity.OrganizationID.String() {
			return false, nil // 组织ID不一致
		}
	}
	if currentProjectID != nil && entity.ProjectID != nil && !entity.ProjectID.IsEmpty() {
		if *currentProjectID != entity.ProjectID.String() {
			return false, nil // 项目ID不一致
		}
	}

	// 临时实现：直接给与所有权限，跳过GetOrgUnitsUserHasPermission调用
	// TODO: 等GetOrgUnitsUserHasPermission实现后，恢复原有逻辑
	// 解析用户ID
	// userIDStr := userInfo["id"]
	// userID, err := strconv.ParseInt(userIDStr, 10, 64)
	// if err != nil {
	//	return false, nil
	// }
	// 获取用户在管理模式下的权限信息
	// inManagementMode := userInfo["inManagementMode"] == "true"
	// orgUnits, err := internalapi.GetOrgUnitsUserHasPermission(userID, string(permission), inManagementMode)
	// if err != nil {
	//	return false, nil
	// }
	// 临时返回平台级别权限
	_ = permission
	orgUnits := []internalapi.OrgUnit{{Type: types.OrgUnitTypePlatform}}

	// 检查模型所在的组织或项目是否在用户有权限的列表中
	for _, orgUnit := range orgUnits {
		// 检查平台级别权限 - 平台管理员可以访问所有模型
		if orgUnit.Type == types.OrgUnitTypePlatform {
			return true, nil
		}

		// TODO 应该是嵌套判断，都满足才是满足
		// 检查组织级别权限
		if entity.OrganizationID != nil && !entity.OrganizationID.IsEmpty() {
			if orgUnit.Type == types.OrgUnitTypeOrganization && !orgUnit.ID.IsEmpty() &&
				orgUnit.ID.String() == entity.OrganizationID.String() {
				return true, nil
			}
		}

		// 检查项目级别权限
		if entity.ProjectID != nil && !entity.ProjectID.IsEmpty() {
			if orgUnit.Type == types.OrgUnitTypeProject && !orgUnit.ID.IsEmpty() &&
				orgUnit.ID.String() == entity.ProjectID.String() {
				return true, nil
			}
		}
	}

	// 默认拒绝访问
	return false, nil
}

// ============================================================================
// 上下文工具函数
// ============================================================================

// getUserInfoFromContext 从上下文中获取用户信息
// 返回包含用户ID等信息的map
func getUserInfoFromContext(ctx context.Context) map[string]string {
	// 从上下文中获取Header信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok || header == nil {
		return map[string]string{}
	}

	// 从Header中提取用户信息
	if header.User == nil {
		return map[string]string{}
	}

	userInfo := map[string]string{
		"id":       fmt.Sprintf("%d", header.User.Id),
		"username": header.User.Username,
	}

	// 添加管理模式信息
	if header.Context != nil {
		userInfo["inManagementMode"] = fmt.Sprintf("%t", header.Context.InManagementMode)
	} else {
		userInfo["inManagementMode"] = "false"
	}

	return userInfo
}

// getCurrentOrgIDFromContext 从上下文中获取当前组织ID
func getCurrentOrgIDFromContext(ctx context.Context) string {
	// 从上下文中获取Header信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok || header == nil || header.Context == nil {
		return ""
	}

	return header.Context.OrganizationId
}

// getCurrentProjectIDFromContext 从上下文中获取当前项目ID
func getCurrentProjectIDFromContext(ctx context.Context) string {
	// 从上下文中获取Header信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok || header == nil || header.Context == nil {
		return ""
	}

	return header.Context.ProjectId
}

// ============================================================================
// 其他工具函数
// ============================================================================

// // fakeValidationPlaceholder 占位函数，用于验证enrichment输入参数
// // 返回业务格式错误以避免函数总是返回nil的警告
// // TODO: 当第三方服务集成完成后，可以移除此占位函数
// func (b *modelBusiness) fakeValidationPlaceholder(input interface{}) error {
// 	if input == nil {
// 		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "enrichment input cannot be nil")
// 	}
// 	return nil
// }

// getModelUnitSeparateLists 将模型单元按类型分组
// 参考getSeparateLists函数的实现
func (b *modelBusiness) getModelUnitSeparateLists(
	modelUnits []*api.ModelUnit,
) (models []types.UUID, revisions []types.UUID) {
	models = make([]types.UUID, 0, len(modelUnits))
	revisions = make([]types.UUID, 0, len(modelUnits))

	for _, unit := range modelUnits {
		switch unit.Type {
		case "model":
			models = append(models, unit.ID)
		case "revision":
			revisions = append(revisions, unit.ID)
		}
	}
	return models, revisions
}

// getModelUnitLackedIDs 获取源ID中不存在于结果列表的ID
// 参考getLackedIds函数的实现
func (b *modelBusiness) getModelUnitLackedIDs(
	sourceIDs []types.UUID,
	resultMap map[string]*api.ModelUnitInfo,
) []types.UUID {
	lackedIDs := make([]types.UUID, 0, len(sourceIDs))
	for _, id := range sourceIDs {
		if _, exists := resultMap[id.String()]; !exists {
			lackedIDs = append(lackedIDs, id)
		}
	}
	return lackedIDs
}
