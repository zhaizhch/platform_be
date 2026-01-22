package business

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/constants"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/mapper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// modelRevisionBusiness 模型版本业务逻辑实现
type modelRevisionBusiness struct {
	revisionRepo   repo.ModelRevisionRepo
	revisionMapper *mapper.RevisionMapper
	modelRepo      repo.ModelRepo
	modelMapper    *mapper.ModelMapper
	db             *gorm.DB
	workerClient   clients.WorkerClient
	externalClient clients.ExternalClient
	quotaClient    clients.QuotaManagerClient  // 配额管理客户端，用于配额扣除和释放
	ticketClient   clients.TicketManagerClient // 工单管理客户端，用于创建工单
	jobClient      clients.JobClient           // Job客户端，用于检查版本是否正在被任务使用
}

// NewModelRevisionBusiness 创建模型版本业务逻辑实例
// 参数:
//   - revisionRepo: 模型版本数据访问层接口
//   - modelRepo: 模型数据访问层接口
//   - revisionMapper: 版本数据映射器
//   - modelMapper: 模型数据映射器
//   - db: GORM数据库连接实例
//   - workerClient: Worker客户端，用于文件操作
//   - externalClient: 外部服务客户端，用于访问ProjectManager和IAM服务
//   - quotaClient: 配额管理客户端，用于配额扣除和释放
//   - ticketClient: 工单管理客户端，用于创建工单
//   - jobClient: Job客户端，用于检查版本是否正在被任务使用
//
// 返回:
//   - ModelRevisionBusiness: 模型版本业务逻辑接口实现
func NewModelRevisionBusiness(
	revisionRepo repo.ModelRevisionRepo,
	modelRepo repo.ModelRepo,
	revisionMapper *mapper.RevisionMapper,
	modelMapper *mapper.ModelMapper,
	db *gorm.DB,
	workerClient clients.WorkerClient,
	externalClient clients.ExternalClient,
	quotaClient clients.QuotaManagerClient,
	ticketClient clients.TicketManagerClient,
	jobClient clients.JobClient,
) ModelRevisionBusiness {
	return &modelRevisionBusiness{
		revisionRepo:   revisionRepo,
		modelRepo:      modelRepo,
		revisionMapper: revisionMapper,
		modelMapper:    modelMapper,
		db:             db,
		workerClient:   workerClient,
		externalClient: externalClient,
		quotaClient:    quotaClient,
		ticketClient:   ticketClient,
		jobClient:      jobClient,
	}
}

// createServiceHeaderForWorker 创建用于调用 worker 的 service header
// 保留原始 header 的 trace 信息以便链路追踪
func createServiceHeaderForWorker(header *common.Header) *common.Header {
	serviceHeader := util.CreateServiceHeader()
	// 保留原始 header 的 trace 信息以便链路追踪
	if header != nil && header.Trace != nil {
		serviceHeader.Trace = header.Trace
	}
	return serviceHeader
}

// validateCreateRevisionRequest 验证创建版本请求的基本参数
// 包括请求参数、模型ID、版本名称唯一性、导入方法相关字段等
func (b *modelRevisionBusiness) validateCreateRevisionRequest(
	ctx context.Context,
	req *api.CreateModelRevisionRequest,
	modelUUID types.UUID,
) error {
	if req == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "create model revision request is nil")
	}
	if req.ModelID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 验证版本名称在模型内部唯一性
	if req.Revision != nil && req.Revision.Name != "" {
		if err := validateRevisionNameUniqueness(ctx, b.revisionRepo, b.db, modelUUID, req.Revision.Name); err != nil {
			return err
		}
	}

	// 验证Manual upload时upload_estimated_size字段必须存在且格式正确
	if req.Revision != nil && req.Revision.ImportMethod == types.ImportMethodManualUpload {
		if req.Revision.UploadEstimatedSize == nil {
			return errors.NewRPCErrorf(
				codes.InvalidArguments,
				"upload_estimated_size is required for manual upload",
			)
		}

		if *req.Revision.UploadEstimatedSize <= 0 {
			return errors.NewRPCErrorf(
				codes.InvalidArguments,
				"upload_estimated_size must be greater than 0, got: %d",
				*req.Revision.UploadEstimatedSize,
			)
		}

		// 验证Manual upload时upload_model_id字段必须存在且格式正确
		if req.Revision.UploadModelID == nil {
			return errors.NewRPCErrorf(
				codes.InvalidArguments,
				"upload_model_id is required for manual upload",
			)
		}

		if *req.Revision.UploadModelID == "" {
			return errors.NewRPCErrorf(
				codes.InvalidArguments,
				"upload_model_id cannot be empty for manual upload",
			)
		}
	}

	return nil
}

// validateModelForRevisionCreation 验证模型是否允许创建版本
// 包括权限检查、模型类型检查等
// 注意：此函数仅用于非 SHARE import method，SHARE 方法在 CreateModelRevision 中已完全跳过此验证
// modelEntity 参数：已获取的模型实体，避免重复查询数据库
func (b *modelRevisionBusiness) validateModelForRevisionCreation(
	modelEntity *domain.ModelEntity,
	userID int64,
	currentOrgUUID, currentProjectUUID types.UUID,
	inManagementMode bool,
) error {
	canCreate, err := CanCreateRevision(modelEntity)
	if err != nil {
		return err
	}
	if !canCreate {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionShareNotAllowed,
			"shared models cannot create new revisions",
		)
	}

	// 检查模型是否属于当前组织或项目
	// CreateModelRevision failOnNonActive 设置为 true
	if err := CheckModelBelongsTo(
		modelEntity,
		userID,
		currentOrgUUID,
		currentProjectUUID,
		inManagementMode,
		b.externalClient,
		true,
	); err != nil {
		// 保留原始错误消息，因为不同的错误原因有不同的消息：
		// - "model does not belong to you" (个人模型，用户不是所有者)
		// - "model does not belong to your project" (项目不匹配)
		// - "model does not belong to your organization" (组织不匹配)
		return err
	}

	// 检查创建版本的用户是否是模型所有者
	if modelEntity.OwnerID != nil && *modelEntity.OwnerID != userID {
		return errors.NewRPCErrorf(codes.PermissionDenied, "you are not the owner of the model")
	}

	return nil
}

// buildRevisionEntityFromRequest 根据请求构建版本实体
// 包括实体转换、验证、UUID生成等
// 这是一个可复用的方法，供CreateModel和CreateModelRevision共同使用
func (b *modelRevisionBusiness) buildRevisionEntityFromRequest(
	req *api.CreateModelRevisionRequest,
	modelUUID types.UUID,
) (*domain.ModelRevisionEntity, error) {
	// 将API请求转换为Domain实体
	entity, mapperErr := b.revisionMapper.CreateRequestToEntity(req, modelUUID)
	if mapperErr != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to convert request to entity: %v",
			mapperErr,
		)
	}
	if entity == nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionCreateFailed, "entity is nil")
	}

	// 验证实体的TotalSize和Files字段
	if validationErr := domain.ValidateModelRevisionEntity(entity); validationErr != nil {
		if domain.IsValidationError(validationErr) {
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"validation failed: %v",
				validationErr,
			)
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"validation error: %v",
			validationErr,
		)
	}

	// 生成UUID
	entity.ID = types.NewUUID()

	return entity, nil
}

// fetchModelSize 根据导入方式获取模型大小
// 对于 DOWNLOAD 和 SAVE_AS 方式，会调用 worker 获取大小（网络请求）
// 对于 SHARE 和 MANUAL_UPLOAD 方式，不需要网络请求
//
//nolint:gocyclo,funlen // 函数需要处理多种导入方式，复杂度较高但逻辑清晰
func (b *modelRevisionBusiness) fetchModelSize(
	ctx context.Context,
	req *api.CreateModelRevisionRequest,
	modelEntity *domain.ModelEntity,
	header *common.Header,
) (int64, error) {
	logger := trace.GetLogger(ctx)

	switch req.Revision.ImportMethod {
	case types.ImportMethodDownload:
		// 验证下载源信息的完整性
		if modelEntity.SourceWebsite == nil || *modelEntity.SourceWebsite == "" ||
			modelEntity.SourceModelID == nil || *modelEntity.SourceModelID == "" {
			return 0, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"source_website and source_model_id are required for download method",
			)
		}

		// 构造源信息
		sourceVersion := ""
		if req.Revision.SourceVersion != nil {
			sourceVersion = *req.Revision.SourceVersion
		}
		sourceInfo := map[string]interface{}{
			"source_website":  *modelEntity.SourceWebsite,
			"source_model_id": *modelEntity.SourceModelID,
			"source_version":  sourceVersion,
		}

		// 调用 worker 获取下载模型的大小
		logger.Infof("Getting download model size")
		serviceHeader := createServiceHeaderForWorker(header)
		size, err := b.workerClient.GetDownloadModelSize(ctx, serviceHeader, sourceInfo)
		if err != nil {
			return 0, errors.NewRPCErrorf(
				codes.ModelRepoRevisionCreateFailed,
				"failed to get download model size: %v",
				err,
			)
		}
		return size, nil

	case types.ImportMethodSaveAs:
		// 验证 SaveAsStoragePath 字段必须存在
		if req.Revision.SaveAsStoragePath == "" {
			return 0, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"save_as_storage_path is required for save as method",
			)
		}

		// 解析 SaveAsStoragePath 为 saveas 相对路径
		relativeSaveAsPath, err := mapper.ParsePathFromAPI(
			req.Revision.SaveAsStoragePath,
			mapper.ModelPathTypeSaveAs,
		)
		if err != nil {
			return 0, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"invalid saveas_storage_path format: %v",
				err,
			)
		}

		// 调用 worker 获取本地模型的大小
		logger.Infof("Getting local model size with relative path: %s", relativeSaveAsPath)
		serviceHeader := createServiceHeaderForWorker(header)
		size, err := b.workerClient.GetLocalModelSize(ctx, serviceHeader, relativeSaveAsPath)
		if err != nil {
			return 0, errors.NewRPCErrorf(
				codes.ModelRepoRevisionCreateFailed,
				"failed to get local model size: %v",
				err,
			)
		}
		return size, nil

	case types.ImportMethodManualUpload:
		// ManualUpload 方式使用预估大小
		if req.Revision.UploadEstimatedSize == nil || *req.Revision.UploadEstimatedSize <= 0 {
			return 0, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"upload_estimated_size is required and must be greater than 0 for manual upload",
			)
		}
		return *req.Revision.UploadEstimatedSize, nil

	case types.ImportMethodShare:
		// SHARE 方式从源版本获取 total size (从 extra info 中获取)
		// 注意：调用方 CreateModelRevision 负责填充 ExtraInfo["source_revision_id"]
		sourceRevisionIDStr, ok := req.Revision.ExtraInfo["source_revision_id"].(string)
		if !ok || sourceRevisionIDStr == "" {
			return 0, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"source_revision_id is required in extra_info for share method",
			)
		}

		// 获取源版本信息
		sourceRevisionID, err := types.ParseUUID(sourceRevisionIDStr)
		if err != nil {
			return 0, errors.NewRPCErrorf(codes.InvalidArguments, "invalid source revision id: %v", err)
		}

		sourceRevision, err := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &sourceRevisionID)
		if err != nil {
			if stderrors.Is(err, domain.ErrEntityNotFound) {
				return 0, errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "source revision not found")
			}
			return 0, errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get source revision: %v", err)
		}

		if sourceRevision.TotalSize <= 0 {
			return 0, errors.NewRPCErrorf(codes.InvalidArguments, "source revision has invalid total size")
		}
		return sourceRevision.TotalSize, nil

	default:
		return 0, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"unsupported import method: %s",
			req.Revision.ImportMethod,
		)
	}
}

// createRevisionRecordTx 创建模型版本记录（DB Transaction 1）
// 仅包含数据库操作，不包含耗时的网络请求
//
// 业务流程:
// 1. 设置 TotalSize
// 2. 生成 FileMountPath
// 3. 创建 Source 记录（仅 MANUAL_UPLOAD）
// 4. 创建 Revision 记录
// 5. 更新 Model 状态
func (b *modelRevisionBusiness) createRevisionRecordTx(
	ctx context.Context,
	tx *gorm.DB,
	req *api.CreateModelRevisionRequest,
	modelUUID types.UUID,
	modelEntity *domain.ModelEntity,
	revisionEntity *domain.ModelRevisionEntity,
	totalSize int64,
) error {
	logger := trace.GetLogger(ctx)

	// 1. 设置 revision 的 TotalSize
	revisionEntity.TotalSize = totalSize
	logger.Infof("Set revision TotalSize: revisionID=%s, size=%d bytes", revisionEntity.ID.String(), totalSize)

	// 2. 根据模型的归属关系生成FileMountPath
	mountPath, mountPathErr := b.generateMountPathFromModel(modelEntity, modelUUID, revisionEntity.ID)
	if mountPathErr != nil {
		logger.Errorw("Failed to generate mount path",
			"org_id", modelEntity.OrganizationID,
			"project_id", modelEntity.ProjectID,
			"error", mountPathErr,
		)
		return mountPathErr
	}
	revisionEntity.FileMountPath = &mountPath
	logger.Debugf("Generated FileMountPath: %s", mountPath)

	// 3. 处理 source 创建 (仅 MANUAL_UPLOAD 方式需要提前创建 source)
	// DOWNLOAD 和 SAVE_AS 方式的 source 会在 worker 中创建
	if req.Revision.ImportMethod == types.ImportMethodManualUpload {
		// 生成 sourceID
		sourceID := types.NewUUID()

		// 生成 storagePath（路径格式由 Platform Center 和 Worker 约定）
		storagePath := BuildUploadModelStoragePath(sourceID)

		// 创建ModelRevisionSourceEntity
		sourceEntity, createSourceErr := b.createRevisionSourceFromRequest(ctx, tx, req, sourceID, storagePath)
		if createSourceErr != nil {
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionManualUploadFailed,
				"failed to create revision source for manual upload: %v",
				createSourceErr,
			)
		}

		logger.Debugf("Creating source entity: sourceID=%s", sourceEntity.ID.String())
		if createSourceDBErr := tx.Create(sourceEntity).Error; createSourceDBErr != nil {
			logger.Errorf("Failed to create revision source in database: sourceID=%s, error=%v",
				sourceEntity.ID.String(), createSourceDBErr)
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionManualUploadFailed,
				"failed to create revision source in database for manual upload: %v",
				createSourceDBErr,
			)
		}

		// 设置source_id
		revisionEntity.SourceID = &sourceEntity.ID
	} else {
		// DOWNLOAD 和 SAVE_AS 方式：source 会在 worker 中创建，此时 source_id 为 nil
		// SHARE 方式：使用源版本的 source (通过 extra_info 引用)，source_id 为 nil
		revisionEntity.SourceID = nil
	}

	// 4. 创建模型版本
	logger.Debugf("Creating revision entity: revisionID=%s, sourceID=%v, state=%s",
		revisionEntity.ID.String(), revisionEntity.SourceID, revisionEntity.State)
	if createRevisionDBErr := tx.Create(revisionEntity).Error; createRevisionDBErr != nil {
		logger.Errorf("Failed to create revision entity: revisionID=%s, error=%v",
			revisionEntity.ID.String(), createRevisionDBErr)
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to create model revision: %v",
			createRevisionDBErr,
		)
	}
	logger.Infof("Revision entity created successfully: revisionID=%s", revisionEntity.ID.String())

	// 5. 更新模型状态（基于版本状态）
	// 新创建的 revision 状态为 CREATED，模型状态也会相应更新
	if updateModelStateErr := b.UpdateModelStateBasedOnRevisions(ctx, tx, modelUUID); updateModelStateErr != nil {
		logger.Errorf("Failed to update model state after revision creation: modelID=%s, revisionID=%s, error=%v",
			modelUUID.String(), revisionEntity.ID.String(), updateModelStateErr)
		return errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to update model state after revision creation: %v",
			updateModelStateErr,
		)
	}

	return nil
}

