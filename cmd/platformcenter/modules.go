package main

import (
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager"
	datasvc "gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/service"
	imgsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/service"
	jmsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/service"
	mrsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/service"
	pmsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/service"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/service"
	rtmsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/service"
	infsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/service"
	tmsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/service"
	trainsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/service"

	"go.uber.org/zap"
)

func BuildServices(platformServer server.PlatformServer, args *Arguments) ([]server.PlatformService, error) {
	quotaManagerService, err := service.NewQuotaManagerService(args.QuotaManagerEndpoint, platformServer.GetComponents().GetDB())
	if err != nil {
		zap.S().Errorf("failed to create quota manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create quota manager service")
	}

	//Project manager use same controller with QM, so they will use the same QuotaManagerEndpoint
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

	//TODO: 快速开发测试，先临时添加到PC进程，后续要独立出不同的推理API进程
	//      强制不启动MQ
	var factory *runtime.FactoryWithAdapter
	if args.TemplatePath != "" {
		factory, err = runtime.NewFactoryWithAdapter(args.TemplatePath)
		if err != nil {
			zap.S().Errorf("failed to initialize template factory: %v", err)
			return nil, errors.NewRPCError(codes.CreateServiceError, "failed to initialize template factory")
		}
	}

	inferService, err := infsvc.NewService(platformServer.GetComponents(), factory, false)
	if err != nil {
		zap.S().Errorf("failed to create runtime manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create runtime manager service")
	}

	rtmService, err := rtmsvc.NewService(platformServer.GetComponents().GetDB())
	if err != nil {
		zap.S().Errorf("failed to create runtime manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create runtime manager service")
	}

	ticketManagerService, err := tmsvc.NewTicketManagerService(platformServer.GetComponents())
	if err != nil {
		zap.S().Errorf("failed to create ticket manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create ticket manager service")
	}

	imageService, err := imgsvc.NewService(platformServer.GetComponents().GetDB())
	if err != nil {
		zap.S().Errorf("failed to create image service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create image service")
	}

	modelRepoService, err := mrsvc.NewModelRepoService(platformServer.GetComponents())
	if err != nil {
		zap.S().Errorf("failed to create model repo service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create model repo service")
	}

	datasetManagerService, err := datasvc.NewDatasetManagerService(platformServer.GetComponents())
	if err != nil {
		zap.S().Errorf("failed to create dataset manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create dataset manager service")
	}

	trainService, err := trainsvc.NewTrainService(platformServer.GetComponents())
	if err != nil {
		zap.S().Errorf("failed to create train manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create train manager service")
	}

	services := []server.PlatformService{
		quotaManagerService,
		jobManagerService,
		iamService,
		inferService,
		rtmService,
		ticketManagerService,
		projectManagerService,
		imageService,
		modelRepoService,
		datasetManagerService,
		trainService,
	}
	return services, nil
}
