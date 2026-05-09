package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	/* job manager related */

	// CreateQueueFailed create queue failed
	CreateQueueFailed = Factory.RegisterCode(
		"060101",
		"CreateQueueFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// CreateJobFailed means CreateJob failed
	CreateJobFailed = Factory.RegisterCode("060102", "CreateJobFailed", codes.Internal, http.StatusInternalServerError)
	// GetJobFailed means GetJob failed
	GetJobFailed = Factory.RegisterCode("060103", "GetJobFailed", codes.Internal, http.StatusInternalServerError)
	// JobSpecInvalid means JobSpec invalid
	JobSpecInvalid = Factory.RegisterCode("060104", "JobSpecInvalid", codes.InvalidArgument, http.StatusBadRequest)
	// ListJobsFailed means ListJobs failed
	ListJobsFailed = Factory.RegisterCode("060105", "ListJobsFailed", codes.Internal, http.StatusInternalServerError)
	// JobNotFound means job not found
	JobNotFound = Factory.RegisterCode("060106", "JobNotFound", codes.NotFound, http.StatusNotFound)
	// ScaleJobFailed means ScaleJob failed
	ScaleJobFailed = Factory.RegisterCode("060107", "ScaleJobFailed", codes.Internal, http.StatusInternalServerError)
	// InvalidJobTransition means invalid job transition
	InvalidJobTransition = Factory.RegisterCode(
		"060108",
		"InvalidJobTransition",
		codes.FailedPrecondition,
		http.StatusPreconditionFailed,
	)
	// ScaleJobNotAllowed means scaling job not allowd because of workload type
	ScaleJobNotAllowed = Factory.RegisterCode(
		"060109",
		"ScaleJobNotAllowed",
		codes.FailedPrecondition,
		http.StatusMethodNotAllowed,
	)
	// StopJobFailed means StopJob failed
	StopJobFailed = Factory.RegisterCode("060110", "StopJobFailed", codes.Internal, http.StatusInternalServerError)
	// DeleteJobsFailed means DeleteJobs failed
	DeleteJobsFailed = Factory.RegisterCode(
		"060111",
		"DeleteJobsFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ListPodsFailed means ListPods failed
	ListPodsFailed = Factory.RegisterCode("060113", "ListPodsFailed", codes.Internal, http.StatusInternalServerError)
	// PodNotFound means pod not found
	PodNotFound = Factory.RegisterCode("060114", "PodNotFound", codes.NotFound, http.StatusNotFound)
	// GetPodLogFailed means GetPodLog failed
	GetPodLogFailed = Factory.RegisterCode("060115", "GetPodLogFailed", codes.Internal, http.StatusInternalServerError)
	// ListHotModelsFailed means ListHotModels failed
	ListHotModelsFailed = Factory.RegisterCode(
		"060116",
		"ListHotModelsFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// DeleteWithScopeFailed means DeleteWithScope failed
	DeleteWithScopeFailed = Factory.RegisterCode(
		"060117",
		"DeleteWithScopeFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// DuplicateJobID means jobID duplicated when creating job
	DuplicateJobID = Factory.RegisterCode(
		"060118",
		"DuplicateJobID",
		codes.InvalidArgument,
		http.StatusBadRequest,
	)
	// CountActiveJobsFailed means CountActiveJobs failed
	CountActiveJobsFailed = Factory.RegisterCode(
		"060119",
		"CountActiveJobsFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ListJobsWithAuthFailed means ListJobsWithAuth failed
	ListJobsWithAuthFailed = Factory.RegisterCode(
		"060120",
		"ListJobsWithAuthFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ForceDeletePodInvalidArgs means ForceDeletePod args invalid
	ForceDeletePodInvalidArgs = Factory.RegisterCode(
		"060121",
		"ForceDeletePodInvalidArgs",
		codes.InvalidArgument,
		http.StatusBadRequest,
	)
	// ForceDeletePodFailed means ForceDeletePod failed
	ForceDeletePodFailed = Factory.RegisterCode(
		"060122",
		"ForceDeletePodFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// LabelNodeUnavailableFailed means LabelNodeUnavailable failed
	LabelNodeUnavailableFailed = Factory.RegisterCode(
		"060123",
		"LabelNodeUnavailableFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// CheckNodeLabelFailed means CheckNodeLabel failed
	CheckNodeLabelFailed = Factory.RegisterCode(
		"060124",
		"CheckNodeLabelFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ListFaultTolerancePodsFailed means ListFaultTolerancePodsOnNode failed
	ListFaultTolerancePodsFailed = Factory.RegisterCode(
		"060125",
		"ListFaultTolerancePodsFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// GetPodEventsFailed means GetPodEvents failed
	GetPodEventsFailed = Factory.RegisterCode(
		"060126",
		"GetPodEventsFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
)