// CreateModelRevision 创建模型版本
// 对外接口，包含所有步骤（包括模型存在性验证等）
//
// 业务流程 (新设计 - network calls outside tx):
// 1. 验证请求和权限
// 2. 准备数据（包括网络请求获取大小）
// 3. Tx 1: 创建 Revision (CREATED) & Source (if manual), 更新 Model 状态
// 4. Tx 2: 更新 Revision 状态为 ALLOCATING
// 5. Action: 扣除配额 (Network)
// 6. Tx 3: 更新 Revision 状态为 ALLOCATED
// 7. Tx 4: 更新 Revision 状态为 IMPORTING
// 8. Action: 调用 Worker/Ticket (Network)
//
//nolint:gocyclo,nestif,funlen // 函数包含完整的创建流程，需要处理多种导入方式和错误场景，复杂度较高但逻辑清晰
func (b *modelRevisionBusiness) CreateModelRevision(
	ctx context.Context,
	req *api.CreateModelRevisionRequest,
) (*api.CreateModelRevisionResponse, error) {
	// 获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	// 解析模型UUID
	modelUUID, parseUUIDErr := types.ParseUUID(req.ModelID)
	if parseUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseUUIDErr)
	}

	// 1. 验证请求参数
	if err := b.validateCreateRevisionRequest(ctx, req, modelUUID); err != nil {
		return nil, err
	}

	// 2. 获取模型信息
	modelEntity, err := b.modelRepo.GetModelByID(ctx, b.db, &modelUUID)
	if err != nil {
		if stderrors.Is(err, domain.ErrEntityNotFound) {
			return nil, errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model information: %v",
			err,
		)
	}

	// 2.1. 验证模型源信息（如果是 DOWNLOAD 方式）
	if req.Revision != nil && req.Revision.ImportMethod == types.ImportMethodDownload {
		if modelEntity.SourceWebsite == nil || *modelEntity.SourceWebsite == "" ||
			modelEntity.SourceModelID == nil || *modelEntity.SourceModelID == "" {
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"source_website and source_model_id are required for download import method",
			)
		}
	}

	// 3. 验证模型权限和类型（确保用户可以创建版本）
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	isShareMethod := req.Revision != nil && req.Revision.ImportMethod == types.ImportMethodShare
	if !isShareMethod {
		if validationErr := b.validateModelForRevisionCreation(
			modelEntity,
			userID,
			currentOrgUUID,
			currentProjectUUID,
			inManagementMode,
		); validationErr != nil {
			return nil, validationErr
		}
	}

	// 4. 准备数据：获取大小，处理 SHARE 的 ExtraInfo
	// 如果是 SHARE 方式，需要确保 ExtraInfo 中有 source_id
	//nolint:nestif // SHARE 方式需要多层嵌套验证 source_id，逻辑清晰
	if isShareMethod {
		if req.Revision.ExtraInfo == nil {
			req.Revision.ExtraInfo = make(map[string]interface{})
		}
		// 如果 source_id 缺失，需要从 source revision 获取
		if _, exists := req.Revision.ExtraInfo["source_id"]; !exists {
			sourceRevisionIDStr, ok := req.Revision.ExtraInfo["source_revision_id"].(string)
			if !ok || sourceRevisionIDStr == "" {
				return nil, errors.NewRPCErrorf(
					codes.InvalidArguments,
					"source_revision_id is required in extra_info for share method",
				)
			}
			sourceRevisionID, err := types.ParseUUID(sourceRevisionIDStr)
			if err != nil {
				return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid source revision id: %v", err)
			}
			sourceRevision, err := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &sourceRevisionID)
			if err != nil {
				if stderrors.Is(err, domain.ErrEntityNotFound) {
					return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "source revision not found")
				}
				return nil, errors.NewRPCErrorf(
					codes.ModelRepoFailOnDBOperations,
					"failed to get source revision: %v",
					err,
				)
			}
			if sourceRevision.SourceID != nil {
				req.Revision.ExtraInfo["source_id"] = sourceRevision.SourceID.String()
			} else {
				return nil, errors.NewRPCErrorf(codes.InvalidArguments, "source revision has no source_id")
			}
		}
	}

	// 获取模型大小 (Network Call for Download/SaveAs)
	totalSize, err := b.fetchModelSize(ctx, req, modelEntity, header)
	if err != nil {
		return nil, err
	}

	// 转换请求为实体
	revisionEntity, err := b.buildRevisionEntityFromRequest(req, modelUUID)
	if err != nil {
		return nil, err
	}

	logger := trace.GetLogger(ctx)

	// ========================================================================
	// Tx 1: 创建 Revision (CREATED) & Source (if manual), 更新 Model 状态
	// ========================================================================
	err = b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return b.createRevisionRecordTx(ctx, tx, req, modelUUID, modelEntity, revisionEntity, totalSize)
	})
	if err != nil {
		logger.Errorf("Tx 1 failed (create revision): %v", err)
		return nil, err
	}

	// 定义清理函数 (用于后续步骤失败时回滚)
	//nolint:gocritic // 这是说明性注释，不是被注释掉的代码
	cleanupRevision := func() {
		logger.Warnf("Cleaning up revision after failure: revisionID=%s", revisionEntity.ID.String())
		// 使用事务删除 revision
		if err := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			return b.deleteRevisionInTransaction(ctx, tx, revisionEntity.ID, modelUUID)
		}); err != nil {
			logger.Errorf("Failed to cleanup revision: %v", err)
			// 如果清理失败，Failover Daemon 会处理 (CREATED/ALLOCATING/Allocated but failed)
		}
	}

	// ========================================================================
	// Tx 2: 更新 Revision 状态为 ALLOCATING
	// ========================================================================
	// 这一步明确标记我们即将开始配额分配
	err = b.UpdateRevisionStateInTx(ctx, b.db, revisionEntity.ID, types.RevisionStateAllocating, modelUUID, false)
	if err != nil {
		logger.Errorf("Tx 2 failed (update to ALLOCATING): %v", err)
		cleanupRevision()
		return nil, err
	}

	// ========================================================================
	// Action: 扣除配额 (Network Call)
	// ========================================================================
	// 使用默认值 force=false，如果配额不足则拒绝创建（此时文件还未上传）
	// 不传 force 参数，使用默认值 false（向后兼容）
	err = b.DeductQuotaForRevision(ctx, revisionEntity.ID, totalSize, modelEntity)
	if err != nil {
		logger.Errorf("Quota deduction failed: %v", err)
		// 配额扣除失败，清理 revision
		// 不需要释放配额，因为扣除失败了
		cleanupRevision()

		// 如果是配额不足，直接返回 QuotaNotEnough，不根据 ImportMethod 转换
		// 这样调用方可以正确识别配额不足错误，避免不必要的重试
		if errors.IsRPCError(err) && errors.IsError(err, codes.QuotaNotEnough) {
			return nil, err // 保持原始错误码
		}

		// 其他错误根据具体导入方式返回相应错误码
		switch req.Revision.ImportMethod {
		case types.ImportMethodDownload:
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionDownloadFailed, "failed to deduct quota: %v", err)
		case types.ImportMethodManualUpload:
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionManualUploadFailed,
				"failed to deduct quota: %v",
				err,
			)
		case types.ImportMethodSaveAs:
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionSaveAsFailed, "failed to deduct quota: %v", err)
		default:
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionCreateFailed, "failed to deduct quota: %v", err)
		}
	}

	// 定义释放配额函数
	releaseQuota := func() {
		logger.Warnf("Releasing quota after failure: revisionID=%s", revisionEntity.ID.String())
		if err := b.ReleaseQuotaForRevision(ctx, revisionEntity.ID, modelEntity); err != nil {
			logger.Errorf("Failed to release quota: %v", err)
			// 如果释放失败，Failover Daemon 会处理 (ALLOCATED 状态配额泄露)
		}
	}

	// ========================================================================
	// Tx 3: 更新 Revision 状态为 ALLOCATED
	// ========================================================================
	err = b.UpdateRevisionStateInTx(ctx, b.db, revisionEntity.ID, types.RevisionStateAllocated, modelUUID, false)
	if err != nil {
		logger.Errorf("Tx 3 failed (update to ALLOCATED): %v", err)
		releaseQuota()
		cleanupRevision()
		return nil, err
	}

	// ========================================================================
	// Tx 4: 更新 Revision 状态为 IMPORTING (准备调用 Worker)
	// ========================================================================
	// 先将状态置为 IMPORTING，然后再调用 Worker。这样如果 Worker 调用挂起或 crash，
	// Failover Daemon 看到 IMPORTING 状态可以去检查/恢复。
	// 如果 Worker 调用直接失败，我们回滚。
	err = b.UpdateRevisionStateInTx(ctx, b.db, revisionEntity.ID, types.RevisionStateImporting, modelUUID, false)
	if err != nil {
		logger.Errorf("Tx 4 failed (update to IMPORTING): %v", err)
		releaseQuota()
		cleanupRevision()
		return nil, err
	}

	// ========================================================================
	// Action: 调用 Worker / Ticket (Network Call)
	// ========================================================================

	// 准备 sourceFileStoragePath (对于 MANUAL_UPLOAD)
	var sourceFileStoragePath string
	if req.Revision.ImportMethod == types.ImportMethodManualUpload && revisionEntity.SourceID != nil {
		var getPathErr error
		sourceFileStoragePath, getPathErr = b.revisionRepo.GetSourceFileStoragePath(ctx, b.db, *revisionEntity.SourceID)
		if getPathErr != nil {
			logger.Warnf("Failed to get source storage path: %v", getPathErr)
			// 继续尝试，可能不需要路径?
			// callWorkerOrTicketSystem 使用它来创建工单
		}
	}

	// 调用 Worker (启动导入任务)
	// 注意：如果是 MANUAL_UPLOAD，这里会先调用 Worker 创建目录 (b.workerClient.ManualUploadModel)
	// 这是一个小的逻辑变化：之前是在 Tx 3 内部调用。现在我们将其移到这里。
	// 但是 ManualUploadModel 是纯 worker 调用，应该 safe outside Tx.
	// 唯一问题是：original logic did `if req...ManualUpload... call ManualUploadModel... then call callWorkerOrTicketSystem`.
	// I need to replicate that. `callWorkerOrTicketSystem` does NOT call `ManualUploadModel`.

	// Start Import Action
	var importResult *ImportMethodResult

	// 1. Manual Upload Pre-step: Create Directories
	var workerDirCreated bool
	if req.Revision.ImportMethod == types.ImportMethodManualUpload && revisionEntity.SourceID != nil {
		logger.Infof("Calling worker to create manual upload directories")
		serviceHeader := createServiceHeaderForWorker(header)
		err = b.workerClient.ManualUploadModel(
			ctx,
			serviceHeader,
			&modelUUID,
			&revisionEntity.ID,
			revisionEntity.SourceID,
		)
		if err != nil {
			logger.Errorf("Failed to create manual upload directories: %v", err)
			releaseQuota()
			cleanupRevision()
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionManualUploadFailed,
				"failed to create directories: %v",
				err,
			)
		}
		workerDirCreated = true
	}

	// 2. Call Worker / Ticket
	importResult, err = b.callWorkerOrTicketSystem(
		ctx,
		header,
		req,
		modelUUID,
		revisionEntity.ID,
		totalSize,
		modelEntity,
		sourceFileStoragePath,
	)
	if err != nil {
		logger.Errorf("Failed to start import task: %v", err)

		// Cleanup Worker Dirs if needed
		if workerDirCreated {
			logger.Infof("Cleaning up worker directories")
			serviceHeader := createServiceHeaderForWorker(header)
			_ = b.workerClient.DeleteRevision(ctx, serviceHeader, &modelUUID, &revisionEntity.ID)
		}

		releaseQuota()
		cleanupRevision()

		// Map errors
		switch req.Revision.ImportMethod {
		case types.ImportMethodDownload:
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionDownloadFailed, "failed to start import: %v", err)
		case types.ImportMethodManualUpload:
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionManualUploadFailed,
				"failed to start import: %v",
				err,
			)
		case types.ImportMethodSaveAs:
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionSaveAsFailed, "failed to start import: %v", err)
		default:
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionCreateFailed, "failed to start import: %v", err)
		}
	}

	// 构造响应
	response := &api.CreateModelRevisionResponse{
		RevisionID: revisionEntity.ID.String(),
	}
	if importResult != nil && importResult.TicketID != "" {
		ticketIDCopy := importResult.TicketID
		response.TicketID = &ticketIDCopy
	}

	return response, nil
}

// buildMountPathByEntity 根据实体信息构建挂载路径
func (b *modelRevisionBusiness) buildMountPathByEntity(
	orgID, projectID *types.UUID,
	ownerID *int64,
	modelUUID, revisionID types.UUID,
) (string, error) {
	if orgID == nil && projectID == nil {
		// 平台级共享模型
		return BuildPlatformModelMountPath(modelUUID, revisionID)
	}
	if orgID != nil && projectID == nil {
		// 组织级共享模型
		return BuildOrganizationModelMountPath(*orgID, modelUUID, revisionID)
	}
	if orgID != nil && ownerID == nil { // projectID always not nil
		// 项目级共享模型
		return BuildProjectModelMountPath(*orgID, *projectID, modelUUID, revisionID)
	}
	if orgID != nil { // && projectID and ownerID always not nil
		// 私人模型
		if *ownerID > 0 {
			return BuildPrivateModelMountPath(*orgID, *projectID, modelUUID, revisionID, *ownerID)
		}
		return "", fmt.Errorf("invalid entity: ownerID must be non-zero when projectID is set")
	}
	// orgID == nil && projectID != nil， 参数组合无效，报错
	return "", fmt.Errorf("invalid entity: orgID must be non-nil when projectID is set")
}

// generateMountPathFromModel 根据模型实体生成挂载路径（相对路径）
// 返回相对路径，例如 "models/cluster_id/org_id/proj_id/user_id/model_id/revision_id"
func (b *modelRevisionBusiness) generateMountPathFromModel(
	modelEntity *domain.ModelEntity,
	modelUUID, revisionID types.UUID,
) (string, error) {
	orgID := modelEntity.OrganizationID
	projectID := modelEntity.ProjectID

	// 验证参数组合
	if orgID == nil && projectID != nil {
		// orgID == nil && projectID != nil, 报错
		return "", errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"invalid organization and project information for mount path generation",
		)
	}

	// 构建绝对路径
	entityPath, err := b.buildMountPathByEntity(orgID, projectID, modelEntity.OwnerID, modelUUID, revisionID)
	if err != nil {
		return "", err
	}

	// 从绝对路径中提取相对路径
	// entityPath 格式: /public/platform-assets/models/1/...
	// 需要去掉 GetAssetsMountPoint() 前缀，得到 models/1/...
	assetsMountPoint := types.GetAssetsMountPoint()
	if assetsMountPoint != "" && strings.HasPrefix(entityPath, assetsMountPoint) {
		// 去掉 mountPoint 前缀，得到 models/1/...
		relativePath := strings.TrimPrefix(entityPath, assetsMountPoint)
		// 去掉开头的斜杠
		relativePath = strings.TrimPrefix(relativePath, "/")
		return relativePath, nil
	}

	// 如果路径格式不符合预期，返回错误
	return "", errors.NewRPCErrorf(
		codes.ModelRepoFailOnDBOperations,
		"failed to extract relative path from absolute path: %s (mountPoint: %s)",
		entityPath,
		assetsMountPoint,
	)
}

// GetModelRevision 根据ID获取模型版本
func (b *modelRevisionBusiness) GetModelRevision(
	ctx context.Context,
	req *api.GetModelRevisionRequest,
) (*api.GetModelRevisionResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "get model revision request is nil")
	}
	if req.RevisionID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}
	if req.ModelID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil { // TODO: 这里需要修改为从header中获取inManagementMode
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 解析UUID
	revisionUUID, parseRevisionUUIDErr := types.ParseUUID(req.RevisionID)
	if parseRevisionUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseRevisionUUIDErr)
	}

	modelUUID, parseModelUUIDErr := types.ParseUUID(req.ModelID)
	if parseModelUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseModelUUIDErr)
	}

	// 调用Repository层获取模型版本
	entity, getRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &revisionUUID)
	if getRevisionErr != nil {
		if stderrors.Is(getRevisionErr, domain.ErrEntityNotFound) {
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "model revision not found")
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionGetFailed,
			"failed to get model revision: %v",
			getRevisionErr,
		)
	}

	// 验证revision是否属于指定的model
	if entity.ModelID != modelUUID {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionNotFound,
			"revision %s does not belong to model %s",
			req.RevisionID,
			req.ModelID,
		)
	}

	modelEntity, err := b.modelRepo.GetModelByID(ctx, nil, &modelUUID)
	if err != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model information: %v",
			err,
		)
	}

	// 检查模型是否属于当前组织或项目
	// CreateModelRevision failOnNonActive 设置为 true
	if err := CheckModelBelongsTo(
		modelEntity,
		userID,
		currentOrgUUID,
		currentProjectUUID,
		inManagementMode,
		b.externalClient,
		true,
	); err != nil {
		// 保留原始错误消息，因为不同的错误原因有不同的消息：
		// - "model does not belong to you" (个人模型，用户不是所有者)
		// - "model does not belong to your project" (项目不匹配)
		// - "model does not belong to your organization" (组织不匹配)
		return nil, err
	}

	// 检查权限
	if err := checkModelAccessPermission(
		ctx,
		modelEntity,
		userID,
		currentOrgUUID,
		currentProjectUUID,
		inManagementMode,
		b.externalClient,
	); err != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "model does not have permission to access")
	}

	// 将Domain实体转换为API响应
	apiRevision, mapperErr := b.revisionMapper.ToAPI(ctx, entity)
	if mapperErr != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoMapperToAPIFailed,
			"failed to convert entity to api: %v",
			mapperErr,
		)
	}

	return &api.GetModelRevisionResponse{
		Revision: apiRevision,
	}, nil
}

// ListModelRevisions 列出模型版本
func (b *modelRevisionBusiness) ListModelRevisions(
	ctx context.Context,
	req *api.ListModelRevisionsRequest,
) (*api.ListModelRevisionsResponse, error) {
	if req == nil {
		req = &api.ListModelRevisionsRequest{}
	}

	// 解析模型ID
	modelUUID, parseErr := types.ParseUUID(req.ModelID)
	if parseErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseErr)
	}

	// 获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 转换分页参数
	paging := b.revisionMapper.ToDomainPagingRequest(req.Paging)

	// 调用Repository层列出模型版本
	entities, listRevisionsErr := b.revisionRepo.ListModelRevisions(ctx, b.db, &modelUUID, paging)
	if listRevisionsErr != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionListFailed,
			"failed to list model revisions: %v",
			listRevisionsErr,
		)
	}

	modelEntity, err := b.modelRepo.GetModelByID(ctx, nil, &modelUUID)
	if err != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model information: %v",
			err,
		)
	}

	// 检查模型是否属于当前组织或项目
	// CreateModelRevision failOnNonActive 设置为 true
	if err := CheckModelBelongsTo(modelEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.externalClient, true); err != nil {
		// 保留原始错误消息，因为不同的错误原因有不同的消息：
		// - "model does not belong to you" (个人模型，用户不是所有者)
		// - "model does not belong to your project" (项目不匹配)
		// - "model does not belong to your organization" (组织不匹配)
		return nil, err
	}

	// 检查权限
	if err := checkModelAccessPermission(ctx, modelEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.externalClient); err != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "model does not have permission to access")
	}

	// 将Domain实体列表转换为API响应
	apiRevisions, mapperErr := b.revisionMapper.ToAPIList(ctx, entities)
	if mapperErr != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoMapperToAPIFailed,
			"failed to convert entities to api: %v",
			mapperErr,
		)
	}

	// 构建分页信息
	var pagingInfo *common.PagingInfo
	if req.Paging != nil {
		pagingInfo = &common.PagingInfo{
			Page:     req.Paging.Page,
			PageSize: req.Paging.PageSize,
		}
	}

	return &api.ListModelRevisionsResponse{
		Paging:    pagingInfo,
		Revisions: apiRevisions,
	}, nil
}

// DeleteModelRevision 删除模型版本 - 实现三段式设计（两个数据库事务 + 一个外部服务调用）
// 根据 revision 状态执行不同的清理逻辑：
// - CREATED: 仅删除记录，无配额释放
// - ALLOCATED: 释放配额 + 删除记录
// - IMPORTING/AVAILABLE/UNAVAILABLE: 调用 worker DeleteRevision（停止作业+删除文件+清理source） + 释放配额 + 删除记录
//
// 设计要点：
// 1. 先标记 DELETING 状态（事务内），再调用 worker（事务外），防止并发问题
// 2. IMPORTING/AVAILABLE/UNAVAILABLE 统一调用 worker DeleteRevision 接口，该接口会：
//   - 如果有作业，停止作业
//   - 删除软链接
//   - 如果 source 唯一关联，删除 source 文件和 source 的 db 记录
//
// 3. 删除时不区分导入方式（MANUAL_UPLOAD/DOWNLOAD/SAVE_AS），worker 统一处理 source 清理
// 4. Worker DeleteRevision 必须是幂等操作：
//   - DELETING 状态无法区分文件是否已清理
//   - 如果第一次调用成功但后续步骤失败，错误处理机制会重试
//   - 重复调用必须返回成功，即使文件/revision 已经删除
//     5. Worker 调用失败时会中断流程，状态停留在 DELETING，配额未释放，数据库记录未删除
//     由错误处理机制后续清理（DELETING 状态，系统会认为配额未释放，统计时会被统计，所以不算泄露）
//
//nolint:gocyclo,funlen // 函数包含复杂的版本删除逻辑，包括权限检查和文件清理，复杂度较高但逻辑清晰
func (b *modelRevisionBusiness) DeleteModelRevision(ctx context.Context, id string, skipInUseCheck bool) error {
	if id == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}

	// 获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil { // TODO: 这里需要修改为从header中获取inManagementMode
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 解析UUID
	uuid, parseUUIDErr := types.ParseUUID(id)
	if parseUUIDErr != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseUUIDErr)
	}

	// 第一步：获取模型版本信息
	revision, getErr := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &uuid)
	if getErr != nil {
		if stderrors.Is(getErr, domain.ErrEntityNotFound) {
			return errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "model revision not found")
		}
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionGetFailed,
			"failed to get model revision: %v",
			getErr,
		)
	}

	// 第二步：获取模型信息
	model, getModelErr := b.modelRepo.GetModelByID(ctx, b.db, &revision.ModelID)
	if getModelErr != nil {
		if stderrors.Is(getModelErr, domain.ErrEntityNotFound) {
			return errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
		}
		return errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model: %v",
			getModelErr,
		)
	}

	// 第三步：验证权限
	// 验证模型属于当前组织或项目
	// DeleteModelRevision failOnNonActive 设置为 false
	if ownershipErr := CheckModelBelongsTo(model, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.externalClient, false); ownershipErr != nil {
		return ownershipErr
	}
	// 检查权限
	if err := checkModelDeletePermission(ctx, model, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.externalClient); err != nil {
		return errors.NewRPCErrorf(codes.PermissionDenied, "model does not have permission to delete")
	}

	logger := trace.GetLogger(ctx)

	// 检查版本是否正在被任务使用（如果 skipInUseCheck 为 false）
	if !skipInUseCheck {
		hasReference, err := b.jobClient.CheckRevisionInUse(ctx, header, revision.ModelID.String(), id)
		if err != nil {
			logger.Errorw("DeleteModelRevision: Failed to check revision in-use",
				"revision_id", id,
				"model_id", revision.ModelID.String(),
				"error", err)
			return errors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to check revision in-use: %v",
				err,
			)
		}
		if hasReference {
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionInUse,
				"revision is referenced by jobs and cannot be deleted",
			)
		}
	}

	// 保存原始状态，因为后续会修改状态
	originalState := types.RevisionState(revision.State)

	// 记录删除开始
	logger.Infow("DeleteModelRevision: Starting deletion",
		"revision_id", id,
		"revision_state", originalState,
		"import_method", revision.ImportMethod)

	// 第四步：根据状态执行三段式删除流程（两个数据库事务 + 一个外部服务调用）

	// ========== 事务1：标记 DELETING 状态并调用 Worker（IMPORTING/AVAILABLE/UNAVAILABLE 状态） ==========
	// 对于需要 worker 处理的状态，先标记 DELETING 状态（防止并发），再调用 worker DeleteRevision
	// Worker DeleteRevision 会统一处理：停止作业（如果有）+ 删除软链接 + 清理 source（如果唯一关联）
	needsWorkerCleanup := originalState == types.RevisionStateImporting ||
		originalState == types.RevisionStateAvailable ||
		originalState == types.RevisionStateUnavailable

	if needsWorkerCleanup {
		logger.Infow("DeleteModelRevision: Transaction 1 - Marking DELETING and calling worker",
			"revision_id", id,
			"revision_state", originalState)

		// 1.1: 先标记状态为 DELETING（事务内）
		// 先标记状态可以防止并发删除操作，确保状态一致性
		txErr1 := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if updateStateErr := b.revisionRepo.UpdateRevisionState(ctx, tx, uuid, types.RevisionStateDeleting); updateStateErr != nil {
				return errors.NewRPCErrorf(
					codes.ModelRepoRevisionDeleteFailed,
					"failed to update revision state to deleting: %v",
					updateStateErr,
				)
			}
			return b.UpdateModelStateBasedOnRevisions(ctx, tx, model.ID)
		})

		if txErr1 != nil {
			return txErr1
		}

		// 1.2: 调用 worker DeleteRevision 接口（事务外）
		// DeleteRevision 会统一处理：
		// - 如果有作业，停止作业
		// - 删除软链接
		// - 如果 source 唯一关联，删除 source 文件和 source 的 db 记录
		// 注意：
		// - Worker DeleteRevision 必须是幂等操作，因为 DELETING 状态无法区分文件是否已清理
		// - 如果第一次调用成功但后续步骤失败，错误处理机制会重试，需要确保重复调用不会失败
		// - 如果 Worker 调用失败，会中断流程，状态停留在 DELETING，由错误处理机制清理
		if deleteErr := b.DeleteRevisionWithRetry(ctx, &model.ID, &revision.ID); deleteErr != nil {
			logger.Errorw("DeleteModelRevision: Failed to delete revision via worker, aborting deletion",
				"revision_id", id,
				"model_id", model.ID.String(),
				"error", deleteErr)
			// Worker 调用失败，中断流程，状态停留在 DELETING
			// 配额未释放，数据库记录未删除，由错误处理机制后续清理
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionDeleteFailed,
				"failed to delete revision via worker after retries: %v",
				deleteErr,
			)
		}
		logger.Infow("DeleteModelRevision: Successfully deleted revision via worker",
			"revision_id", id,
			"model_id", model.ID.String())
	}

	// ========== 步骤2：释放配额（占用配额的状态） ==========
	// 注意：此步骤不涉及数据库事务，只是外部服务调用（quota manager）
	var shouldDeleteModel bool

	// 2.1: 释放配额（事务外，仅占用配额的状态）
	// 注意：释放配额是幂等操作，重复释放是安全的
	// 如果配额释放失败，会中断流程，状态停留在 DELETING，由错误处理机制后续清理
	if domain.IsQuotaOccupyingState(originalState) {
		logger.Infow("DeleteModelRevision: Step 2 - Releasing quota",
			"revision_id", id,
			"revision_state", originalState,
			"total_size", revision.TotalSize)
		if releaseErr := b.ReleaseQuotaForRevision(ctx, revision.ID, model); releaseErr != nil {
			logger.Errorw("DeleteModelRevision: Failed to release quota, aborting deletion",
				"revision_id", id,
				"model_id", model.ID.String(),
				"total_size", revision.TotalSize,
				"error", releaseErr)
			// 配额释放失败，中断流程，状态停留在 DELETING
			// Worker 资源已清理，但配额未释放，数据库记录未删除，由错误处理机制后续清理
			// DELETING 状态表示配额未释放，统计时会被统计，所以不算泄漏
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionDeleteFailed,
				"failed to release storage quota: %v",
				releaseErr,
			)
		}
		logger.Infow("DeleteModelRevision: Successfully released quota",
			"revision_id", id,
			"model_id", model.ID.String(),
			"total_size", revision.TotalSize)
	} else {
		logger.Debugw("DeleteModelRevision: Skipping quota release for non-quota-occupying state",
			"revision_id", id,
			"revision_state", originalState)
	}

	// ========== 事务3：删除记录（所有状态） ==========
	// 3.1: 删除记录（事务内）
	txErr3 := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 3.1.1: 检查是否为最后一个版本
		remainingRevisions, countErr := b.countRemainingRevisions(ctx, tx, &revision.ModelID, &uuid)
		if countErr != nil {
			return errors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to count remaining revisions: %v",
				countErr,
			)
		}

		shouldDeleteModel = remainingRevisions == 0

		// 3.1.2: 如果状态还不是 DELETING，更新为 DELETING（CREATED/ALLOCATED 状态的情况）
		// 注意：如果事务1已执行，状态已经是 DELETING
		if !needsWorkerCleanup {
			currentState, getStateErr := b.revisionRepo.GetModelRevisionByID(ctx, tx, &uuid)
			if getStateErr != nil {
				// 如果获取状态失败，记录错误但继续（可能是并发删除导致）
				logger.Warnw("DeleteModelRevision: Failed to get current revision state, assuming DELETING",
					"revision_id", id,
					"error", getStateErr)
			} else if currentState == nil || types.RevisionState(currentState.State) != types.RevisionStateDeleting {
				// 状态不是 DELETING，需要更新
				if updateStateErr := b.revisionRepo.UpdateRevisionState(ctx, tx, uuid, types.RevisionStateDeleting); updateStateErr != nil {
					return errors.NewRPCErrorf(
						codes.ModelRepoRevisionDeleteFailed,
						"failed to update revision state to deleting: %v",
						updateStateErr,
					)
				}
				logger.Debugw("DeleteModelRevision: Updated revision state to DELETING",
					"revision_id", id,
					"previous_state", currentState.State)
			}
		}

		// 3.1.3: 删除版本记录
		// 注意：
		// - 不再处理孤儿 source，worker 的 DeleteRevision 已经统一处理了 source 清理
		// - 真正的孤儿 source（本来就没有 revision 关联的）应该由后台任务处理
		// - 不再区分导入方式，worker 已经统一处理了 source 清理
		if deleteRevisionErr := b.revisionRepo.DeleteModelRevision(ctx, tx, &uuid); deleteRevisionErr != nil {
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionDeleteFailed,
				"failed to delete model revision from database: %v",
				deleteRevisionErr,
			)
		}

		// 3.1.4: 更新模型状态（基于剩余 revision）
		if updateModelStateErr := b.UpdateModelStateBasedOnRevisions(ctx, tx, model.ID); updateModelStateErr != nil {
			logger.Warnw("DeleteModelRevision: Failed to update model state after revision deletion",
				"revision_id", id,
				"model_id", model.ID.String(),
				"error", updateModelStateErr)
			// 不中断流程，模型状态更新失败不应该影响 revision 删除
		} else {
			logger.Debugw("DeleteModelRevision: Updated model state after revision deletion",
				"revision_id", id,
				"model_id", model.ID.String())
		}

		// 3.1.5: 如果是最后一个版本，删除模型
		// 注意：内置模型的最后一个版本删除时，不连带删除模型
		if shouldDeleteModel {
			// 检查是否是内置模型，内置模型不允许删除，跳过删除模型操作
			if model.Builtin {
				logger.Infow("DeleteModelRevision: Skipping model deletion for builtin model (last revision deleted)",
					"revision_id", id,
					"model_id", model.ID.String())
				// 内置模型的最后一个版本删除时，只删除版本，不删除模型
				return nil
			}

			logger.Infow("DeleteModelRevision: Deleting model (last revision)",
				"revision_id", id,
				"model_id", model.ID.String())
			if deleteModelErr := b.modelRepo.DeleteModel(ctx, tx, &revision.ModelID); deleteModelErr != nil {
				logger.Errorw("DeleteModelRevision: Failed to delete model",
					"revision_id", id,
					"model_id", model.ID.String(),
					"error", deleteModelErr)
				return errors.NewRPCErrorf(
					codes.ModelRepoModelDeleteFailed,
					"failed to delete model: %v",
					deleteModelErr,
				)
			}
			logger.Infow("DeleteModelRevision: Successfully deleted model",
				"revision_id", id,
				"model_id", model.ID.String())
		}

		return nil
	})

	if txErr3 != nil {
		return txErr3
	}

	logger.Infow("DeleteModelRevision: Model revision deleted successfully",
		"revision_id", id,
		"model_deleted", shouldDeleteModel)

	return nil
}

