package main

import (
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager"
	cloudssvc "gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/service"
	batchsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/service"
	cloudssvc "gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/service"
	datasvc "gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/service"
	imgsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/service"
	jmsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/service"
	mrsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/service"
	pmsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/service"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/service"
	rtmsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/service"
	tmsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/service"

	"go.uber.org/zap"
)

func BuildServices(platformServer server.PlatformServer, args *Arguments) ([]server.PlatformService, error) {
	quotaManagerService, err := service.NewQuotaManagerService(
		args.QuotaManagerEndpoint,
		platformServer.GetComponents().GetDB(),
	)
	if err != nil {
		zap.S().Errorf("failed to create quota manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create quota manager service")
	}

	// Project manager use same controller with QM, so they will use the same QuotaManagerEndpoint
	projectManagerService, err := pmsvc.NewPlatformPMService(args.QuotaManagerEndpoint, platformServer.GetComponents())
	if err != nil {
		zap.S().Errorf("failed to create project manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create project manager service")
	}

	// todo: remove jm endpoint
	jobManagerService, err := jmsvc.NewService(args.InternalJobManagerEndpoint, platformServer.GetComponents())
	if err != nil {
		zap.S().Errorf("failed to create job manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create job manager service")
	}

	iamService, err := authmanager.NewPlatformAuthService(platformServer.GetComponents())
	if err != nil {
		zap.S().Errorf("failed to create auth manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create auth manager service")
	}

	rtmService, err := rtmsvc.NewService(platformServer.GetComponents().GetDB())
	if err != nil {
		zap.S().Errorf("failed to create runtime manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create runtime manager service")
	}

	ticketManagerService, err := tmsvc.NewTicketManagerService(platformServer.GetComponents(), args.ServicePort)
	if err != nil {
		zap.S().Errorf("failed to create ticket manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create ticket manager service")
	}

	imageService, err := imgsvc.NewService(
		platformServer.GetComponents().GetDB(),
		platformServer.GetComponents().GetMQ(),
		args.QuotaManagerEndpoint,
	)
	if err != nil {
		zap.S().Errorf("failed to create image service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create image service")
	}

	modelRepoService, err := mrsvc.NewModelRepoService(
		platformServer.GetComponents(),
		args.QuotaManagerEndpoint,
		args.ServicePort,
	)
	if err != nil {
		zap.S().Errorf("failed to create model repo service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create model repo service")
	}

	datasetManagerService, err := datasvc.NewDatasetManagerService(
		platformServer.GetComponents(),
		args.ServicePort,
		args.QuotaManagerEndpoint,
		args.FakeDataWorkerClient,
		args.DataWorkerEndpoint,
	)
	if err != nil {
		zap.S().Errorf("failed to create dataset manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create dataset manager service")
	}

	cloudStorageManagerService, err := cloudssvc.NewService(platformServer.GetComponents())
	if err != nil {
		zap.S().Errorf("failed to create cloud-storage manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create cloud-storage manager service")
	}
		return nil, err
	}

	cloudStorageManagerService, err := cloudssvc.NewService(platformServer.GetComponents())
	if err != nil {
		zap.S().Errorf("failed to create cloud-storage manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create cloud-storage manager service")
	}

	services := []server.PlatformService{
		quotaManagerService,
		jobManagerService,
		iamService,
		rtmService,
		ticketManagerService,
		projectManagerService,
		imageService,
		modelRepoService,
		datasetManagerService,
		cloudStorageManagerService,
		trainService,
		batchJobsService,
		cloudStorageManagerService,
	}
	return services, nil
}
