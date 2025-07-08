package main

import (
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager"
	jmsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/service"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/service"

	"go.uber.org/zap"
)

func BuildServices(platformServer server.PlatformServer, args *Arguments) ([]server.PlatformService, error) {
	quotaManagerService, err := service.NewQuotaManagerService(args.QuotaManagerEndpoint)
	if err != nil {
		zap.S().Errorf("failed to create quota manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create quota manager service")
	}
	jobManagerService, err := jmsvc.NewService(args.InternalJobManagerEndpoint)
	if err != nil {
		zap.S().Errorf("failed to create job manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create job manager service")
	}

	iamService, err := authmanager.NewPlatformAuthService()
	if err != nil {
		zap.S().Errorf("failed to create auth manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create auth manager service")
	}

	services := []server.PlatformService{
		quotaManagerService,
		jobManagerService,
		iamService,
	}
	return services, nil
}