// countRemainingRevisions 统计剩余版本数量
// 排除当前要删除的版本，统计模型下还有多少个其他版本
func (b *modelRevisionBusiness) countRemainingRevisions(
	ctx context.Context,
	tx *gorm.DB,
	modelID, excludeRevisionID *types.UUID,
) (int, error) {
	// 构建查询条件：排除当前要删除的版本
	query := tx.WithContext(ctx).Where("model_id = ? AND id != ?", modelID, excludeRevisionID)

	var count int64
	if err := query.Model(&domain.ModelRevisionEntity{}).Count(&count).Error; err != nil {
		return 0, fmt.Errorf("failed to count remaining revisions: %w", err)
	}

	return int(count), nil
}

// deleteRevisionInTransaction 在事务内删除 revision（完整删除操作）
// 用于创建 revision 失败时的回滚操作
// 包括：
// 1. 删除关联的 source（如果存在，仅 MANUAL_UPLOAD 方式）
// 2. 删除 revision
// 3. 更新模型状态（基于剩余 revision）
//
// 注意：配额释放应该在事务外进行（因为 quota manager 是外部服务）
// 配额释放的补偿机制：
// - 在调用此函数之前，调用方应该先释放配额（如果 revision 已经分配了配额）
// - 如果配额释放失败，failover daemon 会通过 RecoverStuckAllocatedRevisions 清理配额
// - 如果删除失败，failover daemon 会通过 RecoverDeletingRevisions 清理
//
// 参数:
//   - ctx: 上下文
//   - tx: 数据库事务
//   - revisionID: 要删除的版本ID
//   - modelID: 模型ID
//
// 返回:
//   - error: 删除失败时的错误信息
func (b *modelRevisionBusiness) deleteRevisionInTransaction(
	ctx context.Context,
	tx *gorm.DB,
	revisionID, modelID types.UUID,
) error {
	logger := trace.GetLogger(ctx)

	// 1. 获取 revision 信息（用于检查是否有 source）
	revision, getErr := b.revisionRepo.GetModelRevisionByID(ctx, tx, &revisionID)
	if getErr != nil {
		if stderrors.Is(getErr, domain.ErrEntityNotFound) {
			// revision 不存在，可能已经被删除，记录日志但不报错
			logger.Warnf("Revision not found when trying to delete: revisionID=%s", revisionID.String())
			return nil
		}
		return fmt.Errorf("failed to get revision for deletion: %w", getErr)
	}

	// 2. 删除关联的 source（如果存在，仅 MANUAL_UPLOAD 方式）
	if revision.SourceID != nil {
		logger.Debugf("Deleting associated source: revisionID=%s, sourceID=%s",
			revisionID.String(), revision.SourceID.String())
		// 删除 source 记录
		if err := tx.WithContext(ctx).
			Where("id = ?", revision.SourceID).
			Delete(&domain.ModelRevisionSourceEntity{}).Error; err != nil {
			logger.Errorf("Failed to delete source: revisionID=%s, sourceID=%s, error=%v",
				revisionID.String(), revision.SourceID.String(), err)
			return fmt.Errorf("failed to delete source: %w", err)
		}
		logger.Debugf("Source deleted successfully: revisionID=%s, sourceID=%s",
			revisionID.String(), revision.SourceID.String())
	}

	// 3. 删除 revision
	logger.Debugf("Deleting revision: revisionID=%s", revisionID.String())
	if deleteErr := b.revisionRepo.DeleteModelRevision(ctx, tx, &revisionID); deleteErr != nil {
		logger.Errorf("Failed to delete revision: revisionID=%s, error=%v", revisionID.String(), deleteErr)
		return fmt.Errorf("failed to delete revision: %w", deleteErr)
	}
	logger.Infof("Revision deleted successfully: revisionID=%s", revisionID.String())

	// 4. 更新模型状态（基于剩余 revision）
	if updateModelStateErr := b.UpdateModelStateBasedOnRevisions(ctx, tx, modelID); updateModelStateErr != nil {
		logger.Warnf("Failed to update model state after revision deletion: modelID=%s, error=%v",
			modelID.String(), updateModelStateErr)
		// 不中断流程，模型状态更新失败不应该影响 revision 删除
	} else {
		logger.Infof("Updated model state after revision deletion: modelID=%s, revisionID=%s",
			modelID.String(), revisionID.String())
	}

	return nil
}

// GetFileStoragePathByModelAndRevision 根据模型ID和版本ID获取文件存储路径
func (b *modelRevisionBusiness) GetFileStoragePathByModelAndRevision(
	ctx context.Context,
	modelID, revisionID string,
) (string, error) {
	// 参数验证
	if modelID == "" {
		return "", errors.NewRPCErrorf(codes.InvalidArguments, "model ID is required")
	}
	if revisionID == "" {
		return "", errors.NewRPCErrorf(codes.InvalidArguments, "revision ID is required")
	}

	// 转换字符串ID为UUID
	modelUUID, parseModelUUIDErr := types.ParseUUID(modelID)
	if parseModelUUIDErr != nil {
		return "", errors.NewRPCErrorf(codes.InvalidArguments, "invalid model ID format: %v", parseModelUUIDErr)
	}

	revisionUUID, parseRevisionUUIDErr := types.ParseUUID(revisionID)
	if parseRevisionUUIDErr != nil {
		return "", errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision ID format: %v", parseRevisionUUIDErr)
	}

	// TODO: 验证模型属于当前组织或项目

	// 调用Repository层获取文件存储路径， TODO 先获取完整revision，判断模型是否属于当前组织或项目
	fileStoragePath, getStoragePathErr := b.revisionRepo.GetFileStoragePathByModelAndRevision(
		ctx,
		b.db,
		modelUUID,
		revisionUUID,
	)
	if getStoragePathErr != nil {
		return "", errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get file storage path: %v",
			getStoragePathErr,
		)
	}

	return fileStoragePath, nil
}

// BatchDeleteModelRevisions 批量删除模型版本
func (b *modelRevisionBusiness) BatchDeleteModelRevisions(
	ctx context.Context,
	req *api.BatchDeleteModelRevisionsRequest,
) (*api.BatchDeleteModelRevisionsResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "batch delete model revisions request is nil")
	}

	if len(req.RevisionIDs) == 0 {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision ids list is empty")
	}

	logger := trace.GetLogger(ctx)
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	// 如果 force 为 false，先检查所有版本是否 in-use
	// 如果有任何一个 in-use，返回失败和 in-use 列表，不删除任何内容
	if !req.Force {
		var inUseRevisions []string
		for _, revisionID := range req.RevisionIDs {
			hasReference, err := b.jobClient.CheckRevisionInUse(ctx, header, req.ModelID, revisionID)
			if err != nil {
				logger.Errorw("BatchDeleteModelRevisions: Failed to check revision in-use",
					"revision_id", revisionID,
					"model_id", req.ModelID,
					"error", err)
				return nil, errors.NewRPCErrorf(
					codes.ModelRepoFailOnDBOperations,
					"failed to check revision in-use for revision %s: %v",
					revisionID,
					err,
				)
			}
			if hasReference {
				inUseRevisions = append(inUseRevisions, revisionID)
			}
		}

		// 如果有任何一个版本 in-use，返回失败和 in-use 列表
		if len(inUseRevisions) > 0 {
			failures := make([]*api.DeleteFailureItem, len(inUseRevisions))
			for i, revisionID := range inUseRevisions {
				failures[i] = &api.DeleteFailureItem{
					ID:           revisionID,
					ErrorMessage: "revision is referenced by jobs and cannot be deleted",
					ErrorCode:    constants.ErrorCodeRevisionInUse,
				}
			}
			return &api.BatchDeleteModelRevisionsResponse{
				BatchOperationResponse: api.BatchOperationResponse{
					AllSuccess: false,
					Failures:   failures,
				},
			}, nil
		}
	}

	var failures []*api.DeleteFailureItem
	allSuccess := true

	for _, revisionID := range req.RevisionIDs { // TODO: 如果都是同一个模型的版本，权限检查只需要做一次
		// force=true 时跳过 in-use 检查
		if err := b.DeleteModelRevision(ctx, revisionID, req.Force); err != nil {
			allSuccess = false
			errorCode := extractErrorCode(err)
			failures = append(failures, &api.DeleteFailureItem{
				ID:           revisionID,
				ErrorMessage: err.Error(),
				ErrorCode:    errorCode,
			})
		}
	}

	return &api.BatchDeleteModelRevisionsResponse{
		BatchOperationResponse: api.BatchOperationResponse{
			AllSuccess: allSuccess,
			Failures:   failures,
		},
	}, nil
}

