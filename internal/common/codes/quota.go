package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	// QuotaNotEnough quota not enough
	QuotaNotEnough = Factory.RegisterCode("010001", "QuotaNotEnough", codes.InvalidArgument, http.StatusBadRequest)
	//QueryQuotaErr query quota error
	QueryQuotaErr = Factory.RegisterCode("010003", "QueryQuotaErr", codes.Internal, http.StatusInternalServerError)
	// PhysicalMachineQueryErr physical machine query error
	PhysicalMachineQueryErr = Factory.RegisterCode("010004", "PhysicalMachineQueryErr", codes.Internal, http.StatusInternalServerError)
	// AcceleratorPackageQueryErr accelerator package query error
	AcceleratorPackageQueryErr = Factory.RegisterCode("010005", "AcceleratorPackageQueryErr", codes.Internal, http.StatusInternalServerError)
	// QuotaPreCheckErr pre check error
	QuotaPreCheckErr = Factory.RegisterCode("010011", "QuotaPreCheckErr", codes.Internal, http.StatusInternalServerError)
	//ConsumerNotFound consumer not found
	ConsumerNotFound = Factory.RegisterCode("010012", "ConsumerNotFound", codes.NotFound, http.StatusNotFound)
)
