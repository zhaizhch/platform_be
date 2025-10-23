package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	// QuotaNotEnough quota not enough
	QuotaNotEnough = Factory.RegisterCode("010001", "QuotaNotEnough", codes.InvalidArgument, http.StatusBadRequest)
	// QueryQuotaErr query quota error
	QueryQuotaErr = Factory.RegisterCode("010003", "QueryQuotaErr", codes.Internal, http.StatusInternalServerError)
	// PhysicalMachineQueryErr physical machine query error
	PhysicalMachineQueryErr = Factory.RegisterCode(
		"010004",
		"PhysicalMachineQueryErr",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// AcceleratorPackageQueryErr accelerator package query error
	AcceleratorPackageQueryErr = Factory.RegisterCode(
		"010005",
		"AcceleratorPackageQueryErr",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// CreateQuotaErr create quota package error
	CreateQuotaErr = Factory.RegisterCode("010006", "CreateQuotaErr", codes.Internal, http.StatusInternalServerError)
	// QuotaPreCheckErr pre check error
	QuotaPreCheckErr = Factory.RegisterCode("010007", "QuotaPreCheckErr",
		codes.Internal, http.StatusInternalServerError)
	// QuotaCheckErr pre check error
	QuotaCheckErr = Factory.RegisterCode("010008", "QuotaCheckErr", codes.Internal, http.StatusInternalServerError)
	// QuotaUpdateErr pre check error
	QuotaUpdateErr = Factory.RegisterCode("010009", "QuotaUpdateErr", codes.Internal, http.StatusInternalServerError)
	// PhysicalMachineUpdateErr physical machine update error
	PhysicalMachineUpdateErr = Factory.RegisterCode("010010", "PhysicalMachineUpdateErr",
		codes.Internal, http.StatusInternalServerError)
	// StorageQuotaUpdateErr storage quota update error
	StorageQuotaUpdateErr = Factory.RegisterCode("010011", "StorageQuotaUpdateErr", codes.Internal,
		http.StatusInternalServerError)
	// CreateDirErr create directory error
	CreateDirErr = Factory.RegisterCode("010012", "CreateDirErr",
		codes.Internal, http.StatusInternalServerError)
	// CreateVolcanoQueueErr create volcano queue error
	CreateVolcanoQueueErr = Factory.RegisterCode("010013", "CreateVolcanoQueueErr",
		codes.Internal, http.StatusInternalServerError)
	// UpdateVolcanoQueueErr update volcano queue error
	UpdateVolcanoQueueErr = Factory.RegisterCode("010014", "UpdateVolcanoQueueErr",
		codes.Internal, http.StatusInternalServerError)
	// VolcanoQueueNotExistErr volcano queue not exist error
	VolcanoQueueNotExistErr = Factory.RegisterCode("010015", "VolcanoQueueNotExistErr",
		codes.Internal, http.StatusInternalServerError)
	// StorageQuotaCreateErr storage quota create error
	StorageQuotaCreateErr = Factory.RegisterCode("010016", "StorageQuotaCreateErr",
		codes.Internal, http.StatusInternalServerError)
	// StorageQuotaDBUpdateErr storage quota db update error
	StorageQuotaDBUpdateErr = Factory.RegisterCode("010017", "StorageQuotaDBUpdateErr",
		codes.Internal, http.StatusInternalServerError)
	// QuotaPreCheckFailed pre check Failed
	QuotaPreCheckFailed = Factory.RegisterCode("010018", "QuotaPreCheckFailed",
		codes.Internal, http.StatusInternalServerError)
	// DeleteQuotaErr delete quota error
	DeleteQuotaErr = Factory.RegisterCode("010019", "DeleteQuotaErr",
		codes.Internal, http.StatusInternalServerError)
)