// ShareModelRevision 分享模型版本
//
//nolint:gocyclo,funlen // 函数包含复杂的分享逻辑，包括权限检查和项目设置，复杂度较高但逻辑清晰
func (b *modelRevisionBusiness) ShareModelRevision(
	ctx context.Context,
	req *api.ShareModelRevisionRequest,
) (*api.ShareModelRevisionResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "share model revision request is nil")
	}

	if req.ModelID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}
	if req.RevisionID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}
	// 获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil { // TODO: 这里需要修改为从header中获取inManagementMode
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 验证分享范围
	switch req.ShareScope {
	case "":
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "share scope is empty")
	case types.UserLevel:
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "user share scope is not allowed")
	case types.ProjectLevel, types.OrganizationLevel:
		if req.ScopeID == nil || *req.ScopeID == "" {
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"scope_id is required when share_scope is project or organization",
			)
		}
	case types.PlatformLevel:
		if req.ScopeID != nil && *req.ScopeID != "" {
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "scope_id is not allowed for public share")
		}
	}

	// 在开启事务之前，先获取源版本信息以检查配额
	// 这样可以避免在事务内调用外部服务，如果配额不足可以直接返回错误
	sourceModelID, parseModelUUIDErr := types.ParseUUID(req.ModelID)
	if parseModelUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseModelUUIDErr)
	}
	sourceRevisionID, parseRevisionUUIDErr := types.ParseUUID(req.RevisionID)
	if parseRevisionUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseRevisionUUIDErr)
	}

	// 获取源版本信息以获取大小（用于配额检查）
	sourceRevisionForQuota, getSourceRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &sourceRevisionID)
	if getSourceRevisionErr != nil {
		if stderrors.Is(getSourceRevisionErr, domain.ErrEntityNotFound) {
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "source revision not found")
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get source revision: %v",
			getSourceRevisionErr,
		)
	}

	// 检查目标区域的存储配额是否充足（在事务外进行，避免在事务内调用外部服务）
	if b.quotaClient != nil {
		// 根据分享范围获取配额拥有者信息
		ownerType, ownerID, projectID, quotaOwnerErr := getQuotaOwnerInfoFromShareScope(req.ShareScope, req.ScopeID)
		if quotaOwnerErr != nil {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionShareFailed,
				"failed to get quota owner info: %v",
				quotaOwnerErr,
			)
		}

		// 生成临时版本ID用于配额检查（实际创建时会生成新的ID）
		tempRevisionID, tempIDErr := types.NewRandomUUID()
		if tempIDErr != nil {
			return nil, errors.NewRPCErrorf(
				codes.UnknownInternalError,
				"failed to generate temporary revision id for quota check: %v",
				tempIDErr,
			)
		}

		// 检查目标区域的存储配额是否充足
		trace.GetLogger(ctx).
			Infof("Checking storage quota for share: ownerType=%v, ownerID=%s, projectID=%s, size=%d bytes (%.2f MB)",
				ownerType, ownerID, projectID, sourceRevisionForQuota.TotalSize, float64(sourceRevisionForQuota.TotalSize)/(1024*1024))

		quotaSufficient, quotaCheckErr := b.quotaClient.CheckStorageQuota(
			ctx,
			ownerType,
			ownerID,
			projectID,
			"model",
			tempRevisionID,
			sourceRevisionForQuota.TotalSize,
		)
		if quotaCheckErr != nil {
			// 配额检查失败应该直接返回错误，不跳过
			// 配额检查是资源管理的关键环节，如果无法验证配额，操作应该失败
			// 这符合 Fail-Fast 原则，避免在配额服务不可用时继续执行可能导致资源泄漏的操作
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionShareFailed,
				"failed to check storage quota: %v",
				quotaCheckErr,
			)
		}
		if !quotaSufficient {
			trace.GetLogger(ctx).
				Warnf("Insufficient storage quota for share: ownerType=%v, ownerID=%s, projectID=%s, required=%d bytes (%.2f MB), sourceRevisionID=%s",
					ownerType, ownerID, projectID, sourceRevisionForQuota.TotalSize, float64(sourceRevisionForQuota.TotalSize)/(1024*1024), sourceRevisionID.String())
			return nil, errors.NewRPCErrorf(
				codes.QuotaNotEnough,
				"insufficient storage quota in target region for sharing model, required: %d bytes (%.2f MB)",
				sourceRevisionForQuota.TotalSize,
				float64(sourceRevisionForQuota.TotalSize)/(1024*1024),
			)
		}

		trace.GetLogger(ctx).
			Infof("Storage quota check passed for share: ownerType=%v, ownerID=%s, size=%d bytes",
				ownerType, ownerID, sourceRevisionForQuota.TotalSize)
	}

	// 开启事务
	tx := b.db.Begin()
	if tx.Error != nil {
		return nil, errors.NewRPCErrorf(codes.UnknownInternalError, "failed to begin transaction: %v", tx.Error)
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	// 1. 获取源模型和版本信息（在事务内再次获取，确保数据一致性）
	// 注意：sourceModelID 和 sourceRevisionID 已在事务外解析，这里直接使用

	// 获取源模型信息
	sourceModel, getSourceModelErr := b.modelRepo.GetModelByID(ctx, tx, &sourceModelID)
	if getSourceModelErr != nil {
		tx.Rollback()
		if stderrors.Is(getSourceModelErr, domain.ErrEntityNotFound) {
			return nil, errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "source model not found")
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get source model: %v",
			getSourceModelErr,
		)
	}

	// 获取源版本信息（在事务内再次获取，确保数据一致性）
	sourceRevision, getSourceRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, tx, &sourceRevisionID)
	if getSourceRevisionErr != nil {
		tx.Rollback()
		if stderrors.Is(getSourceRevisionErr, domain.ErrEntityNotFound) {
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "source revision not found")
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get source revision: %v",
			getSourceRevisionErr,
		)
	}

	// 验证模型版本权限属于当前组织或项目
	// CopyModelRevision failOnNonActive 设置为 true
	if err := CheckModelBelongsTo(sourceModel, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.externalClient, true); err != nil {
		// 保留原始错误消息，因为不同的错误原因有不同的消息：
		// - "model does not belong to you" (个人模型，用户不是所有者)
		// - "model does not belong to your project" (项目不匹配)
		// - "model does not belong to your organization" (组织不匹配)
		return nil, err
	}
	// 检查源区域模型权限
	if err := checkModelAccessPermission(ctx, sourceModel, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.externalClient); err != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "model does not have permission to access")
	}
	// 检查用户是否是模型的所有者（只有所有者才能分享模型）
	authClient := b.externalClient
	if err := checkModelOwnership(ctx, sourceModel, userID, authClient); err != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "only model owner can share model: %v", err)
	}
	// 检查目标区域模型权限
	if err := checkModelShareToRegionPermission(ctx, req.ShareScope, req.ScopeID, userID, b.externalClient); err != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "model does not have permission to share to region")
	}

	// 验证版本状态 - 只有available状态的版本才能分享
	// 注意：在事务内再次验证，确保源版本状态在配额检查后没有改变
	if sourceRevision.State != string(types.RevisionStateAvailable) {
		tx.Rollback()
		trace.GetLogger(ctx).
			Warnf("Source revision state changed after quota check: revisionID=%s, expectedState=AVAILABLE, actualState=%s",
				sourceRevisionID.String(), sourceRevision.State)
		return nil, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"only available revisions can be shared, current revision state is %s",
			sourceRevision.State,
		)
	}

	// 验证源版本必须有 SourceID（用于创建软链接）
	if sourceRevision.SourceID == nil {
		tx.Rollback()
		trace.GetLogger(ctx).Errorf("Source revision missing source_id: revisionID=%s", sourceRevisionID.String())
		return nil, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"source revision must have source_id for share method, revisionID=%s",
			sourceRevisionID.String(),
		)
	}

	// 验证分享范围规则
	if err := b.validateShareScopeRules(sourceModel, req.ShareScope, req.ScopeID); err != nil {
		tx.Rollback()
		return nil, err
	}

	// 2. 创建新模型
	// 首先从源模型复制所有信息作为基础
	sourceModelAPI, convertSourceModelErr := b.modelMapper.ToAPI(ctx, sourceModel)
	if convertSourceModelErr != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionShareFailed,
			"failed to convert source model to API: %v",
			convertSourceModelErr,
		)
	}

	// 创建新模型信息，默认从源模型复制所有字段
	newModelInfo := &api.ModelInfo{
		Name:          sourceModelAPI.Name,
		Type:          sourceModelAPI.Type,
		Usage:         sourceModelAPI.Usage,
		Language:      sourceModelAPI.Language,
		Frameworks:    sourceModelAPI.Frameworks,
		Readme:        &sourceModelAPI.Readme,
		SourceWebsite: sourceModelAPI.SourceWebsite, // 保留原始来源网站
		SourceModelID: sourceModelAPI.SourceModelID, // 继承原模型的SourceModelID
		Description:   sourceModelAPI.Description,
		Specs:         sourceModelAPI.Specs,
		ExtraInfo:     sourceModelAPI.ExtraInfo,
	}

	// Debug: 记录从源模型复制的Specs信息
	trace.GetLogger(ctx).Debugw("Copied specs from source model",
		"SourceModelAPI.Specs", sourceModelAPI.Specs,
		"NewModelInfo.Specs", newModelInfo.Specs)
	if sourceModelAPI.Specs != nil {
		trace.GetLogger(ctx).Debugw("Source model specs details",
			"MaxContextLength", sourceModelAPI.Specs.MaxContextLength,
			"ModelFamily", sourceModelAPI.Specs.ModelFamily,
			"SupportThinking", sourceModelAPI.Specs.SupportThinking,
			"EmbeddingDimensions", sourceModelAPI.Specs.EmbeddingDimensions,
			"EmbeddingTokens", sourceModelAPI.Specs.EmbeddingTokens)
	}

	// 如果请求中提供了模型信息，则覆盖相应字段
	if req.ModelInfo != nil {
		if req.ModelInfo.Name != "" {
			newModelInfo.Name = req.ModelInfo.Name
		}
		if req.ModelInfo.Description != "" {
			newModelInfo.Description = req.ModelInfo.Description
		}
		if req.ModelInfo.Readme != nil {
			newModelInfo.Readme = req.ModelInfo.Readme
		}
		// 其他字段保持从源模型复制的值
	}

	// 设置ClusterID - 分享模型需要设置集群ID
	platformEntityID, err := types.ParseUUID(types.PlatformEntityID)
	if err != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid platform entity ID format: %v", err)
	}
	platformEntityIDStr := platformEntityID.String()

	// 创建完整的Model对象用于转换
	// 安全处理Readme字段，避免空指针解引用
	var readme string
	if newModelInfo.Readme != nil {
		readme = *newModelInfo.Readme
	}

	newModel := &api.Model{
		Name:        newModelInfo.Name,
		Type:        newModelInfo.Type,
		Usage:       newModelInfo.Usage,
		Language:    newModelInfo.Language,
		Frameworks:  newModelInfo.Frameworks,
		Description: newModelInfo.Description,
		State:       types.ModelStateCreated, // 分享模型初始状态为CREATED，后续会根据版本状态更新
		Builtin:     false,
		Recommended: false,
		CreatorID:   sourceModelAPI.CreatorID, // 从源模型复制创建者ID
		ClusterID:   &platformEntityIDStr,     // ToEntity 会自动转换 ClusterID
		// 分享模型的OwnerID应该为空（共享模型没有个人拥有者）
		// OwnerID: nil, // 共享模型没有个人拥有者
		SourceWebsite: newModelInfo.SourceWebsite,
		SourceModelID: newModelInfo.SourceModelID,
		Specs:         newModelInfo.Specs,
		ExtraInfo:     newModelInfo.ExtraInfo,
		Readme:        readme, // 安全解引用*string为string
	}

	// 转换为Domain实体并创建新模型
	// 注意：ToEntity 不会转换 OwnerType 字段，需要在转换后单独设置
	newModelEntity, convertModelEntityErr := b.modelMapper.ToEntity(newModel)
	if convertModelEntityErr != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(
			codes.UnknownInternalError,
			"failed to convert model info to entity: %v",
			convertModelEntityErr,
		)
	}

	// 验证新模型的Specs - 确保分享后的模型规格信息有效
	trace.GetLogger(ctx).
		Infof("Validating model specs for shared model: Type=%s, Specs=%+v", newModelInfo.Type, newModelInfo.Specs)
	if newModelInfo.Specs != nil {
		trace.GetLogger(ctx).
			Infof("Model specs details: MaxContextLength=%d, ModelFamily=%s, SupportThinking=%t, EmbeddingDimensions=%d, EmbeddingTokens=%d",
				newModelInfo.Specs.MaxContextLength, newModelInfo.Specs.ModelFamily, newModelInfo.Specs.SupportThinking,
				newModelInfo.Specs.EmbeddingDimensions, newModelInfo.Specs.EmbeddingTokens)
	}
	if err := api.ValidateModelSpecs(newModelInfo.Specs, newModelInfo.Type); err != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(
			codes.InvalidParams,
			"invalid model specs for shared model: %v",
			err,
		)
	}

	// 根据分享范围设置 domain 实体的 OwnerType 和相关ID字段
	switch req.ShareScope {
	case types.OrganizationLevel:
		if req.ScopeID != nil {
			// 组织级别分享
			newModelEntity.OwnerType = int32(types.OwnerTypeOrganization)
			// 设置组织ID
			orgID, parseOrgIDErr := types.ParseUUID(*req.ScopeID)
			if parseOrgIDErr != nil {
				tx.Rollback()
				return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid organization id: %v", parseOrgIDErr)
			}
			newModelEntity.OrganizationID = &orgID
		} else {
			tx.Rollback()
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "scope_id is required for organization share")
		}
	case types.ProjectLevel:
		if err := b.setupProjectShare(ctx, tx, req, newModelEntity); err != nil {
			return nil, err
		}
	case types.PlatformLevel:
		// 公开分享，设置为平台级别
		newModelEntity.OwnerType = int32(types.OwnerTypePlatform)
		// 平台级别分享不需要设置OrganizationID和ProjectID
	default:
		// 不支持的分享范围，私人用户不可以作为分享目标
		tx.Rollback()
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "unsupported share scope: %s", req.ShareScope)
	}

	createdModel, createModelErr := b.modelRepo.CreateModel(ctx, tx, newModelEntity)
	if createModelErr != nil {
		tx.Rollback()
		// 检查是否是唯一约束冲突
		if uniquenessErr := HandleModelNameUniquenessError(createModelErr, newModelEntity.Name); uniquenessErr != nil {
			return nil, uniquenessErr
		}
		trace.GetLogger(ctx).Errorf("Failed to create model for share: modelName=%s, shareScope=%s, error=%v",
			newModelEntity.Name, req.ShareScope, createModelErr)
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoModelCreateFailed,
			"failed to create new model: %v",
			createModelErr,
		)
	}

	trace.GetLogger(ctx).
		Infof("Model created successfully for share: modelID=%s, modelName=%s, shareScope=%s, sourceModelID=%s, sourceRevisionID=%s",
			createdModel.ID.String(),
			createdModel.Name, req.ShareScope, sourceModelID.String(), sourceRevisionID.String())

	// 提交事务（模型创建完成）
	if commitTransactionErr := tx.Commit().Error; commitTransactionErr != nil {
		trace.GetLogger(ctx).Errorf("Failed to commit transaction after model creation: modelID=%s, error=%v",
			createdModel.ID.String(), commitTransactionErr)
		return nil, errors.NewRPCErrorf(
			codes.UnknownInternalError,
			"failed to commit transaction: %v",
			commitTransactionErr,
		)
	}

	// 3. 调用 CreateModelRevision 创建版本（复用创建版本的逻辑）
	// 构建 RevisionInfo，使用 SHARE import method，从源版本获取 total size
	revisionName := sourceRevision.Name
	if req.RevisionName != nil {
		revisionName = *req.RevisionName
	}
	revisionDescription := sourceRevision.Description
	if req.RevisionDescription != nil {
		revisionDescription = req.RevisionDescription
	}

	// 通过 ExtraInfo 传递源版本ID和SourceID，供 worker 使用
	extraInfo := make(map[string]interface{})
	if len(sourceRevision.ExtraInfo) > 0 {
		// 解析源版本的 ExtraInfo（JSON bytes）
		if err := json.Unmarshal(sourceRevision.ExtraInfo, &extraInfo); err != nil {
			trace.GetLogger(ctx).Warnf("Failed to unmarshal source revision ExtraInfo, using empty map: %v", err)
			extraInfo = make(map[string]interface{})
		}
	}
	// 添加源版本ID和SourceID到 ExtraInfo（避免在 createModelRevision 中再次查询源版本）
	extraInfo["source_revision_id"] = sourceRevisionID.String()
	if sourceRevision.SourceID != nil {
		extraInfo["source_id"] = sourceRevision.SourceID.String()
		trace.GetLogger(ctx).Infof("Added source_id to ExtraInfo for share: sourceRevisionID=%s, sourceID=%s",
			sourceRevisionID.String(), sourceRevision.SourceID.String())
	} else {
		// 这不应该发生，因为前面已经验证过
		trace.GetLogger(ctx).Errorf("Source revision SourceID is nil after validation: revisionID=%s",
			sourceRevisionID.String())
		return nil, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"source revision source_id is nil after validation, this should not happen",
		)
	}

	revisionInfo := &api.RevisionInfo{
		Name:         revisionName,
		Description:  revisionDescription,
		ImportMethod: types.ImportMethodShare, // 使用 SHARE import method
		Readme:       &sourceRevision.Readme,
		ExtraInfo:    extraInfo,
		// TotalSize 会在 CreateModelRevision 中从源版本获取（SHARE 模式特殊处理）
	}

	// 构建 CreateModelRevisionRequest
	createRevisionReq := &api.CreateModelRevisionRequest{
		ModelID:  createdModel.ID.String(),
		Revision: revisionInfo,
	}

	// 调用 CreateModelRevision 创建版本（会处理配额扣减和 worker 调用）
	// 注意：配额已在事务外检查过，这里会实际扣减配额
	// 对于 SHARE import method，CreateModelRevision 会跳过组织/项目归属检查
	// 因为新模型已经属于目标组织/项目，权限检查已在分享时完成
	trace.GetLogger(ctx).Infof("Creating revision for shared model: modelID=%s, sourceRevisionID=%s, sourceID=%s",
		createdModel.ID.String(), sourceRevisionID.String(), sourceRevision.SourceID.String())
	createRevisionResp, createRevisionErr := b.CreateModelRevision(ctx, createRevisionReq)
	if createRevisionErr != nil {
		// 版本创建失败，需要删除已创建的模型
		logger := trace.GetLogger(ctx)
		logger.Errorf(
			"Failed to create revision after model creation: modelID=%s, sourceRevisionID=%s, error=%v, deleting model",
			createdModel.ID.String(),
			sourceRevisionID.String(),
			createRevisionErr,
		)

		// 在事务中删除 model（不需要权限验证，因为这是内部清理操作）
		deleteErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if deleteModelErr := b.modelRepo.DeleteModel(ctx, tx, &createdModel.ID); deleteModelErr != nil {
				logger.Errorw("Failed to delete model after revision creation failure, model will be orphaned",
					"model_id", createdModel.ID.String(),
					"model_name", createdModel.Name,
					"share_scope", req.ShareScope,
					"error", deleteModelErr)
				// 注意：如果删除失败，failover daemon 会通过 RecoverModelsWithoutRevisions 清理孤立模型
				// 孤立模型不会占用配额（因为没有 revision），但会在数据库中留下记录
				return deleteModelErr
			}
			logger.Infof("Model deleted after revision creation failure: modelID=%s", createdModel.ID.String())
			return nil
		})
		if deleteErr != nil {
			logger.Errorw(
				"Failed to delete model in transaction after revision creation failure, model may be orphaned",
				"model_id",
				createdModel.ID.String(),
				"error",
				deleteErr,
			)
		}
		return nil, createRevisionErr
	}

	trace.GetLogger(ctx).
		Infof("Share model completed successfully: newModelID=%s, newRevisionID=%s, sourceModelID=%s, sourceRevisionID=%s",
			createdModel.ID.String(), createRevisionResp.RevisionID, sourceModelID.String(), sourceRevisionID.String())

	return &api.ShareModelRevisionResponse{
		NewModelID:    createdModel.ID.String(),
		NewRevisionID: createRevisionResp.RevisionID,
	}, nil
}

// GetModelRevisionDownloadProgress 获取模型版本下载进度
// 调用 worker 服务获取指定模型版本的下载进度
//

func (b *modelRevisionBusiness) GetModelRevisionDownloadProgress(
	ctx context.Context,
	req *api.GetModelRevisionDownloadProgressRequest,
) (*api.GetModelRevisionDownloadProgressResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "get download progress request is nil")
	}

	if req.ModelID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}
	if req.RevisionID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}

	// 解析UUID并验证格式
	revisionUUID, parseRevisionUUIDErr := types.ParseUUID(req.RevisionID)
	if parseRevisionUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseRevisionUUIDErr)
	}

	modelUUID, parseModelUUIDErr := types.ParseUUID(req.ModelID)
	if parseModelUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseModelUUIDErr)
	}

	// 检查模型版本是否存在
	entity, getRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &revisionUUID)
	if getRevisionErr != nil {
		if stderrors.Is(getRevisionErr, domain.ErrEntityNotFound) {
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "model revision not found")
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionGetFailed,
			"failed to get model revision: %v",
			getRevisionErr,
		)
	}

	// 验证revision是否属于指定的model
	if entity.ModelID != modelUUID {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionNotFound,
			"revision %s does not belong to model %s",
			req.RevisionID,
			req.ModelID,
		)
	}

	// 检查版本状态：只有 IMPORTING 状态的版本才能查询下载进度
	if entity.State != string(types.RevisionStateImporting) {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"revision is not in IMPORTING state. Current state: %s",
			entity.State,
		)
	}

	// 获取用户信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	// 调用 worker 服务获取下载进度
	serviceHeader := createServiceHeaderForWorker(header)
	progress, currentSize, totalSize, err := b.workerClient.GetDownloadProgress(
		ctx, serviceHeader, &modelUUID, &revisionUUID)
	if err != nil {
		logger := trace.GetLogger(ctx)
		logger.Errorf("Failed to get download progress from worker: revisionID=%s, error=%v",
			revisionUUID.String(), err)
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionDownloadProgressFailed,
			"failed to get download progress: %v",
			err,
		)
	}

	return &api.GetModelRevisionDownloadProgressResponse{
		Progress:    progress,
		CurrentSize: currentSize,
		TotalSize:   totalSize,
	}, nil
}

// RedownloadRevision 重新下载版本
//
//nolint:gocyclo,funlen // 函数包含复杂的版本重新下载逻辑，包括状态检查和下载处理，复杂度较高但逻辑清晰
func (b *modelRevisionBusiness) RedownloadRevision(ctx context.Context, req *api.RedownloadRevisionRequest) error {
	if req == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "redownload revision request is nil")
	}

	if req.ModelID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}
	if req.RevisionID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}

	// 解析UUID并验证格式
	revisionUUID, parseRevisionUUIDErr := types.ParseUUID(req.RevisionID)
	if parseRevisionUUIDErr != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseRevisionUUIDErr)
	}

	modelUUID, parseModelUUIDErr := types.ParseUUID(req.ModelID)
	if parseModelUUIDErr != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseModelUUIDErr)
	}

	// 检查模型版本是否存在
	entity, getRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &revisionUUID)
	if getRevisionErr != nil {
		if stderrors.Is(getRevisionErr, domain.ErrEntityNotFound) {
			return errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "model revision not found")
		}
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionGetFailed,
			"failed to get model revision: %v",
			getRevisionErr,
		)
	}

	// 验证revision是否属于指定的model
	if entity.ModelID != modelUUID {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionNotFound,
			"revision %s does not belong to model %s",
			req.RevisionID,
			req.ModelID,
		)
	}

	// 检查版本状态：不允许 AVAILABLE、IMPORTING 和 DELETING 状态
	// redownload 只允许从 UNAVAILABLE 状态重新下载
	if entity.State == string(types.RevisionStateAvailable) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"revision is already available, cannot redownload revision",
		)
	}
	if entity.State == string(types.RevisionStateImporting) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"revision is currently importing, cannot redownload revision",
		)
	}
	if entity.State == string(types.RevisionStateDeleting) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"revision is currently being deleted, cannot redownload revision",
		)
	}

	// 获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 获取模型信息以进行权限检查
	modelEntity, getModelErr := b.modelRepo.GetModelByID(ctx, b.db, &modelUUID)
	if getModelErr != nil {
		if stderrors.Is(getModelErr, domain.ErrEntityNotFound) {
			return errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
		}
		return errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model: %v", getModelErr)
	}

	// 检查模型版本更新权限
	if err := checkModelUpdatePermission(ctx, modelEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.externalClient); err != nil {
		return err
	}

	// 验证版本状态：只有失败的版本才能重新下载
	if entity.State != string(types.RevisionStateUnavailable) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"revision state must be UNAVAILABLE to redownload, current state: %s",
			entity.State,
		)
	}

	// 验证模型状态：模型不能是下载中或删除中
	if modelEntity.State == string(types.ModelStateImporting) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"model is currently importing, cannot redownload revision",
		)
	}
	if modelEntity.State == string(types.ModelStateDeleting) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"model is currently being deleted, cannot redownload revision",
		)
	}

	// 构造源信息（在事务外准备，避免在事务内进行复杂查询）
	// 验证模型源信息
	if modelEntity.SourceWebsite == nil || *modelEntity.SourceWebsite == "" ||
		modelEntity.SourceModelID == nil || *modelEntity.SourceModelID == "" {
		return errors.NewRPCErrorf(
			codes.InvalidArguments,
			"source_website and source_model_id are required for redownload",
		)
	}

	// 从关联的 Source 实体中获取 source_version
	// 如果版本有关联的 source，则从 source 中获取；否则传空值，让 worker 自动获取最新的 source version
	sourceVersion := b.getSourceVersionFromEntity(ctx, b.db, entity)
	// 如果没有找到 source_version，sourceVersion 为空字符串，worker 会自动获取最新的 source version

	sourceInfo := map[string]interface{}{
		"source_website":  *modelEntity.SourceWebsite,
		"source_model_id": *modelEntity.SourceModelID,
		"source_version":  sourceVersion,
	}

	// 在事务中执行重新下载操作
	// 与 CreateModelRevision 保持一致：先调用 worker，成功后再更新状态
	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 调用 worker，外部服务调用，不在事务内
		// 注意：虽然代码在事务内，但 worker 调用是外部服务，实际执行在事务外
		serviceHeader := createServiceHeaderForWorker(header)
		workerClientErr := b.workerClient.RedownloadModel(ctx, serviceHeader, &modelUUID, &revisionUUID, sourceInfo)
		if workerClientErr != nil {
			logger := trace.GetLogger(ctx)
			logger.Errorf("Failed to call worker for redownload: revisionID=%s, error=%v",
				revisionUUID.String(), workerClientErr)
			// Worker 调用失败，直接返回错误，不需要回滚状态（因为状态还没更新）
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionDownloadFailed,
				"failed to call worker client for redownload: %v",
				workerClientErr,
			)
		}

		// 2. Worker 调用成功后，更新 revision 状态为 IMPORTING（使用 updateRevisionStateInTx 以支持状态保护机制）
		// Redownload 场景：允许从 UNAVAILABLE 变为 IMPORTING，只排除 AVAILABLE 和 DELETING
		// 这样可以避免覆盖 worker 快速完成时设置的状态
		updateStateErr := b.UpdateRevisionStateInTx(
			ctx,
			tx,
			revisionUUID,
			types.RevisionStateImporting,
			modelUUID,
			true,
		)
		if updateStateErr != nil {
			logger := trace.GetLogger(ctx)
			logger.Errorf("Failed to update revision state to IMPORTING: revisionID=%s, error=%v",
				revisionUUID.String(), updateStateErr)
			// 状态更新失败，返回错误
			// 注意：由于 worker 已经启动，它会异步更新状态，所以这里只记录错误
			return errors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to update revision state to IMPORTING: %v",
				updateStateErr,
			)
		}

		// 注意：updateRevisionStateInTx 已经包含了模型状态更新逻辑，无需再次调用

		logger := trace.GetLogger(ctx)
		logger.Infof(
			"RedownloadRevision transaction completed: worker called and state updated to IMPORTING, revisionID=%s",
			revisionUUID.String(),
		)
		return nil
	})

	if txErr != nil {
		return txErr
	}

	trace.GetLogger(ctx).Infof("RedownloadRevision completed successfully: modelID=%s, revisionID=%s",
		req.ModelID, req.RevisionID)

	return nil
}

