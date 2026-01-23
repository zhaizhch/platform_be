// Package pruner 定时清理任务
package pruner

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/cache"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/resource"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"

	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/util/wait"
)

func init() {
	p := &pruner{}

	err := framework.RegisterController(p)
	if err != nil {
		panic(err)
	}
}

type (
	pruner struct {
		needStart bool
	}
)

// Name is pruner name
func (p *pruner) Name() string {
	return "pruner"
}

// Initialize use to initialize pruner
func (p *pruner) Initialize(opt *framework.ControllerOption) error {
	p.needStart = opt.ResourceClient.CanStartInformer()
	if !p.needStart {
		return nil
	}

	zap.S().Infof("%s initializing...", p.Name())

	// dependencies
	controller.InitInformerFactories(opt)
	resource.InitRepo(opt.ResourceClient,
		controller.GetInformerFactories().Kubeflow(),
		controller.GetInformerFactories().Kubernetes(),
		controller.GetInformerFactories().AIBrix(),
		controller.GetInformerFactories().Gateway(),
		env.GetNamespace())

	return nil
}

// Run start the pruner
func (p *pruner) Run(stopCh <-chan struct{}) {
	if !p.needStart {
		zap.S().Infof("No need to start pruner")
		return
	}

	go wait.Until(p.mainLoop, time.Minute*15, stopCh)
	zap.S().Infof("pruner is running ...... ")
}

// mainLoop 定时清理所有需清理的任务
func (p *pruner) mainLoop() {
	for _, job := range cache.GetAllJobs() {
		p.pruneFailedJob(job)
	}
}

// pruneFailedJob 清理失败任务
func (p *pruner) pruneFailedJob(job *domain.Job) {
	if job.Status.State != domain.JobStateFailed {
		return
	}
	// 已清理，返回
	if job.Status.PrunedAt != nil {
		return
	}
	// 延时时间没到，返回
	if job.Status.FinishedAt == nil || time.Since(*job.Status.FinishedAt) < time.Hour*24 {
		return
	}
	p.prune(job)
}

// prune 清理任务
func (p *pruner) prune(job *domain.Job) {
	// 1. 清理任务的所有k8s资源
	affectedResources, err := resource.Repo.DeleteJobResources(context.Background(), job.Spec.K8sObjects)
	if err != nil {
		zap.S().Errorf("pruner.DeleteJobResources %s failed: %v", job, err)
		return
	}

	// 2. 更新cache
	t := time.Now()
	job.Status.PrunedAt = &t

	// 3. 更新db
	if err := repo.JobRepo.UpdateJob(context.Background(), repo.DB(), job); err != nil {
		zap.S().Errorf("pruner.UpdateJob %s failed: %v", job, err)
		return
	}

	zap.S().Infof("pruner.prune %s ok, %v resources pruned", job, affectedResources)
}
