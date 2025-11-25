package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	/* serving task manager related */

	// ServingTaskNotFound serving task not found
	ServingTaskNotFound = Factory.RegisterCode("100101", "ServingTaskNotFound", codes.NotFound, http.StatusNotFound)
	// ServingDeletionConflict failed to delete serving task which in wrong state
	ServingDeletionConflict = Factory.RegisterCode(
		"100102",
		"ServingDeletionConflict",
		codes.FailedPrecondition,
		http.StatusConflict,
	)
	// GetServingTaskFailed failed to get serving task
	GetServingTaskFailed = Factory.RegisterCode(
		"100103",
		"GetServingTaskFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// DeleteServingTaskFailed failed to delete serving task
	DeleteServingTaskFailed = Factory.RegisterCode(
		"100104",
		"DeleteServingTaskFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ListServingTaskFailed failed to list serving tasks
	ListServingTaskFailed = Factory.RegisterCode(
		"100105",
		"ListServingTaskFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)

	// CreateServingTaskFailed failed to create serving task
	CreateServingTaskFailed = Factory.RegisterCode(
		"100110",
		"CreateServingTaskFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// CreateFailedByValidation failed to create serving task without passing validation
	CreateFailedByValidation = Factory.RegisterCode(
		"100111",
		"CreateFailedByValidation",
		codes.InvalidArgument,
		http.StatusBadRequest,
	)
	// CreateFailedByConflict failed to create serving task as duplicate contraints
	CreateFailedByConflict = Factory.RegisterCode(
		"100112",
		"CreateFailedByConflict",
		codes.FailedPrecondition,
		http.StatusConflict,
	)

	// ScaleFailedByValidation failed to scale serving task without passing validation
	ScaleFailedByValidation = Factory.RegisterCode(
		"100114",
		"ScaleFailedByValidation",
		codes.InvalidArgument,
		http.StatusBadRequest,
	)
	// ServingTaskOperateFailed failed to operate serving task
	ServingTaskOperateFailed = Factory.RegisterCode(
		"100115",
		"ServingTaskOperateFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ServingTaskOperateStatusConflict failed to operate serving task which in wrong state
	ServingTaskOperateStatusConflict = Factory.RegisterCode(
		"100116",
		"ServingTaskOperateStatusConflict",
		codes.FailedPrecondition,
		http.StatusConflict,
	)
	// ServingTaskOperatePrecheckFailed failed to precheck before operating serving task
	ServingTaskOperatePrecheckFailed = Factory.RegisterCode(
		"100117",
		"ServingTaskOperatePrecheckFailed",
		codes.FailedPrecondition,
		http.StatusUnprocessableEntity,
	)
	// ServingTaskOperateJMFailed failed to operate serving task as rejected by JM
	ServingTaskOperateJMFailed = Factory.RegisterCode(
		"100118",
		"ServingTaskOperateJMFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ServingTaskOperateCommitFailed failed to operate serving task as DB failed after accepted by JM
	ServingTaskOperateCommitFailed = Factory.RegisterCode(
		"100119",
		"ServingTaskOperateCommitFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// UpdateServingTaskFailed failed to update serving task
	UpdateServingTaskFailed = Factory.RegisterCode(
		"100120",
		"UpdateServingTaskFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// UpdateFailedByValidation failed to update serving task without passing validation
	UpdateFailedByValidation = Factory.RegisterCode(
		"100121",
		"UpdateFailedByValidation",
		codes.InvalidArgument,
		http.StatusBadRequest,
	)
	// UpdateFailedByConflict failed to update serving task as duplicate contraints
	UpdateFailedByConflict = Factory.RegisterCode(
		"100122",
		"UpdateFailedByConflict",
		codes.FailedPrecondition,
		http.StatusConflict,
	)

	// PublishServingTaskFailed failed to publish serving task
	PublishServingTaskFailed = Factory.RegisterCode(
		"100123",
		"PublishServingTaskFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// PublishFailedByValidation failed to publish serving task without passing validation
	PublishFailedByValidation = Factory.RegisterCode(
		"100124",
		"PublishFailedByValidation",
		codes.InvalidArgument,
		http.StatusBadRequest,
	)
	// PublishFailedByConflict failed to publish serving task as duplicate contraints
	PublishFailedByConflict = Factory.RegisterCode(
		"100125",
		"PublishFailedByConflict",
		codes.FailedPrecondition,
		http.StatusConflict,
	)
	// ServingTaskFailedWithQueue failed to create/update serving task as invalid queue
	ServingTaskFailedWithQueue = Factory.RegisterCode(
		"100126",
		"ServingTaskFailedWithQueue",
		codes.InvalidArgument,
		http.StatusUnprocessableEntity,
	)

	// ListServingTaskFailedWithQueue failed to list serving task as queue is not in the project
	ListServingTaskFailedWithQueue = Factory.RegisterCode(
		"100127",
		"ListServingTaskFailedWithQueue",
		codes.InvalidArgument,
		http.StatusBadRequest,
	)

	// InferServiceNotFound inference service not found
	InferServiceNotFound = Factory.RegisterCode("100131", "InferServiceNotFound", codes.NotFound, http.StatusNotFound)
	// GetInferServiceFailed failed to get inference service
	GetInferServiceFailed = Factory.RegisterCode(
		"100132",
		"GetInferServiceFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// CreateInferServiceFailed failed to create inference service
	CreateInferServiceFailed = Factory.RegisterCode(
		"100133",
		"CreateInferServiceFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// DeleteInferServiceFailed failed to delete inference service
	DeleteInferServiceFailed = Factory.RegisterCode(
		"100134",
		"DeleteInferServiceFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// UpdateInferServiceFailed failed to update meta of inference service
	UpdateInferServiceFailed = Factory.RegisterCode(
		"100135",
		"UpdateInferServiceFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ListInferServiceFailed failed to list inference services
	ListInferServiceFailed = Factory.RegisterCode(
		"100136",
		"ListInferServiceFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// DeleteFailedByNonShare non share inference service is not deletable
	DeleteFailedByNonShare = Factory.RegisterCode(
		"100137",
		"DeleteFailedByNonShare",
		codes.FailedPrecondition,
		http.StatusUnprocessableEntity,
	)
	// UpdateFailedByNonShare non share inference service is not updatable
	UpdateFailedByNonShare = Factory.RegisterCode(
		"100138",
		"UpdateFailedByNonShare",
		codes.FailedPrecondition,
		http.StatusUnprocessableEntity,
	)
	// ReportInferServiceFailed failed to report on scoped inference services
	ReportInferServiceFailed = Factory.RegisterCode(
		"100139",
		"ReportInferServiceFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ReportServingTaskFailed failed to report on scoped serving tasks
	ReportServingTaskFailed = Factory.RegisterCode(
		"100140",
		"ReportServingTaskFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ScopedDeleteServiceFailed failed to delete scoped inference services
	ScopedDeleteServiceFailed = Factory.RegisterCode(
		"100141",
		"ScopedDeleteServiceFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// BatchDeleteInferServiceFailed failed to batch delete inference services
	BatchDeleteInferServiceFailed = Factory.RegisterCode(
		"100142",
		"BatchDeleteInferServiceFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
)