// RemanualUpload 重新手动上传
// 将 revision 的状态改为 IMPORTING，用于重新触发手动上传流程
// 与 RedownloadRevision 类似，但不调用 worker，而是调用 ticket manager 创建工单
// 允许从 UNAVAILABLE、ALLOCATED、IMPORTING 状态重新上传
//
//nolint:gocyclo,funlen // 函数包含复杂的重新手动上传逻辑，包括状态检查和工单创建，复杂度较高但逻辑清晰
func (b *modelRevisionBusiness) RemanualUpload(
	ctx context.Context,
	req *api.RemanualUploadRequest,
) (*api.RemanualUploadResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "remanual upload request is nil")
	}

	if req.ModelID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}
	if req.RevisionID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}

	// 解析UUID并验证格式
	revisionUUID, parseRevisionUUIDErr := types.ParseUUID(req.RevisionID)
	if parseRevisionUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseRevisionUUIDErr)
	}

	modelUUID, parseModelUUIDErr := types.ParseUUID(req.ModelID)
	if parseModelUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseModelUUIDErr)
	}

	// 检查模型版本是否存在
	entity, getRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &revisionUUID)
	if getRevisionErr != nil {
		if stderrors.Is(getRevisionErr, domain.ErrEntityNotFound) {
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "model revision not found")
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionGetFailed,
			"failed to get model revision: %v",
			getRevisionErr,
		)
	}

	// 验证revision是否属于指定的model
	if entity.ModelID != modelUUID {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionNotFound,
			"revision %s does not belong to model %s",
			req.RevisionID,
			req.ModelID,
		)
	}

	// 检查版本状态：不能是 AVAILABLE、DELETING
	// 允许 IMPORTING 状态，可以重新创建工单
	if entity.State == string(types.RevisionStateAvailable) {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"revision is already available, cannot re-upload",
		)
	}
	if entity.State == string(types.RevisionStateDeleting) {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"revision is currently being deleted, cannot re-upload",
		)
	}

	// 获取 header（用于创建工单）
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	// 获取模型信息以检查模型状态
	modelEntity, getModelErr := b.modelRepo.GetModelByID(ctx, b.db, &modelUUID)
	if getModelErr != nil {
		if stderrors.Is(getModelErr, domain.ErrEntityNotFound) {
			return nil, errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
		}
		return nil, errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model: %v", getModelErr)
	}

	// 验证模型状态：模型不能是删除中
	// 允许模型在 IMPORTING 状态时 re-manual-upload，因为版本状态更新逻辑已经处理了幂等性
	if modelEntity.State == string(types.ModelStateDeleting) {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"model is currently being deleted, cannot re-upload revision",
		)
	}

	logger := trace.GetLogger(ctx)
	logger.Infof("RemanualUpload: modelID=%s, revisionID=%s, currentState=%s",
		modelUUID.String(), revisionUUID.String(), entity.State)

	// 准备工单创建所需的信息
	// 获取 source 的 FileStoragePath（实际存储文件的路径）
	var sourceFileStoragePath string
	if entity.SourceID != nil && !entity.SourceID.IsEmpty() {
		// 通过 repo 层获取 source 的 FileStoragePath
		var getPathErr error
		sourceFileStoragePath, getPathErr = b.revisionRepo.GetSourceFileStoragePath(ctx, b.db, *entity.SourceID)
		if getPathErr != nil {
			logger.Warnf("Failed to get source FileStoragePath: revisionID=%s, sourceID=%s, error=%v",
				revisionUUID.String(), entity.SourceID.String(), getPathErr)
		} else {
			logger.Debugf("Retrieved source FileStoragePath: revisionID=%s, sourceID=%s, path=%s",
				revisionUUID.String(), entity.SourceID.String(), sourceFileStoragePath)
		}
	}

	// 构造文件路径：使用 source 的 FileStoragePath（相对路径），转换为协议路径
	// FileStoragePath 是实际存储文件的路径，必须存在，否则报错
	if sourceFileStoragePath == "" {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionSourceNotFound,
			"source FileStoragePath is required for re-manual upload, but not found: revisionID=%s, sourceID=%v",
			revisionUUID.String(),
			entity.SourceID,
		)
	}

	// 检查 FileStoragePath 是否是绝对路径，如果是则先解析为相对路径
	// BuildUploadModelStoragePath 现在返回相对路径，但为了兼容旧数据，仍需要处理绝对路径的情况
	relativePath := sourceFileStoragePath
	if strings.HasPrefix(sourceFileStoragePath, "/") ||
		strings.Contains(sourceFileStoragePath, types.GetAssetsMountPoint()) {
		parsedPath, parseErr := mapper.ParsePathFromAPI(sourceFileStoragePath, mapper.ModelPathTypeStorage)
		if parseErr == nil {
			relativePath = parsedPath
			logger.Debugf(
				"Parsed absolute path to relative path: absolutePath=%s, relativePath=%s",
				sourceFileStoragePath,
				relativePath,
			)
		} else {
			logger.Warnf(
				"Failed to parse FileStoragePath as absolute path, using as-is: path=%s, error=%v",
				sourceFileStoragePath,
				parseErr,
			)
		}
	}

	// 使用相对路径转换为协议路径（包含 hostpath 头）
	filePath := mapper.FormatProtocolPathForAPI(relativePath, mapper.ModelPathTypeStorage)
	logger.Debugf(
		"Using source FileStoragePath for ticket: originalPath=%s, relativePath=%s, protocolPath=%s",
		sourceFileStoragePath,
		relativePath,
		filePath,
	)

	// 获取文件大小（优先使用 UploadEstimatedSize，如果没有则使用 TotalSize）
	// 与 create revision 逻辑保持一致：ManualUpload 使用 UploadEstimatedSize
	var fileSize int64
	if entity.UploadEstimatedSize != nil && *entity.UploadEstimatedSize > 0 {
		fileSize = *entity.UploadEstimatedSize
	} else if entity.TotalSize > 0 {
		fileSize = entity.TotalSize
	} else {
		return nil, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"revision has no valid size information (TotalSize=%d, UploadEstimatedSize=%v)",
			entity.TotalSize, entity.UploadEstimatedSize,
		)
	}

	// 构造工单标题和描述
	// 标题格式: 模型导入工单-{模型名称}-{版本名称}-{日期}
	title := GenerateModelImportTicketTitle(modelEntity.Name, entity.Name)

	// 处理UploadModelID，可能为nil
	uploadModelID := ""
	if entity.UploadModelID != nil {
		uploadModelID = *entity.UploadModelID
	}

	description := fmt.Sprintf("模型ID: %s\n版本ID: %s\n预估大小: %d bytes (%.2f MB)\n上传模型ID: %s",
		modelUUID.String(), revisionUUID.String(), fileSize, float64(fileSize)/(1024*1024), uploadModelID)
	comment := "通过重新手动上传方式创建模型版本"

	// 在事务中执行：调用 worker 创建目录（如果需要）→ 创建工单 → 更新状态
	var ticketID string
	var workerDirCreated bool // 标记 worker 目录是否已创建（用于失败时清理）
	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 调用 worker 创建目录（确保目录存在，幂等操作）
		// 与 manual upload 创建流程保持一致：在创建工单之前调用 worker
		if entity.SourceID != nil && !entity.SourceID.IsEmpty() {
			// Worker 会从数据库读取 revision.file_mount_path 和 source.file_storage_path
			logger.Infof(
				"Calling worker to ensure manual upload directories exist: revisionID=%s, sourceID=%s (worker will read paths from DB)",
				revisionUUID.String(),
				entity.SourceID.String(),
			)
			serviceHeader := createServiceHeaderForWorker(header)
			createDirErr := b.workerClient.ManualUploadModel(
				ctx,
				serviceHeader,
				&modelUUID,
				&revisionUUID,
				entity.SourceID,
			)
			if createDirErr != nil {
				logger.Errorf(
					"Failed to create/ensure revision directories via worker: revisionID=%s, sourceID=%s, error=%v",
					revisionUUID.String(),
					entity.SourceID.String(),
					createDirErr,
				)
				return errors.NewRPCErrorf(
					codes.ModelRepoRevisionManualUploadFailed,
					"failed to create/ensure revision directories via worker: %v",
					createDirErr,
				)
			}
			workerDirCreated = true // 标记目录已创建/确保存在
			logger.Infof("Revision directories ensured successfully: revisionID=%s, sourceID=%s",
				revisionUUID.String(), entity.SourceID.String())
		}

		// 2. 调用 ticket manager 创建工单（外部服务调用，不在事务内）
		// 注意：虽然代码在事务内，但 ticket manager 调用是外部服务，实际执行在事务外
		if b.ticketClient == nil {
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionCreateFailed,
				"ticket client is not configured, cannot create import ticket",
			)
		}

		var createTicketErr error
		ticketID, createTicketErr = b.ticketClient.CreateModelImportTicket(
			ctx,
			header,
			modelUUID,
			revisionUUID,
			filePath,
			fileSize,
			title,
			description,
			comment,
		)
		if createTicketErr != nil {
			logger.Errorf("Failed to create model import ticket: revisionID=%s, error=%v",
				revisionUUID.String(), createTicketErr)
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionCreateFailed,
				"failed to create model import ticket: %v",
				createTicketErr,
			)
		}

		logger.Infof("Model import ticket created successfully: revisionID=%s, ticketID=%s",
			revisionUUID.String(), ticketID)

		// 3. 工单创建成功后，更新 revision 状态为 IMPORTING（使用条件更新，类似 redownload 逻辑）
		// 允许从 UNAVAILABLE、ALLOCATED、IMPORTING 变为 IMPORTING，只排除 AVAILABLE 和 DELETING
		// 如果当前状态已经是 IMPORTING，状态更新会被跳过（RowsAffected == 0），但不影响流程继续
		excludeStates := []types.RevisionState{
			types.RevisionStateAvailable,
			types.RevisionStateDeleting,
		}

		updated, updateErr := b.revisionRepo.UpdateRevisionStateIfNotIn(
			ctx,
			tx,
			revisionUUID,
			types.RevisionStateImporting,
			excludeStates,
		)
		if updateErr != nil {
			logger.Errorf("Failed to update revision state to IMPORTING: revisionID=%s, error=%v",
				revisionUUID.String(), updateErr)
			return errors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to update revision state to IMPORTING: %v",
				updateErr,
			)
		}

		if !updated {
			// 更新失败（RowsAffected == 0），可能是以下情况：
			// 1. 当前状态在排除列表中（AVAILABLE 或 DELETING）- 需要中断流程
			// 2. 当前状态已经是 IMPORTING - 这是正常的，继续执行后续流程
			if entity.State == string(types.RevisionStateAvailable) ||
				entity.State == string(types.RevisionStateDeleting) {
				logger.Infof(
					"Skipping state update: revisionID=%s, attemptedNewState=IMPORTING. Revision is already in excluded state (AVAILABLE or DELETING).",
					revisionUUID.String(),
				)
				// 如果 revision 状态更新被跳过，模型状态更新也应该被跳过
				logger.Infof(
					"Skipping model state update: modelID=%s. Model state has already been updated by other process when revision state was set to excluded state.",
					modelUUID.String(),
				)
				return nil
			}
			// 如果当前状态已经是 IMPORTING，状态更新被跳过是正常的，继续执行后续流程
			logger.Infof(
				"State update skipped (already IMPORTING): revisionID=%s, currentState=IMPORTING, newState=IMPORTING. This is normal and the flow continues.",
				revisionUUID.String(),
			)
		}

		logger.Infof(
			"Updated revision state: revisionID=%s, newState=IMPORTING (using atomic conditional update)",
			revisionUUID.String(),
		)

		// 4. 更新模型状态（基于所有版本状态）
		if updateModelStateErr := b.UpdateModelStateBasedOnRevisions(ctx, tx, modelUUID); updateModelStateErr != nil {
			logger.Warnf("Failed to update model state after revision state update: modelID=%s, error=%v",
				modelUUID.String(), updateModelStateErr)
			// 不中断流程，模型状态更新失败不应该影响版本状态更新
			// 但记录警告日志，便于后续排查
		}

		return nil
	})

	if txErr != nil {
		// 事务失败，如果 worker 目录已创建，需要清理（虽然 worker 操作是幂等的，但为了保持一致性）
		if workerDirCreated && entity.SourceID != nil && !entity.SourceID.IsEmpty() {
			logger.Infof("Cleaning up worker directories after transaction failure: revisionID=%s",
				revisionUUID.String())
			serviceHeader := createServiceHeaderForWorker(header)
			if cleanupErr := b.workerClient.DeleteRevision(ctx, serviceHeader, &modelUUID, &revisionUUID); cleanupErr != nil {
				logger.Errorw("Failed to cleanup worker directories after transaction failure",
					"revision_id", revisionUUID.String(),
					"model_id", modelUUID.String(),
					"error", cleanupErr)
				// 注意：如果清理失败，failover daemon 会通过 RecoverDeletingRevisions 清理
			} else {
				logger.Infow("Successfully cleaned up worker directories after transaction failure",
					"revision_id", revisionUUID.String(),
					"model_id", modelUUID.String())
			}
		}
		return nil, txErr
	}

	logger.Infof("RemanualUpload completed successfully: modelID=%s, revisionID=%s, ticketID=%s",
		modelUUID.String(), revisionUUID.String(), ticketID)

	return &api.RemanualUploadResponse{
		TicketID: ticketID,
	}, nil
}

// CompleteUpload 完成手动上传
// 转发请求到 worker 的 complete 接口，完成手动上传流程
// 此接口使用 service token 鉴权，不需要检查用户权限
//
//nolint:gocyclo,funlen // 函数包含复杂的状态转换逻辑（计算大小、扣减配额、状态更新），需要按顺序执行多个步骤，拆分会影响可读性和错误处理
func (b *modelRevisionBusiness) CompleteUpload(
	ctx context.Context,
	req *api.CompleteUploadRequest,
) (*api.CompleteUploadResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "complete upload request is nil")
	}

	if req.ModelID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}
	if req.RevisionID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}

	// 解析UUID并验证格式
	revisionUUID, parseRevisionUUIDErr := types.ParseUUID(req.RevisionID)
	if parseRevisionUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseRevisionUUIDErr)
	}

	modelUUID, parseModelUUIDErr := types.ParseUUID(req.ModelID)
	if parseModelUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseModelUUIDErr)
	}

	// 获取 header（用于转发到 worker）
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	logger := trace.GetLogger(ctx)
	logger.Infof("CompleteUpload: modelID=%s, revisionID=%s",
		modelUUID.String(), revisionUUID.String())

	var err error // 声明 err 变量，用于后续事务操作

	// ========================================================================
	// 步骤0：检查 revision 状态，支持幂等操作
	// ========================================================================
	// CompleteUpload 应该是幂等的，可以在不同阶段重新执行：
	// - IMPORTING: 正常流程，调用 worker
	// - IMPORT_COMMITTING: worker 已完成，跳过 worker 调用，继续后续步骤
	// - IMPORTED: 已经完成，直接返回成功（幂等）
	revisionEntity, getRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &revisionUUID)
	if getRevisionErr != nil {
		if stderrors.Is(getRevisionErr, domain.ErrEntityNotFound) {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionNotFound,
				"revision not found: %s",
				revisionUUID.String(),
			)
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get revision: %v",
			getRevisionErr,
		)
	}

	currentState := types.RevisionState(revisionEntity.State)

	// 状态机校验（包含幂等场景）
	// CompleteUpload 应该是幂等的，可以在不同阶段重新执行：
	// - IMPORTING: 正常流程，调用 worker
	// - IMPORT_COMMITTING: worker 已完成，跳过 worker 调用，继续后续步骤
	// - IMPORTED: 已经完成，直接返回成功（幂等）
	switch currentState {
	case types.RevisionStateImported:
		return b.buildCompleteUploadResponseFromRevision(
			ctx,
			revisionEntity,
			modelUUID,
			revisionUUID,
			"Upload already completed",
		)
	case types.RevisionStateImporting, types.RevisionStateImportCommitting:
		// allowed, continue
	default:
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"revision state must be IMPORTING or IMPORT_COMMITTING to complete upload, current state: %s, revisionID=%s",
			currentState,
			revisionUUID.String(),
		)
	}

	// 定义 worker 响应结构
	var workerResponse struct {
		Message     string `json:"message"`
		ModelID     string `json:"model_id"`
		RevisionID  string `json:"revision_id"`
		SourceID    string `json:"source_id"`
		FileCount   int32  `json:"file_count"`
		TotalSize   int64  `json:"total_size"`
		StoragePath string `json:"storage_path"`
	}

	// ========================================================================
	// 步骤1：根据状态决定是否调用 worker
	// ========================================================================
	if currentState == types.RevisionStateImporting {
		// 状态是 IMPORTING，需要调用 worker
		var callErr error
		workerResponse, callErr = b.callWorkerCompleteUpload(ctx, header, req, modelUUID, revisionUUID)
		if callErr != nil {
			return nil, callErr
		}
		logger.Infof(
			"Worker completed upload and updated revision to IMPORT_COMMITTING: revisionID=%s, totalSize=%d bytes",
			revisionUUID.String(),
			workerResponse.TotalSize,
		)
		// 注意：worker 返回 response 时，revision 状态已同步更新为 IMPORT_COMMITTING，事务已提交
		// 可以假设状态是 IMPORT_COMMITTING，不需要重新获取状态
	} else {
		// 状态是 IMPORT_COMMITTING，worker 已完成，从数据库读取数据
		logger.Infof("Revision is already in IMPORT_COMMITTING state, skipping worker call (idempotent): revisionID=%s",
			revisionUUID.String())

		// 从数据库构建 worker 响应结构
		var buildErr error
		workerResponse, buildErr = b.buildWorkerResponseFromRevision(ctx, revisionEntity, modelUUID, revisionUUID)
		if buildErr != nil {
			return nil, buildErr
		}
	}

	// ========================================================================
	// 步骤2：获取 model 实体（用于后续配额扣减）
	// ========================================================================
	modelEntity, getModelErr := b.modelRepo.GetModelByID(ctx, b.db, &modelUUID)
	if getModelErr != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model: %v",
			getModelErr,
		)
	}

	// ========================================================================
	// 步骤3：事务外扣减配额（基于实际大小）
	// ========================================================================
	if b.quotaClient == nil {
		return nil, errors.NewRPCErrorf(
			codes.ConnectError,
			"quota client is not initialized",
		)
	}

	// 使用 force=true 强制扣除配额（修正行为，允许超额使用）
	// 文件已经占用存储空间，必须扣减配额，避免数据不一致
	quotaDeductionErr := b.DeductQuotaForRevision(ctx, revisionUUID, workerResponse.TotalSize, modelEntity, true)
	if quotaDeductionErr != nil {
		logger.Errorf("Quota deduction failed for revision %s: %v", revisionUUID.String(), quotaDeductionErr)
		// 配额扣减失败，版本保持在 IMPORT_COMMITTING 状态，由 Failover 处理
		// 保持原始错误码，让 Failover 能够正确区分错误类型（配额不足 vs 服务异常）
		// 返回错误，但不回滚文件上传（文件已占用存储空间）
		return nil, quotaDeductionErr
	}

	logger.Infof("Successfully deducted quota: revisionID=%s, size=%d bytes (%.2f MB)",
		revisionUUID.String(), workerResponse.TotalSize, float64(workerResponse.TotalSize)/(1024*1024))

	// ========================================================================
	// 步骤4：在事务内更新状态为 IMPORTED
	// ========================================================================
	err = b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 3.1 使用原子更新：将状态从 IMPORT_COMMITTING更新为 IMPORTED（或如果已是 IMPORTED 则幂等）
		// 注意：worker 返回 response 时，revision 状态已同步更新为 IMPORT_COMMITTING，事务已提交
		// 因此正常情况下当前状态是 IMPORT_COMMITTING，需要更新为 IMPORTED。
		//
		// 状态处理说明：
		// - IMPORT_COMMITTING：正常情况，更新为 IMPORTED
		// - IMPORTED：并发/重试场景，已是目标状态，更新变为 no-op（updated=true），幂等返回成功
		// - IMPORTED 不在 excludeStates 中：允许上述幂等行为，避免走 !updated 的错误分支
		// - 其他状态（AVAILABLE/DELETING/UNAVAILABLE 等）在 excludeStates 中：不允许被 CompleteUpload 推进为 IMPORTED
		excludeStates := []types.RevisionState{
			types.RevisionStateCreated,
			types.RevisionStateAllocating,
			types.RevisionStateAllocated,
			types.RevisionStateImporting, // 排除 IMPORTING（如果状态仍然是 IMPORTING，说明 worker 没有正确更新状态）
			// 不排除 IMPORT_COMMITTING，允许从 IMPORT_COMMITTING 更新为 IMPORTED
			// 不排除 IMPORTED，允许幂等更新（如果已是 IMPORTED，更新变为 no-op）
			types.RevisionStateAvailable, // 排除 AVAILABLE（不应被 CompleteUpload 推进）
			types.RevisionStateUnavailable,
			types.RevisionStateDeleting,
		}
		updated, updateErr := b.revisionRepo.UpdateRevisionStateIfNotIn(
			ctx,
			tx,
			revisionUUID,
			types.RevisionStateImported,
			excludeStates,
		)
		if updateErr != nil {
			return errors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to update revision state atomically: %v",
				updateErr,
			)
		}

		if !updated {
			// 更新被跳过意味着当前状态落入 excludeStates（或并发事务已变更为不允许的状态）
			// 这里不再额外读取 DB（避免无意义的二次查询），直接返回错误交由调用方重试或由 failover 修复。
			logger.Warnf(
				"Atomic update to IMPORTED was skipped after quota deduction; revision state is not in an updatable set (likely excluded state). revisionID=%s",
				revisionUUID.String(),
			)
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionStateInvalid,
				"revision state is not IMPORT_COMMITTING, cannot update to IMPORTED after quota deduction, please retry: revisionID=%s",
				revisionUUID.String(),
			)
		}

		// 3.2 原子更新成功，继续更新模型状态
		if updateModelStateErr := b.UpdateModelStateBasedOnRevisions(ctx, tx, modelUUID); updateModelStateErr != nil {
			logger.Warnf("Failed to update model state after revision state update: modelID=%s, error=%v",
				modelUUID.String(), updateModelStateErr)
			// 不中断流程，模型状态更新失败不应该影响版本状态更新
		}

		logger.Infof("Updated revision to IMPORTED: revisionID=%s", revisionUUID.String())
		return nil
	})
	if err != nil {
		logger.Errorf("Failed to update revision to IMPORTED: %v", err)
		// 配额已扣减，但状态更新失败，这种情况应该很少见
		// Failover 可以检测到这种情况并修复
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"quota deducted but failed to update state to IMPORTED: %v",
			err,
		)
	}

	return &api.CompleteUploadResponse{
		Message:     workerResponse.Message,
		ModelID:     workerResponse.ModelID,
		RevisionID:  workerResponse.RevisionID,
		SourceID:    workerResponse.SourceID,
		FileCount:   workerResponse.FileCount,
		TotalSize:   workerResponse.TotalSize,
		StoragePath: workerResponse.StoragePath,
	}, nil
}

