package manager

import (
	"context"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"go.uber.org/zap"
	"k8s.io/api/core/v1"
	"volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

// buildResourceSpec builds the deserved and capability resource specifications from the computing quota list.
func (m *InternalQuotaManager) buildResourceSpec(entityQuota *pbcenter.EntityQuota,
) (deserved client.ResourceSpec, capability client.ResourceSpec) {
	if entityQuota == nil || entityQuota.QuotaInfo == nil || len(entityQuota.QuotaInfo.ComputingQuotaItemList) == 0 {
		return deserved, capability
	}
	computingQuotaList := entityQuota.QuotaInfo.ComputingQuotaItemList
	guaranteed := client.NewResourceSpec()
	nonguaranteed := client.NewResourceSpec()
	for _, quota := range computingQuotaList {
		physicalMachine, err := m.computingQuotaCache.GetPhysicalMachine(quota.ResourceSpec.MachineModel)
		if err != nil {
			zap.S().Panicf("cannot find physical machine in cache: model=%s, err=%v",
				quota.ResourceSpec.MachineModel, err)
		}
		switch quota.Priority {
		case api.NonGuaranteed:
			nonguaranteed.AddPbResourceSpec(quota.ResourceSpec,
				v1.ResourceName(physicalMachine.AcceleratorResourceName))
		case api.Guaranteed:
			guaranteed.AddPbResourceSpec(quota.ResourceSpec, v1.ResourceName(physicalMachine.AcceleratorResourceName))
		}
	}
	deserved = *guaranteed
	capability = client.Add(guaranteed, nonguaranteed)
	return deserved, capability
}

// buildAnnotations builds the annotations for the queue based on the entity type and name.
// eg: for organization entity, the annotation will be {"aipilot/organization-name": "<entityName>"}
func buildAnnotations(entityType, entityName string) map[string]string {
	var key string
	switch entityType {
	case types.PlatformLevel:
		return nil
	case types.OrganizationLevel:
		key = commonapi.OrganizationName
	case types.ProjectLevel:
		key = commonapi.ProjectName
	case types.QueueLevel:
		key = commonapi.QueueName
	}
	return map[string]string{key: entityName}
}

// retryDeleteVolcanoQueue rollbacks the creation of a queue by deleting it.
func (m *InternalQuotaManager) retryDeleteVolcanoQueue(ctx context.Context, entityID string) {
	logger := trace.GetLogger(ctx)
	retryhandler.AddReq(retryhandler.Apply(func() error {
		err := m.resourceClient.DeleteQueue(ctx, entityID, false)
		if err != nil {
			logger.Errorf("delete volcano queue error: %v", err)
			return err
		}
		return nil
	},
		retryhandler.Attempts(0),
		retryhandler.Type(retryhandler.VolcanoQueueCreateRetryType),
		retryhandler.Key(entityID),
	))
}

// rollbackUpdateQueue rollbacks the update of a queue by restoring its previous deserved and capability values.
func (m *InternalQuotaManager) rollbackUpdateQueue(
	ctx context.Context,
	entityID string,
	queue *v1beta1.Queue,
) {
	logger := trace.GetLogger(ctx)
	retryhandler.AddReq(retryhandler.Apply(func() error {
		err := m.resourceClient.UpdateQueue(ctx, queue)
		if err != nil {
			logger.Errorf("update volcano queue error: %v", err)
			return err
		}
		return nil
	},
		retryhandler.Attempts(0),
		retryhandler.Type(retryhandler.VolcanoQueueUpdateRetryType),
		retryhandler.Key(entityID),
	))
}
