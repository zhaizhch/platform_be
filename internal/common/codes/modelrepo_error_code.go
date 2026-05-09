package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

/* modelrepo related error codes */
/*
 * 注意：通用错误复用现有错误码，避免重复定义
 * - 参数验证失败：使用 codes.InvalidArguments
 * - 数据库错误：使用 codes.DBConnectionFailed 或 codes.UnknownInternalError
 * - 权限相关：使用 codes.PermissionDenied, codes.Unauthenticated
 * - 组织/项目不存在：使用 codes.OrganizationNotExist, codes.ProjectNotExist, codes.MissProjectOrOrganizationID
 * - 认证相关：使用 iam_error_code.go 中的相关错误码
 */

var (
	// ========================================
	// Model 实体相关错误码 (130100-130119)
	// ========================================

	// ModelRepoModelNotFound model not found error
	ModelRepoModelNotFound = Factory.RegisterCode(
		"130100", "ModelRepoModelNotFound", codes.NotFound, http.StatusNotFound)

	// ModelRepoModelNotAvailable model is not available
	ModelRepoModelNotAvailable = Factory.RegisterCode(
		"130101", "ModelRepoModelNotAvailable", codes.FailedPrecondition, http.StatusPreconditionFailed)

	// ModelRepoModelInUse model is in use error
	// 当模型正在被训练或推理任务使用时返回
	ModelRepoModelInUse = Factory.RegisterCode(
		"130102", "ModelRepoModelInUse", codes.FailedPrecondition, http.StatusPreconditionFailed)

	// ModelRepoModelStateInvalid model state invalid error
	// 当模型状态转换不符合规则时返回
	ModelRepoModelStateInvalid = Factory.RegisterCode(
		"130103", "ModelRepoModelStateInvalid", codes.InvalidArgument, http.StatusBadRequest)

	// ModelRepoModelCreateFailed model create failed error
	// 当模型创建失败时返回
	ModelRepoModelCreateFailed = Factory.RegisterCode(
		"130104", "ModelRepoModelCreateFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoModelUpdateFailed model update failed error
	// 当模型更新失败时返回
	ModelRepoModelUpdateFailed = Factory.RegisterCode(
		"130105", "ModelRepoModelUpdateFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoModelListFailed model list failed error
	// 当模型列表查询失败时返回
	ModelRepoModelListFailed = Factory.RegisterCode(
		"130106", "ModelRepoModelListFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoModelDeleteFailed model delete failed error
	// 当模型删除失败时返回
	ModelRepoModelDeleteFailed = Factory.RegisterCode(
		"130107", "ModelRepoModelDeleteFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoModelShareFailed model share failed error
	// 当模型分享失败时返回
	ModelRepoModelShareFailed = Factory.RegisterCode(
		"130108", "ModelRepoModelShareFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoModelGetFailed model get failed error
	// 当模型详情获取失败时返回
	ModelRepoModelGetFailed = Factory.RegisterCode(
		"130109", "ModelRepoModelGetFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoModelNameAlreadyExists model name already exists error
	// 当模型名称已存在时返回
	ModelRepoModelNameAlreadyExists = Factory.RegisterCode(
		"130110", "ModelRepoModelNameAlreadyExists", codes.AlreadyExists, http.StatusConflict)

	// ModelRepoTopRecommendGuardConflict 违反「至少保留 1 个首推模型」约束
	ModelRepoTopRecommendGuardConflict = Factory.RegisterCode(
		"130111", "ModelRepoTopRecommendGuardConflict", codes.FailedPrecondition, http.StatusConflict)

	// ========================================
	// ModelRevision 实体相关错误码 (130120-130139)
	// ========================================

	// ModelRepoRevisionNotFound revision not found error
	ModelRepoRevisionNotFound = Factory.RegisterCode(
		"130120", "ModelRepoRevisionNotFound", codes.NotFound, http.StatusNotFound)

	// ModelRepoRevisionStateInvalid revision state invalid error
	// 当版本状态转换不符合规则时返回
	ModelRepoRevisionStateInvalid = Factory.RegisterCode(
		"130121", "ModelRepoRevisionStateInvalid", codes.FailedPrecondition, http.StatusPreconditionFailed)

	// ModelRepoRevisionInUse revision is in use error
	// 当版本正在被训练或推理任务使用时返回
	ModelRepoRevisionInUse = Factory.RegisterCode(
		"130122", "ModelRepoRevisionInUse", codes.FailedPrecondition, http.StatusPreconditionFailed)

	// ModelRepoRevisionGetFailed revision get failed error
	// 当版本获取失败时返回
	ModelRepoRevisionGetFailed = Factory.RegisterCode(
		"130123", "ModelRepoRevisionGetFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionDownloadFailed revision download failed error
	// 当版本文件下载过程中发生错误时返回
	ModelRepoRevisionDownloadFailed = Factory.RegisterCode(
		"130124", "ModelRepoRevisionDownloadFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionDownloadProgressFailed revision download progress failed error
	// 当获取版本下载进度失败时返回
	ModelRepoRevisionDownloadProgressFailed = Factory.RegisterCode(
		"130134", "ModelRepoRevisionDownloadProgressFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionSaveAsFailed revision save as failed error
	// 当版本另存为操作失败时返回
	ModelRepoRevisionSaveAsFailed = Factory.RegisterCode(
		"130126", "ModelRepoRevisionSaveAsFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionManualUploadFailed revision manual upload failed error
	// 当版本手动复制操作失败时返回
	ModelRepoRevisionManualUploadFailed = Factory.RegisterCode(
		"130126", "ModelRepoRevisionManualUploadFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionUploadFailed revision upload failed error (for complete upload and remanual upload)
	// 当版本上传完成或重新上传操作失败时返回
	ModelRepoRevisionUploadFailed = Factory.RegisterCode(
		"130133", "ModelRepoRevisionUploadFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionCreateFailed revision create failed error
	// 当版本创建失败时返回
	ModelRepoRevisionCreateFailed = Factory.RegisterCode(
		"130127", "ModelRepoRevisionCreateFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionUpdateFailed revision update failed error
	// 当版本更新失败时返回
	ModelRepoRevisionUpdateFailed = Factory.RegisterCode(
		"130128", "ModelRepoRevisionUpdateFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionListFailed revision list failed error
	// 当版本列表查询失败时返回
	ModelRepoRevisionListFailed = Factory.RegisterCode(
		"130129", "ModelRepoRevisionListFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionDeleteFailed revision delete failed error
	// 当版本文件删除过程中发生错误时返回
	ModelRepoRevisionDeleteFailed = Factory.RegisterCode(
		"130130", "ModelRepoRevisionDeleteFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionShareFailed revision share failed error
	// 当版本分享失败时返回
	ModelRepoRevisionShareFailed = Factory.RegisterCode(
		"130131", "ModelRepoRevisionShareFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionNameAlreadyExists revision name already exists error
	// 当版本名称在模型中已存在时返回
	ModelRepoRevisionNameAlreadyExists = Factory.RegisterCode(
		"130132", "ModelRepoRevisionNameAlreadyExists", codes.AlreadyExists, http.StatusConflict)

	// ModelRepoRevisionShareScopeInvalid revision share scope invalid error
	// 当模型版本分享范围不符合规则时返回
	ModelRepoRevisionShareScopeInvalid = Factory.RegisterCode(
		"130111", "ModelRepoRevisionShareScopeInvalid", codes.FailedPrecondition, http.StatusPreconditionFailed)

	// ModelRepoRevisionShareDirectionInvalid revision share direction invalid error
	// 当模型版本分享方向不符合规则时返回（如从组织分享到项目）
	ModelRepoRevisionShareDirectionInvalid = Factory.RegisterCode(
		"130112", "ModelRepoRevisionShareDirectionInvalid", codes.FailedPrecondition, http.StatusPreconditionFailed)

	// ModelRepoRevisionShareNotAllowed revision share not allowed error
	// 当模型版本不允许分享时返回（如平台级模型不能分享）
	ModelRepoRevisionShareNotAllowed = Factory.RegisterCode(
		"130113", "ModelRepoRevisionShareNotAllowed", codes.FailedPrecondition, http.StatusPreconditionFailed)

	// ========================================
	// ModelRevisionSource 实体相关错误码 (130140-130159)
	// ========================================

	// ModelRepoRevisionSourceNotFound revision source not found error
	// 当版本源不存在时返回
	ModelRepoRevisionSourceNotFound = Factory.RegisterCode(
		"130140", "ModelRepoRevisionSourceNotFound", codes.NotFound, http.StatusNotFound)

	// ModelRepoRevisionSourceNotAvailable revision source is not available
	// 当版本源不可用时返回
	ModelRepoRevisionSourceNotAvailable = Factory.RegisterCode(
		"130141", "ModelRepoRevisionSourceNotAvailable", codes.FailedPrecondition, http.StatusPreconditionFailed)

	// ModelRepoRevisionSourceStateInvalid revision source state invalid error
	// 当版本源状态转换不符合规则时返回
	ModelRepoRevisionSourceStateInvalid = Factory.RegisterCode(
		"130142", "ModelRepoRevisionSourceStateInvalid", codes.FailedPrecondition, http.StatusPreconditionFailed)

	// ModelRepoRevisionSourceInUse revision source is in use error
	// 当版本源正在被使用时返回
	ModelRepoRevisionSourceInUse = Factory.RegisterCode(
		"130143", "ModelRepoRevisionSourceInUse", codes.FailedPrecondition, http.StatusPreconditionFailed)

	// ModelRepoRevisionSourceCreateFailed revision source create failed error
	// 当版本源创建失败时返回
	ModelRepoRevisionSourceCreateFailed = Factory.RegisterCode(
		"130144", "ModelRepoRevisionSourceCreateFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionSourceUpdateFailed revision source update failed error
	// 当版本源更新失败时返回
	ModelRepoRevisionSourceUpdateFailed = Factory.RegisterCode(
		"130145", "ModelRepoRevisionSourceUpdateFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionSourceListFailed revision source list failed error
	// 当版本源列表查询失败时返回
	ModelRepoRevisionSourceListFailed = Factory.RegisterCode(
		"130146", "ModelRepoRevisionSourceListFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionSourceDeleteFailed revision source delete failed error
	// 当版本源删除失败时返回
	ModelRepoRevisionSourceDeleteFailed = Factory.RegisterCode(
		"130147", "ModelRepoRevisionSourceDeleteFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionSourceGetFailed revision source get failed error
	// 当版本源详情获取失败时返回
	ModelRepoRevisionSourceGetFailed = Factory.RegisterCode(
		"130148", "ModelRepoRevisionSourceGetFailed", codes.Internal, http.StatusInternalServerError)

	// ========================================
	// ModelRevisionJob 实体相关错误码 (130160-130179)
	// ========================================

	// ModelRepoRevisionJobNotFound revision job not found error
	// 当版本任务不存在时返回
	ModelRepoRevisionJobNotFound = Factory.RegisterCode(
		"130160", "ModelRepoRevisionJobNotFound", codes.NotFound, http.StatusNotFound)

	// ModelRepoRevisionJobNotAvailable revision job is not available
	// 当版本任务不可用时返回
	ModelRepoRevisionJobNotAvailable = Factory.RegisterCode(
		"130161", "ModelRepoRevisionJobNotAvailable", codes.FailedPrecondition, http.StatusPreconditionFailed)

	// ModelRepoRevisionJobStateInvalid revision job state invalid error
	// 当版本任务状态转换不符合规则时返回
	ModelRepoRevisionJobStateInvalid = Factory.RegisterCode(
		"130162", "ModelRepoRevisionJobStateInvalid", codes.FailedPrecondition, http.StatusPreconditionFailed)

	// ModelRepoRevisionJobCreateFailed revision job create failed error
	// 当版本任务创建失败时返回
	ModelRepoRevisionJobCreateFailed = Factory.RegisterCode(
		"130163", "ModelRepoRevisionJobCreateFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionJobUpdateFailed revision job update failed error
	// 当版本任务更新失败时返回
	ModelRepoRevisionJobUpdateFailed = Factory.RegisterCode(
		"130164", "ModelRepoRevisionJobUpdateFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionJobListFailed revision job list failed error
	// 当版本任务列表查询失败时返回
	ModelRepoRevisionJobListFailed = Factory.RegisterCode(
		"130165", "ModelRepoRevisionJobListFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionJobDeleteFailed revision job delete failed error
	// 当版本任务删除失败时返回
	ModelRepoRevisionJobDeleteFailed = Factory.RegisterCode(
		"130166", "ModelRepoRevisionJobDeleteFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoRevisionJobGetFailed revision job get failed error
	// 当版本任务详情获取失败时返回
	ModelRepoRevisionJobGetFailed = Factory.RegisterCode(
		"130167", "ModelRepoRevisionJobGetFailed", codes.Internal, http.StatusInternalServerError)

	// ========================================
	// 数据处理类错误码 (130180-130199)
	// ========================================

	// ModelRepoMapperToAPIFailed mapper to API convert failed error
	// 当Mapper层转换为API模型失败时返回，包括：
	// - 实体转API模型失败
	// - 数据库模型转API模型失败
	// - 其他转为API格式的转换失败
	ModelRepoMapperToAPIFailed = Factory.RegisterCode(
		"130180", "ModelRepoMapperToAPIFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoMapperToEntityFailed mapper to entity convert failed error
	// 当Mapper层转换为实体失败时返回，包括：
	// - API模型转实体失败
	// - 请求模型转实体失败
	// - 其他转为实体格式的转换失败
	ModelRepoMapperToEntityFailed = Factory.RegisterCode(
		"130181", "ModelRepoMapperToEntityFailed", codes.Internal, http.StatusInternalServerError)

	// ModelRepoModelConvertFailed model convert failed error
	// 当模型转换失败时返回
	ModelRepoModelConvertFailed = Factory.RegisterCode(
		"130182", "ModelRepoModelConvertFailed", codes.Internal, http.StatusInternalServerError)

	// ========================================
	// 数据库操作相关错误码 (130200-130219)
	// ========================================

	// ModelRepoFailOnDBOperations database operation failed error
	// 当数据库操作失败时返回
	ModelRepoFailOnDBOperations = Factory.RegisterCode(
		"130200", "ModelRepoFailOnDBOperations", codes.Internal, http.StatusInternalServerError)

	// ========================================
	// Worker 服务相关错误码 (130220-130239)
	// ========================================

	// ModelRepoWorkerCallFailed worker service call failed error
	// 当 Worker 调用失败时返回
	ModelRepoWorkerCallFailed = Factory.RegisterCode(
		"130220", "ModelRepoWorkerCallFailed", codes.Internal, http.StatusInternalServerError)
)