// buildCompleteUploadResponseFromRevision 从 revision 实体构建 CompleteUploadResponse
// 用于 IMPORTED 状态的幂等返回
func (b *modelRevisionBusiness) buildCompleteUploadResponseFromRevision(
	ctx context.Context,
	revisionEntity *domain.ModelRevisionEntity,
	modelUUID, revisionUUID types.UUID,
	message string,
) (*api.CompleteUploadResponse, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("Revision already completed (state=IMPORTED), returning success (idempotent): revisionID=%s",
		revisionUUID.String())

	// 从数据库读取数据构建响应
	var sourceEntity domain.ModelRevisionSourceEntity
	sourceID := ""
	storagePath := ""
	if revisionEntity.SourceID != nil {
		if err := b.db.WithContext(ctx).Where("id = ?", revisionEntity.SourceID).First(&sourceEntity).Error; err != nil {
			logger.Warnf("Failed to get source for completed revision: %v", err)
			// 即使获取 source 失败，也返回成功（幂等），使用 revision 的 SourceID
			sourceID = revisionEntity.SourceID.String()
		} else {
			sourceID = sourceEntity.ID.String()
			storagePath = sourceEntity.FileStoragePath
		}
	}

	fileCount := b.getFileCountFromRevision(revisionEntity)

	return &api.CompleteUploadResponse{
		Message:     message,
		ModelID:     modelUUID.String(),
		RevisionID:  revisionUUID.String(),
		SourceID:    sourceID,
		FileCount:   fileCount,
		TotalSize:   revisionEntity.TotalSize,
		StoragePath: storagePath,
	}, nil
}

// callWorkerCompleteUpload 调用 worker 的 CompleteUpload 接口并验证响应
// 返回解析后的 worker 响应结构
func (b *modelRevisionBusiness) callWorkerCompleteUpload(
	ctx context.Context,
	header *common.Header,
	req *api.CompleteUploadRequest,
	modelUUID, revisionUUID types.UUID,
) (struct {
	Message     string `json:"message"`
	ModelID     string `json:"model_id"`
	RevisionID  string `json:"revision_id"`
	SourceID    string `json:"source_id"`
	FileCount   int32  `json:"file_count"`
	TotalSize   int64  `json:"total_size"`
	StoragePath string `json:"storage_path"`
}, error,
) {
	logger := trace.GetLogger(ctx)

	var workerResponse struct {
		Message     string `json:"message"`
		ModelID     string `json:"model_id"`
		RevisionID  string `json:"revision_id"`
		SourceID    string `json:"source_id"`
		FileCount   int32  `json:"file_count"`
		TotalSize   int64  `json:"total_size"`
		StoragePath string `json:"storage_path"`
	}

	// 处理 readme_filename（可选）
	readmeFilename := "README.md"
	if req.ReadmeFilename != nil && *req.ReadmeFilename != "" {
		readmeFilename = *req.ReadmeFilename
	}

	// 转发请求到 worker（worker 会更新 revision、source 和状态为 IMPORT_COMMITTING）
	serviceHeader := createServiceHeaderForWorker(header)
	responseBody, err := b.workerClient.CompleteUpload(
		ctx,
		serviceHeader,
		&modelUUID,
		&revisionUUID,
		readmeFilename,
	)
	if err != nil {
		logger.Errorf("CompleteUpload failed: %v", err)
		return workerResponse, errors.NewRPCErrorf(
			codes.ModelRepoRevisionUploadFailed,
			"failed to complete upload: %v",
			err,
		)
	}

	// 检查响应体是否为空
	if len(responseBody) == 0 {
		logger.Error("Worker returned empty response body")
		return workerResponse, errors.NewRPCErrorf(
			codes.ModelRepoRevisionUploadFailed,
			"worker returned empty response body",
		)
	}

	// 解析 worker 响应
	if err := json.Unmarshal(responseBody, &workerResponse); err != nil {
		logger.Errorf("Failed to unmarshal worker response: %v, response body: %s", err, string(responseBody))
		return workerResponse, errors.NewRPCErrorf(
			codes.ModelRepoRevisionUploadFailed,
			"failed to parse worker response: %v, response body: %s",
			err, string(responseBody),
		)
	}

	// 验证响应字段的完整性（检查关键字段是否为空）
	if workerResponse.ModelID == "" {
		return workerResponse, errors.NewRPCErrorf(
			codes.ModelRepoRevisionUploadFailed,
			"worker response missing model_id field",
		)
	}
	if workerResponse.RevisionID == "" {
		return workerResponse, errors.NewRPCErrorf(
			codes.ModelRepoRevisionUploadFailed,
			"worker response missing revision_id field",
		)
	}
	if workerResponse.SourceID == "" {
		return workerResponse, errors.NewRPCErrorf(
			codes.ModelRepoRevisionUploadFailed,
			"worker response missing source_id field",
		)
	}

	// 验证 SourceID 格式
	if _, parseSourceUUIDErr := types.ParseUUID(workerResponse.SourceID); parseSourceUUIDErr != nil {
		return workerResponse, errors.NewRPCErrorf(
			codes.ModelRepoRevisionUploadFailed,
			"invalid source id in worker response: %v",
			parseSourceUUIDErr,
		)
	}

	return workerResponse, nil
}

// buildWorkerResponseFromRevision 从 revision 实体构建 worker 响应结构
// 用于 IMPORT_COMMITTING 状态，从数据库读取数据
func (b *modelRevisionBusiness) buildWorkerResponseFromRevision(
	ctx context.Context,
	revisionEntity *domain.ModelRevisionEntity,
	modelUUID, revisionUUID types.UUID,
) (struct {
	Message     string `json:"message"`
	ModelID     string `json:"model_id"`
	RevisionID  string `json:"revision_id"`
	SourceID    string `json:"source_id"`
	FileCount   int32  `json:"file_count"`
	TotalSize   int64  `json:"total_size"`
	StoragePath string `json:"storage_path"`
}, error,
) {
	var workerResponse struct {
		Message     string `json:"message"`
		ModelID     string `json:"model_id"`
		RevisionID  string `json:"revision_id"`
		SourceID    string `json:"source_id"`
		FileCount   int32  `json:"file_count"`
		TotalSize   int64  `json:"total_size"`
		StoragePath string `json:"storage_path"`
	}

	// 获取 source 信息
	var sourceEntity domain.ModelRevisionSourceEntity
	if revisionEntity.SourceID != nil {
		if err := b.db.WithContext(ctx).Where("id = ?", revisionEntity.SourceID).First(&sourceEntity).Error; err != nil {
			return workerResponse, errors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to get revision source: %v",
				err,
			)
		}
	} else {
		return workerResponse, errors.NewRPCErrorf(
			codes.ModelRepoRevisionUploadFailed,
			"revision source_id is nil in IMPORT_COMMITTING state: revisionID=%s",
			revisionUUID.String(),
		)
	}

	fileCount := b.getFileCountFromRevision(revisionEntity)

	// 构建 worker 响应结构（用于后续步骤）
	workerResponse = struct {
		Message     string `json:"message"`
		ModelID     string `json:"model_id"`
		RevisionID  string `json:"revision_id"`
		SourceID    string `json:"source_id"`
		FileCount   int32  `json:"file_count"`
		TotalSize   int64  `json:"total_size"`
		StoragePath string `json:"storage_path"`
	}{
		Message:     "Upload completed",
		ModelID:     modelUUID.String(),
		RevisionID:  revisionUUID.String(),
		SourceID:    sourceEntity.ID.String(),
		FileCount:   fileCount,
		TotalSize:   revisionEntity.TotalSize,
		StoragePath: sourceEntity.FileStoragePath,
	}

	return workerResponse, nil
}

// getFileCountFromRevision 从 revision 的 files 字段计算文件数量
// 处理 integer overflow：文件数量不太可能超过 int32 最大值，但为了安全添加检查
func (b *modelRevisionBusiness) getFileCountFromRevision(revisionEntity *domain.ModelRevisionEntity) int32 {
	if len(revisionEntity.Files) == 0 {
		return 0
	}

	var filesMap map[string]interface{}
	if err := json.Unmarshal(revisionEntity.Files, &filesMap); err != nil {
		return 0
	}

	fileCount := len(filesMap)
	// 检查 integer overflow：int32 最大值是 2147483647
	// 文件数量不太可能超过这个值，但如果超过则截断为最大值
	const maxInt32 = int32(^uint32(0) >> 1)
	if fileCount > int(maxInt32) {
		return maxInt32
	}

	return int32(fileCount)
}

// getSourceVersionFromEntity 从版本实体中获取 source_version
// 优化嵌套逻辑：优先从已加载的 Source 中获取，否则查询数据库
// 参数:
//   - ctx: 上下文
//   - tx: 数据库事务
//   - entity: 版本实体
//
// 返回:
//   - string: source_version，如果未找到则返回空字符串
func (b *modelRevisionBusiness) getSourceVersionFromEntity(
	ctx context.Context,
	tx *gorm.DB,
	entity *domain.ModelRevisionEntity,
) string {
	// 如果没有 SourceID，直接返回空字符串
	if entity.SourceID == nil {
		return ""
	}

	// 优先从已加载的 Source 中获取
	if entity.Source != nil && entity.Source.SourceVersion != nil {
		return *entity.Source.SourceVersion
	}

	// 如果 source 未加载，查询数据库
	var sourceEntity domain.ModelRevisionSourceEntity
	if err := tx.WithContext(ctx).Where("id = ?", entity.SourceID).First(&sourceEntity).Error; err != nil {
		return ""
	}

	if sourceEntity.SourceVersion != nil {
		return *sourceEntity.SourceVersion
	}

	return ""
}

// createRevisionSource 创建模型版本源实体
// 注意：此方法仅用于 MANUAL_UPLOAD 方式
// DOWNLOAD 和 SAVE_AS 方式的 source 会在 worker 中创建
func (b *modelRevisionBusiness) createRevisionSourceFromRequest(
	ctx context.Context,
	tx *gorm.DB,
	req *api.CreateModelRevisionRequest,
	sourceID types.UUID,
	storagePath string,
) (*domain.ModelRevisionSourceEntity, error) {
	_ = ctx
	_ = tx

	if req == nil || req.Revision == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision info is required")
	}

	revision := req.Revision
	importMethod := revision.ImportMethod

	// 只处理 MANUAL_UPLOAD 方式
	if importMethod != types.ImportMethodManualUpload {
		return nil, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"createRevisionSourceFromRequest should only be called for MANUAL_UPLOAD method, got: %s",
			importMethod,
		)
	}

	if storagePath == "" {
		return nil, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"storagePath is required for manual upload",
		)
	}

	now := time.Now()
	sourceEntity := &domain.ModelRevisionSourceEntity{
		BaseModel: types.BaseModel{
			ID:        sourceID,
			CreatedAt: now,
			UpdatedAt: now,
		},
		// 手动上传方式：使用 worker 返回的 storagePath
		FileStoragePath: storagePath,
		State:           types.RevisionSourceStateCreated,
		// Files和TotalSize字段已从API中移除，现在由服务端管理
		// 设置默认值
		Files:     []byte("{}"),
		TotalSize: 0,
	}

	// 验证源实体
	if validateSourceEntityErr := domain.ValidateModelRevisionSourceEntity(sourceEntity); validateSourceEntityErr != nil {
		// MANUAL_UPLOAD 方式下，source 验证失败应该报错
		if domain.IsValidationError(validateSourceEntityErr) {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionManualUploadFailed,
				"source entity validation failed for manual upload: %v",
				validateSourceEntityErr,
			)
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionManualUploadFailed,
			"source entity validation error for manual upload: %v",
			validateSourceEntityErr,
		)
	}

	return sourceEntity, nil
}

// setupProjectShare 设置项目级别分享
// 将复杂的项目分享逻辑提取为独立方法，减少嵌套复杂度
func (b *modelRevisionBusiness) setupProjectShare(
	ctx context.Context,
	tx *gorm.DB,
	req *api.ShareModelRevisionRequest,
	newModelEntity *domain.ModelEntity,
) error {
	if req.ScopeID == nil {
		tx.Rollback()
		return errors.NewRPCErrorf(codes.InvalidArguments, "scope_id is required for project share")
	}

	// 项目级别分享
	newModelEntity.OwnerType = int32(types.OwnerTypeProject)

	// 设置项目ID
	projectID, parseProjectIDErr := types.ParseUUID(*req.ScopeID)
	if parseProjectIDErr != nil {
		tx.Rollback()
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid project id: %v", parseProjectIDErr)
	}
	newModelEntity.ProjectID = &projectID

	// 项目级别分享需要设置OrganizationID（通过ExternalClient获取）
	projects, err := b.externalClient.GetProjectsWithIDs(ctx, []types.UUID{projectID})
	if err != nil {
		tx.Rollback()
		return errors.NewRPCErrorf(codes.InvalidArguments, "failed to get project organization: %v", err)
	}
	if len(projects) == 0 {
		tx.Rollback()
		return errors.NewRPCErrorf(codes.InvalidArguments, "project not found: %s", projectID.String())
	}

	// 从项目信息中获取组织ID
	if !projects[0].ParentID.IsEmpty() {
		newModelEntity.OrganizationID = &projects[0].ParentID
	}

	return nil
}

// UpdateModelRevisionReadme 更新模型版本README
//
//nolint:gocyclo // 函数包含复杂的README更新逻辑，包括权限检查和内容验证，复杂度较高但逻辑清晰
func (b *modelRevisionBusiness) UpdateModelRevisionReadme(
	ctx context.Context,
	req *api.UpdateModelRevisionReadmeRequest,
) error {
	if req == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "update model revision readme request is nil")
	}
	if req.ModelID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}
	if req.RevisionID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}

	// 解析模型UUID
	modelUUID, parseModelUUIDErr := types.ParseUUID(req.ModelID)
	if parseModelUUIDErr != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseModelUUIDErr)
	}

	// 解析版本UUID
	revisionUUID, parseRevisionUUIDErr := types.ParseUUID(req.RevisionID)
	if parseRevisionUUIDErr != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseRevisionUUIDErr)
	}

	// 获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 获取现有的模型版本
	existingRevision, getRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &revisionUUID)
	if getRevisionErr != nil {
		if stderrors.Is(getRevisionErr, domain.ErrEntityNotFound) {
			return errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "model revision not found")
		}
		return errors.NewRPCErrorf(codes.UnknownInternalError, "failed to get model revision: %v", getRevisionErr)
	}

	// 验证版本是否属于指定的模型
	if existingRevision.ModelID != modelUUID {
		return errors.NewRPCErrorf(codes.InvalidArguments, "revision does not belong to the specified model")
	}

	// 获取模型信息以进行权限检查
	modelEntity, getModelErr := b.modelRepo.GetModelByID(ctx, b.db, &modelUUID)
	if getModelErr != nil {
		if stderrors.Is(getModelErr, domain.ErrEntityNotFound) {
			return errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
		}
		return errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model: %v", getModelErr)
	}

	// 检查模型版本更新权限
	if err := checkModelUpdatePermission(ctx, modelEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.externalClient); err != nil {
		return err
	}

	// 应用README更新请求到现有实体
	b.revisionMapper.UpdateRevisionReadmeRequestToEntity(req, existingRevision)

	// 调用Repository层更新模型版本
	_, updateRevisionErr := b.revisionRepo.UpdateModelRevision(ctx, b.db, existingRevision)
	if updateRevisionErr != nil {
		return errors.NewRPCErrorf(codes.UnknownInternalError, "failed to update model revision: %v", updateRevisionErr)
	}

	// 检查当前revision是否为模型的最新版本，如果是则同步更新模型的readme
	latestRevision, getLatestErr := b.revisionRepo.GetLatestModelRevision(ctx, b.db, &modelUUID)
	if getLatestErr != nil {
		// 如果获取最新版本失败，记录错误但不影响revision更新
		trace.GetLogger(ctx).Warnf("failed to get latest revision for model %s: %v", modelUUID, getLatestErr)
	} else if latestRevision != nil && latestRevision.ID == revisionUUID {
		// 当前revision是最新版本，同步更新模型的readme
		modelEntity.Readme = existingRevision.Readme
		_, updateModelErr := b.modelRepo.UpdateModel(ctx, b.db, modelEntity)
		if updateModelErr != nil {
			// 如果模型readme更新失败，记录错误但不影响revision更新
			trace.GetLogger(ctx).Warnf("failed to sync model readme for model %s: %v", modelUUID, updateModelErr)
		} else {
			trace.GetLogger(ctx).Infof("successfully synced model readme for model %s from latest revision %s", modelUUID, revisionUUID)
		}
	}

	return nil
}

// BatchGetModelRevisionQuotaUsages 获取全量模型版本配额占用情况
// 返回所有已分配配额的模型版本的配额占用情况
// 参数:
//   - ctx: 请求上下文
//
// 返回:
//   - *api.BatchGetModelRevisionQuotaUsagesResponse: 配额占用情况响应
//   - error: 查询失败时的错误信息
func (b *modelRevisionBusiness) BatchGetModelRevisionQuotaUsages(
	ctx context.Context,
) (*api.BatchGetModelRevisionQuotaUsagesResponse, error) {
	// 构建查询条件，只查询已分配配额的版本
	conditions := make(map[string]interface{})

	// 添加状态过滤条件：只查询已分配配额的版本
	// 使用domain层的函数获取占用配额的状态列表
	quotaOccupyingStates := domain.GetQuotaOccupyingStates()
	stateStrings := make([]string, len(quotaOccupyingStates))
	for i, state := range quotaOccupyingStates {
		stateStrings[i] = string(state)
	}
	conditions["states"] = stateStrings

	// 调用Repository层查询配额占用情况
	quotaUsages, err := b.revisionRepo.BatchGetModelRevisionQuotaUsages(ctx, b.db, conditions)
	if err != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model revision quota usage: %v",
			err,
		)
	}

	// 直接返回，无需转换（因为都是 domain.ModelRevisionQuotaUsage 类型）
	return &api.BatchGetModelRevisionQuotaUsagesResponse{
		QuotaUsages: quotaUsages,
	}, nil
}

// BatchGetModelRevisionPaths 批量查询模型版本路径信息
// 根据版本ID列表批量查询模型版本的基本信息，包括模型ID、版本ID和文件挂载路径
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 数据查询 - 调用Repository层进行批量查询
// 3. 数据转换 - 将Domain实体转换为API响应格式
// 4. 结果处理 - 区分找到和未找到的版本ID
//
// 参数:
//   - ctx: 请求上下文
//   - req: 批量查询请求，包含版本ID列表
//
// 返回:
//   - *api.BatchPreCheckRevisionInfoResponse: 批量查询响应，包含版本信息列表和未找到的ID列表
//   - error: 查询失败时的错误信息
//
//nolint:funlen // 函数长度较长，但逻辑清晰，无需拆分
func (b *modelRevisionBusiness) BatchPreCheckRevisionInfo(
	ctx context.Context,
	req *api.BatchPreCheckRevisionInfoRequest,
) (*api.BatchPreCheckRevisionInfoResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "batch get model revision info request is nil")
	}

	if len(req.RevisionIDs) == 0 {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision ids list is empty")
	}

	// 获取用户信息进行权限检查
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, traceID := types.GetHeaderInfo(header)

	// 设置trace信息
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	trace.GetLogger(ctx).Infof("BatchPreCheckRevisionInfo: userID=%d, orgID=%s, projectID=%s, revisionCount=%d",
		userID, orgUUID.String(), projectUUID.String(), len(req.RevisionIDs))

	// 先获取版本对应的模型信息（按OwnerType分类）
	modelInfosByOwnerType, err := b.revisionRepo.GetModelInfosInGroupByRevisionIDs(ctx, b.db, req.RevisionIDs)
	if err != nil {
		trace.GetLogger(ctx).Errorf("Failed to get model infos for revisions: %v", err)
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model infos for revisions: %v",
			err,
		)
	}

	totalModels := len(modelInfosByOwnerType.UserModels) + len(modelInfosByOwnerType.ProjectModels) +
		len(modelInfosByOwnerType.OrganizationModels) + len(modelInfosByOwnerType.PlatformModels)
	trace.GetLogger(ctx).Infof("Found %d models for %d revisions (User:%d, Project:%d, Org:%d, Platform:%d)",
		totalModels, len(req.RevisionIDs),
		len(modelInfosByOwnerType.UserModels), len(modelInfosByOwnerType.ProjectModels),
		len(modelInfosByOwnerType.OrganizationModels), len(modelInfosByOwnerType.PlatformModels))

	// 按不同OwnerType批量检查权限
	if err := batchCheckModelPermissionsBasedOnOwnertype(ctx, modelInfosByOwnerType, userID, orgUUID, projectUUID, domain.PermissionViewSharedModel, b.externalClient); err != nil {
		trace.GetLogger(ctx).Errorf("Permission check failed: %v", err)
		return nil, err
	}

	trace.GetLogger(ctx).Infof("Permission check passed for %d models", totalModels)

	// 调用Repository层进行批量查询
	revisionInfos, err := b.revisionRepo.BatchPreCheckRevisionInfo(ctx, b.db, req.RevisionIDs, req.IncludeModel)
	if err != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionGetFailed,
			"failed to batch precheck model revision info: %v",
			err,
		)
	}

	// 检查所有版本状态，如果有任意个不是Available，则返回失败
	var unavailableRevisions []string
	var unavailableDetails []string
	for _, info := range revisionInfos {
		if info.State != string(types.RevisionStateAvailable) {
			unavailableRevisions = append(unavailableRevisions, info.RevisionID)
			unavailableDetails = append(
				unavailableDetails,
				fmt.Sprintf("RevisionID=%s, State=%s", info.RevisionID, info.State),
			)
		}
	}

	// 如果有不可用的版本，返回失败
	if len(unavailableRevisions) > 0 {
		trace.GetLogger(ctx).Warnf("Precheck failed: %d revisions are not available", len(unavailableRevisions))
		trace.GetLogger(ctx).Warnf("Unavailable revision IDs: %v", unavailableRevisions)
		trace.GetLogger(ctx).Warnf("Unavailable revision details: %v", unavailableDetails)
		return &api.BatchPreCheckRevisionInfoResponse{
			RevisionInfos: []*domain.ModelRevisionInfo{},
			Success:       false,
		}, nil
	}

	trace.GetLogger(ctx).Infof("All %d revisions are available, precheck passed", len(revisionInfos))

	// 将相对路径格式化为带 hostpath 前缀的完整路径
	apiRevisionInfos := make([]*domain.ModelRevisionInfo, len(revisionInfos))
	for i, info := range revisionInfos {
		// 将 FileMountPath 从相对路径格式化为带协议前缀的完整路径
		var formattedFileMountPath string
		if info.FileMountPath != "" {
			formattedFileMountPath = mapper.FormatProtocolPathForAPI(info.FileMountPath, mapper.ModelPathTypeMount)
		}
		apiRevisionInfos[i] = &domain.ModelRevisionInfo{
			RevisionID:    info.RevisionID,
			ModelID:       info.ModelID,
			FileMountPath: formattedFileMountPath,
			State:         info.State,
			SourceName:    info.SourceName,
			ModelType:     info.ModelType,
			ModelUsage:    info.ModelUsage,
			ModelLanguage: info.ModelLanguage,
			ModelSpecs:    info.ModelSpecs,
		}
	}

	return &api.BatchPreCheckRevisionInfoResponse{
		RevisionInfos: apiRevisionInfos,
		Success:       true,
	}, nil
}

