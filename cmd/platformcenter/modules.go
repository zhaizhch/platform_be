package main

import (
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager"
	cloudssvc "gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/service"
	datasvc "gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/service"
	ftsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/service"
	imgsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/service"
	jmsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/service"
	labelsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/service"
	mrsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/service"
	pmsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/service"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/service"
	rtmsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/service"
	tmsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/service"
	reportservice "gitlab.bjuci.io/platform-be/internal/report/service"

	"go.uber.org/zap"
)

// BuildServices creates all service instances.
//
//nolint:funlen // this is an assembly function that creates many services
func BuildServices(platformServer server.PlatformServer, args *config.Arguments) ([]server.PlatformService, error) {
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

	iamService, err := authmanager.NewPlatformAuthService(args.QuotaManagerEndpoint, platformServer.GetComponents())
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
		args.FakeModelWorkerClient,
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

	labelManagerService, err := labelsvc.NewLabelManagerService(
		args.LabelManagerEndpoint, platformServer.GetComponents(),
	)
	if err != nil {
		zap.S().Errorf("failed to create label manager service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create label manager service")
	}

	// 容错模块（zzc/fault-rest-scaffold 分支脚手架）：暴露 /api/v2/faulttolerance/* RESTful 路由。
	// labelChecker 传 nil 走 permissive 默认实现（脚手架/本地冒烟）；
	// 生产接入 jobmanager gRPC 的 NewGRPCNodeLabelChecker 由后续 PR 补齐。
	// TODO(zzc): 后续 PR 把基于 jobmanager gRPC 的 NodeLabelChecker + 真实 repo 接上来。
	faultToleranceService, err := ftsvc.NewFaultToleranceService(
		platformServer.GetComponents().GetDB(),
		0, // default sweeper interval (1m)
	)
	if err != nil {
		zap.S().Errorf("failed to create fault tolerance service: %v", err)
		return nil, errors.NewRPCError(codes.CreateServiceError, "failed to create fault tolerance service")
	}
	// sweeper 作为后台 Runner 挂到 platformServer 生命周期下，随进程一起优雅退出。
	platformServer.AddRunner(faultToleranceService.SweeperRunner())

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
		labelManagerService,
		faultToleranceService,
		&reportservice.ReportService{},
	}
	return services, nil
}
