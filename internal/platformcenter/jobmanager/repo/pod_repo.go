package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"gorm.io/gorm"
)

type (
	// PodRepoInterface 任务pod仓库接口
	PodRepoInterface interface {
		AddPod(ctx context.Context, tx *gorm.DB, pod *domain.Pod) error
		UpdatePod(ctx context.Context, tx *gorm.DB, pod *domain.Pod) error
		DeletePod(ctx context.Context, tx *gorm.DB, pod *domain.Pod) error
		GetPod(ctx context.Context, tx *gorm.DB, podName string) (*domain.Pod, error)
		ListPods(ctx context.Context, tx *gorm.DB, req *pb.ListPodsRequest) ([]*domain.Pod, *int64, error)
	}
)

type podRepo struct{}

// AddPod implements PodRepoInterface.
func (p *podRepo) AddPod(ctx context.Context, tx *gorm.DB, pod *domain.Pod) error {
	return tx.WithContext(ctx).Create(pod).Error
}

// DeletePod implements PodRepoInterface.
func (p *podRepo) DeletePod(ctx context.Context, tx *gorm.DB, pod *domain.Pod) error {
	return tx.WithContext(ctx).Delete(pod).Error
}

// GetPod implements PodRepoInterface.
func (p *podRepo) GetPod(ctx context.Context, tx *gorm.DB, name string) (*domain.Pod, error) {
	var pod domain.Pod
	if err := tx.WithContext(ctx).Where("name = ?", name).First(&pod).Error; err != nil {
		return nil, err
	}
	return &pod, nil
}

func (p *podRepo) filterPods(tx *gorm.DB, filters *pb.PodFilters) *gorm.DB {
	if filters == nil {
		return tx
	}
	if filters.JobId != nil {
		tx = tx.Where("job_id = ?", types.MustParseUUID(*filters.JobId))
	}
	if filters.WorkloadType != nil {
		tx = tx.Where("workload_type = ?", *filters.WorkloadType)
	}
	if filters.WorkloadId != nil {
		tx = tx.Where("workload_id = ?", types.MustParseUUID(*filters.WorkloadId))
	}
	return tx
}

// ListPods implements PodRepoInterface.
func (p *podRepo) ListPods(ctx context.Context, tx *gorm.DB, req *pb.ListPodsRequest) ([]*domain.Pod, *int64, error) {
	var pods []*domain.Pod
	var total *int64
	var err error

	tx = tx.WithContext(ctx).Model(&domain.Pod{})

	tx = p.filterPods(tx, req.Filters)

	if req.ReturnTotal {
		var tmpTotal int64
		if err := tx.Count(&tmpTotal).Error; err != nil {
			return nil, nil, err
		}
		total = &tmpTotal
	}

	tx = doPaging(tx, req.Paging)

	err = tx.Find(&pods).Error
	return pods, total, err
}

// UpdatePod implements PodRepoInterface.
func (p *podRepo) UpdatePod(ctx context.Context, tx *gorm.DB, pod *domain.Pod) error {
	return tx.WithContext(ctx).Save(pod).Error
}

// PodRepo global var
var PodRepo PodRepoInterface = new(podRepo)