// GetDB 获取数据库连接
func (b *modelRevisionBusiness) GetDB() *gorm.DB {
	return b.db
}

// UpdateModelStateBasedOnRevisions 根据模型的所有版本状态更新模型状态
// 这个函数实现了版本状态和模型状态的关系逻辑
// 这是一个公开方法，供internalapi等模块调用
//
// 状态关系规则:
// 1. 如果模型有任何一个版本是AVAILABLE → 模型状态应该是AVAILABLE
// 2. 如果没有AVAILABLE，模型有任何一个版本是IMPORTED → 模型状态应该是IMPORTED
// 3. 如果没有AVAILABLE和IMPORTED，模型有任何一个版本是IMPORTING → 模型状态应该是IMPORTING
// 4. 如果没有AVAILABLE、IMPORTED和IMPORTING，模型有任何版本是UNAVAILABLE → 模型状态应该是UNAVAILABLE
// 5. 如果模型所有版本都是DELETING → 模型状态应该是DELETING
//
// 并发安全:
// - 锁顺序：先锁 revisions（SELECT FOR SHARE），再锁 model（SELECT FOR UPDATE）
// - 这与 worker 的锁顺序一致，避免死锁：
//   - Worker: 先 FOR SHARE 锁 revision，再 FOR UPDATE 锁 model
//   - Modelrepo server: 先 FOR SHARE 锁 revisions，再 FOR UPDATE 锁 model
//
// - FOR SHARE 锁允许并发读取但防止并发修改，适合只读场景
//
// 参数:
//   - ctx: 上下文
//   - tx: 数据库事务
//   - modelID: 模型ID
//
// 返回:
//   - error: 更新失败时的错误信息
//
//nolint:gocyclo,nestif,funlen // 函数复杂度较高，但状态判断逻辑需要多个条件分支，逻辑清晰
func (b *modelRevisionBusiness) UpdateModelStateBasedOnRevisions(
	ctx context.Context,
	tx *gorm.DB,
	modelID types.UUID,
) error {
	// 1. 先锁定 revisions（SELECT FOR SHARE），读取所有 revision 状态
	// 锁顺序：先锁 revisions（FOR SHARE），再锁 model（FOR UPDATE）
	// 这与 worker 的锁顺序一致，避免死锁：
	// - Worker: 先 FOR SHARE 锁 revision，再 FOR UPDATE 锁 model
	// - Modelrepo server: 先 FOR SHARE 锁 revisions，再 FOR UPDATE 锁 model
	// 使用 FOR SHARE 锁允许并发读取但防止并发修改，适合只读场景
	revisionStates, err := b.revisionRepo.GetModelRevisionStatesForShare(ctx, tx, modelID)
	if err != nil {
		return fmt.Errorf("failed to get revision states: %w", err)
	}

	// 2. 再锁定 model（SELECT FOR UPDATE），准备更新 model 状态
	// 锁顺序必须与 worker 一致，避免死锁
	_, err = b.modelRepo.GetModelByIDForUpdate(ctx, tx, &modelID)
	if err != nil {
		return fmt.Errorf("failed to lock model for update: %w", err)
	}

	// 如果没有版本，保持模型当前状态不变
	if len(revisionStates) == 0 {
		trace.GetLogger(ctx).Infof("no active revisions found for model %s, keeping current model state", modelID)
		return nil
	}

	// 根据版本状态确定模型状态
	var newModelState types.ModelState

	// 统计各种状态的版本数量
	hasAvailable := false
	hasImported := false
	hasImporting := false // 包括 IMPORTING 和 IMPORT_COMMITTING（IMPORT_COMMITTING 是 IMPORTING 的中间状态）
	hasUnavailable := false
	hasAllocated := false
	hasAllocating := false
	hasCreated := false
	hasDeleting := false
	deletingCount := 0
	totalCount := len(revisionStates)
	var unknownStates []string // 记录未知状态，用于错误报告

	for _, state := range revisionStates {
		switch state {
		case string(types.RevisionStateCreated):
			hasCreated = true
		case string(types.RevisionStateAllocating):
			hasAllocating = true
		case string(types.RevisionStateAllocated):
			hasAllocated = true
		case string(types.RevisionStateImporting):
			hasImporting = true
		case string(types.RevisionStateImportCommitting):
			// IMPORT_COMMITTING 是 IMPORTING 的中间状态，映射到模型的 IMPORTING 状态
			hasImporting = true
		case string(types.RevisionStateImported):
			hasImported = true
		case string(types.RevisionStateAvailable):
			hasAvailable = true
		case string(types.RevisionStateUnavailable):
			hasUnavailable = true
		case string(types.RevisionStateDeleting):
			hasDeleting = true
			deletingCount++
		default:
			// 记录未知状态
			if state == "" {
				unknownStates = append(unknownStates, "(empty)")
			} else {
				unknownStates = append(unknownStates, state)
			}
		}
	}

	// 如果存在未知状态，报错
	if len(unknownStates) > 0 {
		return fmt.Errorf(
			"model %s has revisions with unknown states: %v (revision states: %v)",
			modelID, unknownStates, revisionStates,
		)
	}

	// 按优先级确定模型状态（从高到低）：
	// 1. AVAILABLE - 最高优先级，表示有可用版本
	// 2. IMPORTED - 第二优先级，表示上传完成且配额已扣减，但尚未可用
	// 3. IMPORTING - 第三优先级，表示正在导入中（包括 IMPORT_COMMITTING 中间状态）
	//    - IMPORT_COMMITTING 是 IMPORTING 的中间状态，映射到模型的 IMPORTING 状态
	// 4. ALLOCATED - 第四优先级，表示已分配配额但尚未开始导入
	// 5. ALLOCATING - 第五优先级，表示正在尝试分配配额
	// 6. CREATED - 第六优先级，比 UNAVAILABLE 高，表示刚创建但尚未分配配额
	// 7. UNAVAILABLE - 第七优先级，表示不可用状态
	// 8. DELETING - 最低优先级，只有当所有版本都是 DELETING 时才使用
	if hasAvailable {
		newModelState = types.ModelStateAvailable
	} else if hasImported {
		// IMPORTED 优先级高于 IMPORTING，表示上传完成且配额已扣减
		newModelState = types.ModelStateImported
	} else if hasImporting {
		// IMPORTING 优先级高于 ALLOCATED，因为 IMPORTING 状态都是在 ALLOCATED 之后的
		// IMPORT_COMMITTING 是 IMPORTING 的中间状态，也映射到 IMPORTING
		newModelState = types.ModelStateImporting
	} else if hasAllocated {
		newModelState = types.ModelStateAllocated
	} else if hasAllocating {
		// ALLOCATING 优先级高于 CREATED，低于 ALLOCATED
		// 因为 ALLOCATING 表示正在尝试分配资源，比 CREATED 更进一步
		newModelState = types.ModelStateAllocating
	} else if hasCreated {
		// CREATED 优先级高于 UNAVAILABLE
		newModelState = types.ModelStateCreated
	} else if hasUnavailable {
		newModelState = types.ModelStateUnavailable
	} else if hasDeleting && deletingCount == totalCount {
		// 只有当所有版本都是 DELETING 时，模型状态才是 DELETING
		newModelState = types.ModelStateDeleting
	} else {
		// 如果所有条件都不满足，说明数据异常，应该报错而不是设置为 UNAVAILABLE（会占用配额）
		return fmt.Errorf(
			"cannot determine model state for model %s: no valid revision states found (revision states: %v, hasAvailable=%v, hasImported=%v, hasImporting=%v, hasAllocated=%v, hasAllocating=%v, hasCreated=%v, hasUnavailable=%v, hasDeleting=%v, deletingCount=%d, totalCount=%d)",
			modelID, revisionStates, hasAvailable, hasImported, hasImporting, hasAllocated, hasAllocating, hasCreated, hasUnavailable, hasDeleting, deletingCount, totalCount,
		)
	}

	// 通过repo层更新模型状态
	err = b.modelRepo.UpdateModelState(ctx, tx, modelID, newModelState)
	if err != nil {
		return fmt.Errorf("failed to update model state to %s: %w", newModelState, err)
	}

	trace.GetLogger(ctx).Infof("updated model %s state to %s based on revision states: %v",
		modelID, newModelState, revisionStates)

	return nil
}

// validateShareScopeRules 验证分享范围规则
// 规则：
// 1. 源空间和目标空间不能相同
// 2. 只能往更大的范围分享（平台 > 组织 > 项目）
// 3. 平台共享模型不能分享
// 4. 组织共享模型不能往项目层级分享
func (b *modelRevisionBusiness) validateShareScopeRules(
	sourceModel *domain.ModelEntity,
	targetShareScope string,
	targetScopeID *string,
) error {
	// 确定源模型的分享范围
	sourceScope := b.determineSourceModelScope(sourceModel)

	// 确定目标分享范围
	targetScope := b.determineTargetShareScope(targetShareScope)

	// 规则1: 源空间和目标空间不能相同
	if b.isSameScope(sourceModel, targetShareScope, targetScopeID) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionShareScopeInvalid,
			"cannot share to the same scope: source and target scopes are identical",
		)
	}

	// 规则2: 平台级别模型不能分享
	if sourceScope == types.PlatformLevel {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionShareNotAllowed,
			"platform level models cannot be shared",
		)
	}

	// 规则3: 任何模型不能分享到用户级别
	if targetScope == types.UserLevel {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionShareNotAllowed,
			"models cannot be shared to user level",
		)
	}

	// 规则4: 只能往平级或更大范围分享，如果平级则目标区域ID不能与原模型ID相同
	if !b.isValidShareDirection(sourceScope, targetScope, sourceModel, targetScopeID) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionShareDirectionInvalid,
			"invalid share direction: cannot share from %s to %s. Only sharing to same or larger scopes is allowed, and target scope ID must be different from source",
			sourceScope,
			targetScope,
		)
	}

	return nil
}

// determineSourceModelScope 确定源模型的分享范围
func (b *modelRevisionBusiness) determineSourceModelScope(sourceModel *domain.ModelEntity) string {
	// 根据OwnerType和ID字段确定源模型的分享范围
	switch sourceModel.OwnerType {
	case int32(types.OwnerTypePlatform):
		return types.PlatformLevel // 平台级别对应公开分享
	case int32(types.OwnerTypeOrganization):
		return types.OrganizationLevel
	case int32(types.OwnerTypeProject):
		return types.ProjectLevel
	case int32(types.OwnerTypeUser):
		return types.UserLevel
	default:
		return types.UnknownLevel
	}
}

// determineTargetShareScope 确定目标分享范围
func (b *modelRevisionBusiness) determineTargetShareScope(shareScope string) string {
	switch shareScope {
	case types.PlatformLevel:
		return types.PlatformLevel
	case types.OrganizationLevel:
		return types.OrganizationLevel
	case types.ProjectLevel:
		return types.ProjectLevel
	default:
		return types.UnknownLevel
	}
}

// isValidShareDirection 验证分享方向是否有效
// 有效的分享方向：user -> project -> organization -> platform
// 可以往平级或更大范围分享，但不能往更小范围分享
// 如果平级，目标区域ID不能与原模型的ID相同
// 注意：平台级模型不能被共享，用户级不会作为目标
func (b *modelRevisionBusiness) isValidShareDirection(
	sourceScope, targetScope string,
	sourceModel *domain.ModelEntity,
	targetScopeID *string,
) bool {
	// 定义分享范围层级（数字越大，范围越大）
	// 用户级别只能作为源，不能作为目标
	scopeLevels := map[string]int{
		types.UserLevel:         1,
		types.ProjectLevel:      2,
		types.OrganizationLevel: 3,
		types.PlatformLevel:     4,
	}

	sourceLevel, sourceExists := scopeLevels[sourceScope]
	targetLevel, targetExists := scopeLevels[targetScope]

	// 如果范围未知，不允许分享
	if !sourceExists || !targetExists {
		return false
	}

	// 如果是平级分享，检查目标区域ID是否与原模型ID不同
	if targetLevel == sourceLevel {
		if targetLevel == 1 || sourceLevel == 4 {
			return false
		}
		return b.isDifferentScopeID(sourceModel, targetScope, targetScopeID)
	}

	// 否则，目标范围必须大于源范围
	return targetLevel > sourceLevel
}

// isDifferentScopeID 检查目标区域ID是否与原模型ID不同
// 用于平级分享时的ID比较
func (b *modelRevisionBusiness) isDifferentScopeID(
	sourceModel *domain.ModelEntity,
	targetScope string,
	targetScopeID *string,
) bool {
	if targetScopeID == nil {
		return true // 如果没有目标ID，认为不同
	}

	targetID, parseErr := types.ParseUUID(*targetScopeID)
	if parseErr != nil {
		return true // 如果解析失败，认为不同
	}

	// 根据源模型类型和目标分享范围进行比较
	switch targetScope {
	case types.ProjectLevel:
		// 项目级分享：比较项目ID
		if sourceModel.ProjectID != nil {
			return *sourceModel.ProjectID != targetID
		}
		return true // 源模型没有项目ID，认为不同

	case types.OrganizationLevel:
		// 组织级分享：比较组织ID
		if sourceModel.OrganizationID != nil {
			return *sourceModel.OrganizationID != targetID
		}
		return true // 源模型没有组织ID，认为不同

	default:
		return true // 未知范围，认为不同
	}
}

// isSameScope 判断源模型和目标分享范围是否相同
// 通过比较具体的组织ID、项目ID来判断，而不是仅仅比较分享级别
func (b *modelRevisionBusiness) isSameScope(
	sourceModel *domain.ModelEntity,
	targetShareScope string,
	targetScopeID *string,
) bool {
	// 如果目标分享范围是公开分享，源模型也必须是平台级别
	if targetShareScope == types.PlatformLevel {
		return sourceModel.OwnerType == int32(types.OwnerTypePlatform)
	}

	// 如果目标分享范围是组织级别
	if targetShareScope == types.OrganizationLevel {
		// 源模型必须是组织级别，且组织ID相同
		if sourceModel.OwnerType != int32(types.OwnerTypeOrganization) {
			return false
		}
		if targetScopeID == nil || sourceModel.OrganizationID == nil {
			return false
		}
		return sourceModel.OrganizationID.String() == *targetScopeID
	}

	// 如果目标分享范围是项目级别
	if targetShareScope == types.ProjectLevel {
		// 源模型必须是项目级别，且项目ID相同
		if sourceModel.OwnerType != int32(types.OwnerTypeProject) {
			return false
		}
		if targetScopeID == nil || sourceModel.ProjectID == nil {
			return false
		}
		return sourceModel.ProjectID.String() == *targetScopeID
	}

	return false
}

// ImportMethodResult 导入方法处理结果，包含实际使用的存储大小和工单ID
type ImportMethodResult struct {
	ActualSize int64  // 实际使用的存储大小（字节）
	TicketID   string // 工单ID（仅ManualUpload时返回）
}

// callWorkerOrTicketSystem 调用 worker 或工单系统启动导入任务
// 用于事务3中统一处理 worker 和工单系统的调用
//
// 参数:
//   - ctx: 上下文
//   - header: 请求头信息
//   - req: 创建版本请求
//   - modelID: 模型ID
//   - revisionID: 版本ID
//   - modelSize: 模型大小
//   - modelEntity: 模型实体
//   - sourceFileStoragePath: source 的文件存储路径（相对路径）
//
// 返回:
//   - *ImportMethodResult: 导入方法处理结果
//   - error: 处理失败时的错误信息
//
//nolint:gocyclo,funlen // 复杂度16，函数长度135行，但逻辑清晰：按导入方式分支调用不同服务，拆分会降低可读性和统一错误处理
func (b *modelRevisionBusiness) callWorkerOrTicketSystem(
	ctx context.Context,
	header *common.Header,
	req *api.CreateModelRevisionRequest,
	modelID, revisionID types.UUID,
	modelSize int64,
	modelEntity *domain.ModelEntity,
	sourceFileStoragePath string,
) (*ImportMethodResult, error) {
	logger := trace.GetLogger(ctx)

	switch req.Revision.ImportMethod {
	case types.ImportMethodDownload:
		// 调用 worker 启动下载任务
		if modelEntity.SourceWebsite == nil || *modelEntity.SourceWebsite == "" ||
			modelEntity.SourceModelID == nil || *modelEntity.SourceModelID == "" {
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"source_website and source_model_id are required for download method",
			)
		}

		sourceVersion := ""
		if req.Revision.SourceVersion != nil {
			sourceVersion = *req.Revision.SourceVersion
		}
		sourceInfo := map[string]interface{}{
			"source_website":  *modelEntity.SourceWebsite,
			"source_model_id": *modelEntity.SourceModelID,
			"source_version":  sourceVersion,
		}

		serviceHeader := createServiceHeaderForWorker(header)
		err := b.workerClient.DownloadModel(
			ctx,
			serviceHeader,
			&modelID,
			&revisionID,
			sourceInfo,
		)
		if err != nil {
			logger.Errorf("Failed to call worker DownloadModel: revisionID=%s, error=%v",
				revisionID.String(), err)
			return nil, err
		}

		logger.Infof("Worker DownloadModel called successfully: revisionID=%s", revisionID.String())
		return &ImportMethodResult{ActualSize: modelSize}, nil

	case types.ImportMethodManualUpload:
		// 调用工单系统创建工单
		if b.ticketClient == nil {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionCreateFailed,
				"ticket client is not configured, cannot create import ticket",
			)
		}

		// 构造工单标题和描述
		// 标题格式: 模型导入工单-{模型名称}-{版本名称}-{日期}
		revisionName := ""
		if req != nil && req.Revision != nil {
			revisionName = req.Revision.Name
		}
		title := GenerateModelImportTicketTitle(modelEntity.Name, revisionName)

		// 处理UploadModelID，可能为nil
		uploadModelID := ""
		if req.Revision.UploadModelID != nil {
			uploadModelID = *req.Revision.UploadModelID
		}

		description := fmt.Sprintf("模型ID: %s\n版本ID: %s\n预估大小: %d bytes (%.2f MB)\n上传模型ID: %s",
			modelID.String(), revisionID.String(), modelSize, float64(modelSize)/(1024*1024), uploadModelID)
		comment := "通过手动上传方式创建模型版本"

		// 构造文件路径：使用 source 的 FileStoragePath（相对路径），转换为协议路径
		// FileStoragePath 是实际存储文件的路径（相对路径），必须存在，否则报错
		if sourceFileStoragePath == "" {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionCreateFailed,
				"source FileStoragePath is required for manual upload, but not found: revisionID=%s",
				revisionID.String(),
			)
		}

		// worker 返回的 FileStoragePath 是绝对路径，需要解析为相对路径
		relativePath := sourceFileStoragePath
		if strings.HasPrefix(sourceFileStoragePath, "/") ||
			strings.Contains(sourceFileStoragePath, types.GetAssetsMountPoint()) {
			parsedPath, parseErr := mapper.ParsePathFromAPI(sourceFileStoragePath, mapper.ModelPathTypeStorage)
			if parseErr == nil {
				relativePath = parsedPath
				logger.Debugf(
					"Parsed absolute path to relative path: absolutePath=%s, relativePath=%s",
					sourceFileStoragePath,
					relativePath,
				)
			} else {
				logger.Warnf(
					"Failed to parse FileStoragePath as absolute path, using as-is: path=%s, error=%v",
					sourceFileStoragePath,
					parseErr,
				)
			}
		}

		// 使用相对路径转换为协议路径（包含 hostpath 头）
		filePath := mapper.FormatProtocolPathForAPI(relativePath, mapper.ModelPathTypeStorage)
		logger.Debugf(
			"Using source FileStoragePath for ticket: originalPath=%s, relativePath=%s, protocolPath=%s",
			sourceFileStoragePath,
			relativePath,
			filePath,
		)

		// 创建模型导入工单
		ticketID, err := b.ticketClient.CreateModelImportTicket(
			ctx,
			header,
			modelID,
			revisionID,
			filePath,
			modelSize,
			title,
			description,
			comment,
		)
		if err != nil {
			logger.Errorf("Failed to create model import ticket: revisionID=%s, error=%v",
				revisionID.String(), err)
			return nil, err
		}

		logger.Infof("Model import ticket created successfully: revisionID=%s, ticketID=%s",
			revisionID.String(), ticketID)
		return &ImportMethodResult{ActualSize: modelSize, TicketID: ticketID}, nil

	case types.ImportMethodSaveAs:
		// 调用 worker 启动复制任务
		// 这里不再重复校验和解析路径，复用前面 ImportMethodSaveAs 分支中已经解析和验证过的 SaveAsStoragePath
		// 只需要再次将保存的相对路径传入 CopyModel 即可
		// targetPath 由 worker 服务根据 revisionID 自动计算，无需传入
		relativeSaveAsPath, parseErr := mapper.ParsePathFromAPI(
			req.Revision.SaveAsStoragePath,
			mapper.ModelPathTypeSaveAs,
		)
		if parseErr != nil {
			logger.Errorf("Failed to parse save-as storage path for CopyModel: revisionID=%s, path=%s, error=%v",
				revisionID.String(), req.Revision.SaveAsStoragePath, parseErr)
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"invalid saveas_storage_path format when starting save-as copy task: %v",
				parseErr,
			)
		}

		// targetPath由worker服务根据revisionID自动计算，无需传入
		serviceHeader := createServiceHeaderForWorker(header)
		err := b.workerClient.CopyModel(
			ctx,
			serviceHeader,
			&modelID,
			&revisionID,
			relativeSaveAsPath,
		)
		if err != nil {
			logger.Errorf("Failed to call worker CopyModel: revisionID=%s, error=%v",
				revisionID.String(), err)
			return nil, err
		}

		logger.Infof("Worker CopyModel called successfully: revisionID=%s", revisionID.String())
		return &ImportMethodResult{ActualSize: modelSize}, nil

	case types.ImportMethodShare:
		// 调用 worker 启动分享任务
		// 从 ExtraInfo 中获取源版本的 SourceID（在 createModelRevision 中已设置）
		sourceIDStr, ok := req.Revision.ExtraInfo["source_id"].(string)
		if !ok || sourceIDStr == "" {
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"source_id is required in extra_info for share method (should be set in createModelRevision)",
			)
		}
		sourceID, parseSourceIDErr := types.ParseUUID(sourceIDStr)
		if parseSourceIDErr != nil {
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"invalid source_id format: %v",
				parseSourceIDErr,
			)
		}

		// 调用 worker 的 ShareModel 方法，传入源版本的 SourceID
		// 注意：worker 接口参数名是 sourceRevisionID，但实际传入的是 sourceID
		// 这是为了保持接口一致性，worker 内部会使用这个 ID 作为 source ID
		serviceHeader := createServiceHeaderForWorker(header)
		err := b.workerClient.ShareModel(
			ctx,
			serviceHeader,
			&modelID,
			&revisionID,
			&sourceID, // 传入源版本的 SourceID
		)
		if err != nil {
			logger.Errorf("Failed to call worker ShareModel: revisionID=%s, sourceID=%s, error=%v",
				revisionID.String(), sourceIDStr, err)
			return nil, err
		}

		logger.Infof("Worker ShareModel called successfully: revisionID=%s, sourceID=%s",
			revisionID.String(), sourceIDStr)
		return &ImportMethodResult{ActualSize: modelSize}, nil

	default:
		return nil, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"unsupported import method: %v",
			req.Revision.ImportMethod,
		)
	}
}

// ============================================================================
// 状态更新辅助函数
// ============================================================================

// updateRevisionStateInTx 在指定事务中更新版本状态和模型状态
// 这是内部辅助函数，用于在已有事务中更新状态
//
// 状态保护机制：
// - 如果要更新为 IMPORTING，但当前状态已经是终态，则跳过更新
// - 对于 download 场景：排除 AVAILABLE、UNAVAILABLE、DELETING（不允许从 UNAVAILABLE 变为 IMPORTING）
// - 对于 redownload 场景：排除 AVAILABLE、DELETING（允许从 UNAVAILABLE 变为 IMPORTING）
// - 这避免了 worker 快速完成时将终态覆盖为 IMPORTING 的竞态条件
//
// UpdateRevisionStateInTx 更新 revision 状态（公开方法，供 failover 使用）
//
//nolint:nestif,funlen // 逻辑清晰：按状态分支调用不同逻辑，拆分会降低可读性和统一错误处理
func (b *modelRevisionBusiness) UpdateRevisionStateInTx(
	ctx context.Context,
	tx *gorm.DB,
	revisionID types.UUID,
	newState types.RevisionState,
	modelID types.UUID,
	allowFromUnavailable bool, // true 表示 redownload 场景，允许从 UNAVAILABLE 变为 IMPORTING
) error {
	logger := trace.GetLogger(ctx)

	// 0. 状态保护检查：如果要更新为 IMPORTING，使用原子性条件更新（乐观锁）
	// 根据场景决定排除的状态列表
	if newState == types.RevisionStateImporting {
		var excludeStates []types.RevisionState
		if allowFromUnavailable {
			// Redownload 场景：允许从 UNAVAILABLE 变为 IMPORTING
			// 只排除 AVAILABLE 和 DELETING
			excludeStates = []types.RevisionState{
				types.RevisionStateAvailable,
				types.RevisionStateDeleting,
			}
			logger.Debugf(
				"Redownload scenario: allowing update from UNAVAILABLE to IMPORTING, excluding states: AVAILABLE, DELETING",
			)
		} else {
			// Download 场景：不允许从 UNAVAILABLE 变为 IMPORTING
			// 排除 AVAILABLE、UNAVAILABLE、DELETING
			excludeStates = []types.RevisionState{
				types.RevisionStateAvailable,
				types.RevisionStateUnavailable,
				types.RevisionStateDeleting,
			}
			logger.Debugf("Download scenario: not allowing update from UNAVAILABLE to IMPORTING, excluding states: AVAILABLE, UNAVAILABLE, DELETING")
		}

		updated, updateErr := b.revisionRepo.UpdateRevisionStateIfNotIn(ctx, tx, revisionID, newState, excludeStates)
		if updateErr != nil {
			logger.Errorf(
				"Failed to update revision state with terminal state protection: revisionID=%s, newState=%s, allowFromUnavailable=%v, error=%v",
				revisionID.String(),
				newState,
				allowFromUnavailable,
				updateErr,
			)
			return fmt.Errorf("failed to update revision state to %s: %w", newState, updateErr)
		}

		if !updated {
			// 更新失败（RowsAffected == 0），说明当前状态在排除列表中，跳过更新
			excludeStateNames := make([]string, len(excludeStates))
			for i, state := range excludeStates {
				excludeStateNames[i] = string(state)
			}
			logger.Infof(
				"Skipping state update: revisionID=%s, attemptedNewState=IMPORTING, allowFromUnavailable=%v. Revision is already in excluded state (%v).",
				revisionID.String(),
				allowFromUnavailable,
				excludeStateNames,
			)
			// 如果 revision 状态更新被跳过，模型状态更新也应该被跳过
			// 因为 worker 或其他进程在更新 revision 状态为终态时，一定会同时更新模型状态
			// 再次更新模型状态是多余的，且可能造成不必要的数据库操作
			logger.Infof(
				"Skipping model state update: modelID=%s. Model state has already been updated by worker or other process when revision state was set to excluded state.",
				modelID.String(),
			)
			return nil
		}
		// 更新成功，继续执行后续的模型状态更新逻辑
		logger.Infof(
			"Updated revision state: revisionID=%s, newState=%s, allowFromUnavailable=%v (using atomic conditional update)",
			revisionID.String(),
			newState,
			allowFromUnavailable,
		)
	} else {
		// 更新为其他状态，先获取当前状态并验证状态转换是否合法
		currentRevision, getErr := b.revisionRepo.GetModelRevisionByID(ctx, tx, &revisionID)
		if getErr != nil {
			if stderrors.Is(getErr, domain.ErrEntityNotFound) {
				logger.Warnf("Revision not found when updating state: revisionID=%s, newState=%s",
					revisionID.String(), newState)
				return fmt.Errorf("revision not found: %s", revisionID.String())
			}
			logger.Errorf("Failed to get current revision state: revisionID=%s, error=%v",
				revisionID.String(), getErr)
			return fmt.Errorf("failed to get current revision state: %w", getErr)
		}

		currentState := types.RevisionState(currentRevision.State)

		// 如果状态相同，允许（幂等操作），跳过更新但继续更新模型状态
		if currentState == newState {
			logger.Debugf("Revision state is already %s, skipping update (idempotent): revisionID=%s",
				newState, revisionID.String())
			// 即使状态相同，也需要更新模型状态（因为可能有其他 revision 状态变化）
			// 继续执行后续的模型状态更新逻辑
		} else {
			// 验证状态转换是否合法
			if err := domain.ValidateRevisionStateTransition(currentState, newState); err != nil {
				// 获取允许的转换列表，用于提供更详细的错误信息
				allowedTransitions, getAllowedErr := domain.GetDefaultStateMachine().GetAllowedTransitions(currentState)
				if getAllowedErr == nil && len(allowedTransitions) > 0 {
					allowedStatesStr := make([]string, len(allowedTransitions))
					for i, state := range allowedTransitions {
						allowedStatesStr[i] = string(state)
					}
					logger.Errorf(
						"Invalid state transition: revisionID=%s, from=%s, to=%s, error=%v (allowed transitions from %s: %v)",
						revisionID.String(), currentState, newState, err, currentState, allowedStatesStr,
					)
					return fmt.Errorf(
						"invalid state transition from %s to %s: %w (allowed transitions from %s: %v)",
						currentState, newState, err, currentState, allowedStatesStr,
					)
				}
				logger.Errorf(
					"Invalid state transition: revisionID=%s, from=%s, to=%s, error=%v",
					revisionID.String(), currentState, newState, err,
				)
				return fmt.Errorf("invalid state transition from %s to %s: %w", currentState, newState, err)
			}

			logger.Debugf("State transition validated: revisionID=%s, from=%s, to=%s",
				revisionID.String(), currentState, newState)

			// 更新为其他状态，使用常规更新方法
			if updateStateErr := b.revisionRepo.UpdateRevisionState(
				ctx,
				tx,
				revisionID,
				newState,
			); updateStateErr != nil {
				logger.Errorf("Failed to update revision state: revisionID=%s, newState=%s, error=%v",
					revisionID.String(), newState, updateStateErr)
				return fmt.Errorf("failed to update revision state to %s: %w", newState, updateStateErr)
			}
			logger.Infof("Updated revision state: revisionID=%s, from=%s, to=%s",
				revisionID.String(), currentState, newState)
		}
	}

	// 2. 更新模型状态（基于所有版本状态）
	if updateModelStateErr := b.UpdateModelStateBasedOnRevisions(ctx, tx, modelID); updateModelStateErr != nil {
		logger.Warnf("Failed to update model state after revision state update: modelID=%s, error=%v",
			modelID.String(), updateModelStateErr)
		// 不中断流程，模型状态更新失败不应该影响版本状态更新
		// 但记录警告日志，便于后续排查
	}

	return nil
}

// ============================================================================
// 配额管理辅助函数
// ============================================================================

// DeductQuotaForRevision 为版本扣除存储配额（公开方法，供 failover 使用）
// 这是一个辅助函数，用于简化配额扣除的重复逻辑
//
// 参数:
//   - ctx: 上下文
//   - revisionID: 版本ID
//   - size: 要扣除的存储大小
//   - modelEntity: 模型实体（必须提供）
//   - force: 是否强制扣除（可选参数，默认为 false）
//   - true: 强制扣除，允许超额使用，用于修正行为（如 CompleteUpload）
//   - false: 如果配额不足则拒绝扣减（默认行为，向后兼容）
//
// 返回:
//   - error: 扣除失败时的错误信息
func (b *modelRevisionBusiness) DeductQuotaForRevision(
	ctx context.Context,
	revisionID types.UUID,
	size int64,
	modelEntity *domain.ModelEntity,
	force ...bool,
) error {
	// 默认 force=false，保持向后兼容
	forceValue := false
	if len(force) > 0 {
		forceValue = force[0]
	}
	// 验证模型实体必须提供
	if modelEntity == nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"model entity is required for quota deduction",
		)
	}

	// 根据模型实体确定配额管理的拥有者信息
	trace.GetLogger(ctx).Infof("Getting quota owner info for model: ID=%s, OwnerType=%d, OwnerID=%v, ProjectID=%v",
		modelEntity.ID.String(), modelEntity.OwnerType, modelEntity.OwnerID, modelEntity.ProjectID)

	ownerType, ownerID, projectID, err := getQuotaOwnerInfoFromModelEntity(modelEntity)
	if err != nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to get quota owner info: %v",
			err,
		)
	}

	trace.GetLogger(ctx).
		Infof("Quota owner info: ownerType=%v, ownerID=%s, projectID=%s", ownerType, ownerID, projectID)
	trace.GetLogger(ctx).
		Infof("Attempting to deduct storage quota: assetType=model, assetID=%s, size=%d bytes (%.2f MB), force=%v",
			revisionID.String(), size, float64(size)/(1024*1024), forceValue)

	success, err := b.quotaClient.DeductStorageQuota(
		ctx,
		ownerType,
		ownerID,
		projectID,
		"model",
		revisionID,
		size,
		forceValue, // 使用 force 参数（映射到 Enforce），默认为 false
	)
	if err != nil {
		// 检查是否是连接错误
		if errors.IsRPCError(err) && errors.IsError(err, codes.ConnectError) {
			return errors.NewRPCErrorf(
				codes.ConnectError,
				"failed to deduct storage quota (service unavailable): %v",
				err,
			)
		}
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to deduct storage quota: %v",
			err,
		)
	}
	if !success {
		return errors.NewRPCErrorf(
			codes.QuotaNotEnough,
			"insufficient storage quota for revision creation, required: %d bytes",
			size,
		)
	}

	trace.GetLogger(ctx).
		Infof("Successfully deducted storage quota for revision %s, size: %d bytes", revisionID.String(), size)
	return nil
}

// deductQuotaForAcceptRevision 扣减配额用于 AcceptRevision
func (b *modelRevisionBusiness) deductQuotaForAcceptRevision(
	ctx context.Context,
	revisionID types.UUID,
	quotaSize int64,
	ownerType types.OwnerType,
	ownerID string,
	projectID string,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof(
		"Preparing to deduct quota: revisionID=%s, size=%d bytes (%.2f MB), ownerType=%v, ownerID=%s, projectID=%s",
		revisionID.String(),
		quotaSize,
		float64(quotaSize)/(1024*1024),
		ownerType,
		ownerID,
		projectID,
	)

	success, err := b.quotaClient.DeductStorageQuota(
		ctx,
		ownerType,
		ownerID,
		projectID,
		"model",
		revisionID,
		quotaSize,
		false,
	)
	if err != nil {
		if errors.IsRPCError(err) {
			return err
		}
		return errors.NewRPCErrorf(codes.ConnectError, "failed to deduct storage quota: %v", err)
	}
	if !success {
		return errors.NewRPCErrorf(
			codes.QuotaNotEnough,
			"insufficient storage quota for revision %s, required: %d bytes (%.2f MB)",
			revisionID.String(), quotaSize, float64(quotaSize)/(1024*1024))
	}
	logger.Infof("Successfully deducted storage quota: revisionID=%s, size=%d bytes (%.2f MB)",
		revisionID.String(), quotaSize, float64(quotaSize)/(1024*1024))
	return nil
}

// updateRevisionStateInTransaction 在事务内更新 revision 状态并聚合更新 model 状态
// 返回更新后的 revision 实体
func (b *modelRevisionBusiness) updateRevisionStateInTransaction(
	ctx context.Context,
	tx *gorm.DB,
	revisionID types.UUID,
	targetState types.RevisionState,
) (*domain.ModelRevisionEntity, error) {
	// 1. 获取 revision 并加共享锁，验证状态
	currentRevisionEntity, err := b.revisionRepo.GetModelRevisionByIDForShare(ctx, tx, &revisionID)
	if err != nil {
		if stderrors.Is(err, domain.ErrEntityNotFound) {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionNotFound,
				"revision not found: %s",
				revisionID.String(),
			)
		}
		return nil, errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get revision for share: %v", err)
	}

	currentState := types.RevisionState(currentRevisionEntity.State)
	if currentState != types.RevisionStateImported {
		if currentState == types.RevisionStateAvailable {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionStateInvalid,
				"revision state is already AVAILABLE, this interface should not be called: revisionID=%s",
				revisionID.String(),
			)
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"revision state has changed from IMPORTED to %s, cannot proceed: revisionID=%s",
			currentState, revisionID.String(),
		)
	}

	// 2. 原子更新 revision 状态
	excludeStates := []types.RevisionState{
		types.RevisionStateAvailable,
		types.RevisionStateUnavailable,
		types.RevisionStateDeleting,
		types.RevisionStateAllocated,
		types.RevisionStateImporting,
		types.RevisionStateCreated,
	}
	updated, err := b.revisionRepo.UpdateRevisionStateIfNotIn(ctx, tx, revisionID, targetState, excludeStates)
	if err != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to update revision state atomically: %v",
			err,
		)
	}

	// 3. 如果更新失败，重新检查状态并返回错误
	if !updated {
		recheckEntity, recheckErr := b.revisionRepo.GetModelRevisionByID(ctx, tx, &revisionID)
		if recheckErr != nil {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to recheck revision state after atomic update failed: %v",
				recheckErr,
			)
		}
		recheckState := types.RevisionState(recheckEntity.State)
		if recheckState == types.RevisionStateAvailable {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionStateInvalid,
				"revision state was updated to AVAILABLE by another process: revisionID=%s",
				revisionID.String(),
			)
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"revision state was changed to %s by another process, cannot proceed: revisionID=%s",
			recheckState, revisionID.String(),
		)
	}

	// 4. 获取更新后的 revision 实体
	updatedEntity, err := b.revisionRepo.GetModelRevisionByID(ctx, tx, &revisionID)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get updated revision: %v", err)
	}

	// 5. 聚合更新 model 状态
	if err := b.UpdateModelStateBasedOnRevisions(ctx, tx, updatedEntity.ModelID); err != nil {
		return nil, err
	}

	return updatedEntity, nil
}

// AcceptRevision 验收通过 imported -> available（配额已在 CompleteUpload 时扣减）
// 流程：
// 1) 事务外查询 revision/model，获取配额拥有者信息与实际大小
// 2) 事务外扣减配额（基于实际大小），失败直接返回
// 3) 事务内校验状态与原子更新 revision 状态，并聚合更新 model 状态
// 注：配额扣减是对预估值的修正，不在事务失败时回滚配额
func (b *modelRevisionBusiness) AcceptRevision(
	ctx context.Context,
	revisionID types.UUID,
) (*api.AcceptRevisionResponse, error) {
	logger := trace.GetLogger(ctx)

	targetState := types.RevisionStateAvailable
	logger.Infof("AcceptRevision: revisionID=%s, targetState=%s", revisionID.String(), targetState)

	// ========== 事务内：查询基础信息、验证状态并更新 ==========
	var resp *api.AcceptRevisionResponse
	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 获取 revision 并验证状态为 IMPORTED
		revisionEntity, getRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, tx, &revisionID)
		if getRevisionErr != nil {
			if stderrors.Is(getRevisionErr, domain.ErrEntityNotFound) {
				return errors.NewRPCErrorf(
					codes.ModelRepoRevisionNotFound,
					"revision not found: %s",
					revisionID.String(),
				)
			}
			return errors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to get revision: %v",
				getRevisionErr,
			)
		}

		oldState := types.RevisionState(revisionEntity.State)
		if oldState != types.RevisionStateImported {
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionStateInvalid,
				"revision state must be IMPORTED to accept, current state: %s, revisionID=%s",
				oldState,
				revisionID.String(),
			)
		}

		// 2. 更新状态为 AVAILABLE
		if updateStateErr := b.UpdateRevisionStateInTx(
			ctx,
			tx,
			revisionID,
			targetState,
			revisionEntity.ModelID,
			false,
		); updateStateErr != nil {
			return updateStateErr
		}

		// 3. 构建响应（配额大小从 revision 的 total_size 获取，用于兼容性）
		quotaSize := revisionEntity.TotalSize

		resp = &api.AcceptRevisionResponse{
			RevisionID: revisionID.String(),
			ModelID:    revisionEntity.ModelID.String(),
			OldState:   string(oldState),
			NewState:   string(targetState),
			QuotaSize:  quotaSize, // 保留字段用于兼容性，实际配额已在 CompleteUpload 时扣减
		}
		return nil
	})

	if txErr != nil {
		logger.Errorf(
			"Failed to accept revision in transaction: revisionID=%s, error=%v",
			revisionID.String(),
			txErr,
		)
		return nil, txErr
	}
	return resp, nil
}

// ReleaseQuotaForRevision 为版本释放存储配额（公开方法，供 failover 使用）
// 这是一个辅助函数，用于简化配额释放的重复逻辑
//
// 参数:
//   - ctx: 上下文
//   - revisionID: 版本ID
//   - modelEntity: 模型实体（必须提供）
//
// 返回:
//   - error: 释放失败时的错误信息
func (b *modelRevisionBusiness) ReleaseQuotaForRevision(
	ctx context.Context,
	revisionID types.UUID,
	modelEntity *domain.ModelEntity,
) error {
	// 验证模型实体必须提供
	if modelEntity == nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"model entity is required for quota release",
		)
	}

	// 根据模型实体确定配额管理的拥有者信息
	ownerType, ownerID, projectID, err := getQuotaOwnerInfoFromModelEntity(modelEntity)
	if err != nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to get quota owner info: %v",
			err,
		)
	}

	err = b.quotaClient.ReleaseStorageQuota(ctx, ownerType, ownerID, projectID, "model", revisionID)
	if err != nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to release storage quota: %v",
			err,
		)
	}

	trace.GetLogger(ctx).Infof("Successfully released storage quota for revision %s", revisionID.String())
	return nil
}
