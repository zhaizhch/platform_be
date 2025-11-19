// Package computingquotacache computing quota related cache
package computingquotacache

import (
	"reflect"
	"strings"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/stretchr/testify/suite"
)

type ComputingQuotaCacheSuite struct {
	*types.DatabaseSuite
	cache Cache
}

func TestComputingQuotaCacheSuite(t *testing.T) {
	s := &ComputingQuotaCacheSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.PhysicalMachine{},
			&api.QuotaComputingItem{},
			&api.QuotaOwnerBinding{},
		),
	}
	suite.Run(t, s)
}

func (suite *ComputingQuotaCacheSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.cache = GetInstance()
	suite.cache.Initialize(suite.DB(), dbmodel.NewQuotaAccessor())
}

func (suite *ComputingQuotaCacheSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *ComputingQuotaCacheSuite) TestCache() {
	physicalMachines := []*api.PhysicalMachine{
		{
			MachineModel:            "A100",
			MachineCount:            100,
			AcceleratorResourceName: "nvidia.com/gpu",
			AcceleratorModel:        "A100",
			AcceleratorCount:        8,
			CpuCores:                160,
			HostMemMiB:              1600,
			CpuCoresLimit:           160,
			HostMemMiBLimit:         1600,
			CreatorID:               1001,
		},
		{
			MachineModel:            "V100",
			MachineCount:            100,
			AcceleratorResourceName: "nvidia.com/gpu",
			AcceleratorModel:        "V100",
			AcceleratorCount:        8,
			CpuCores:                160,
			HostMemMiB:              1600,
			CpuCoresLimit:           160,
			HostMemMiBLimit:         1600,
			CreatorID:               1001,
		},
	}
	err := suite.DB().CreateInBatches(physicalMachines, 10).Error
	suite.Nil(err)
	quotaID := types.NewUUID()
	quotaItems := make(api.PriorityComputingQuotaMap)
	quotaItems[api.High] = make(api.ComputingQuotaMap)
	quotaItems[api.High]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         api.High,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	quotaItems[api.High]["V100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         api.High,
			MachineModel:     "V100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	quotaItems[api.Guaranteed] = make(api.ComputingQuotaMap)
	quotaItems[api.Guaranteed]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 16,
			CpuCores:         160,
			HostMemMiB:       1600,
		},
	}
	quotaItems[api.Guaranteed]["V100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         api.Guaranteed,
			MachineModel:     "V100",
			AcceleratorCount: 16,
			CpuCores:         160,
			HostMemMiB:       1600,
		},
	}
	quotaItems[api.NonGuaranteed] = make(api.ComputingQuotaMap)
	quotaItems[api.NonGuaranteed]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         api.NonGuaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	quotaItems[api.NonGuaranteed]["V100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         api.NonGuaranteed,
			MachineModel:     "V100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	suite.cache.UpdateTotalQuotaOfQueue(quotaID, quotaItems)
	queueID := types.NewUUID()
	err = suite.DB().Create(&api.QuotaOwnerBinding{
		BaseModel: types.BaseModel{ID: types.NewUUID()},
		QuotaID:   quotaID,
		OwnerID:   queueID,
		OwnerType: "queue",
	}).Error
	suite.Nil(err)

	totalQuota := suite.cache.GetTotalQuota()
	suite.Equal(true, reflect.DeepEqual(quotaItems, totalQuota[quotaID]))

	job := &pbcommon.JobQuotaRequestDetail{
		QuotaItems: []*pbcommon.ComputingQuotaItem{
			{
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 1,
					CpuCores:         10,
					HostMemMib:       100,
				},
				Replica: 4,
			},
		},
		QueueId:  queueID.String(),
		JobId:    types.NewUUID().String(),
		Priority: types.High,
	}

	_, err = suite.cache.PreCheck(PbJobRequestToConsumerInfo(job, quotaID))
	suite.Nil(err)
	err = suite.cache.PutJobQuota(job)
	suite.NoError(err)
	usedQuota := suite.cache.GetUsedQuota()
	suite.T().Logf("%+v", usedQuota[quotaID][api.High]["A100"].QuotaComputingItem)
	suite.Equal(int32(4), usedQuota[quotaID][api.High]["A100"].AcceleratorCount)
	suite.Equal(int32(40), usedQuota[quotaID][api.High]["A100"].CpuCores)
	suite.Equal(int64(400), usedQuota[quotaID][api.High]["A100"].HostMemMiB)
	// duplicate job should not change the used quota
	err = suite.cache.PutJobQuota(job)
	suite.NoError(err)
	usedQuota = suite.cache.GetUsedQuota()
	suite.T().Logf("%+v", usedQuota[quotaID][api.High]["A100"].QuotaComputingItem)
	suite.Equal(int32(4), usedQuota[quotaID][api.High]["A100"].AcceleratorCount)
	suite.Equal(int32(40), usedQuota[quotaID][api.High]["A100"].CpuCores)
	suite.Equal(int64(400), usedQuota[quotaID][api.High]["A100"].HostMemMiB)
	// scale job from 2 sub-jobs to 1 sub-job
	job.QuotaItems[0].Replica = 2
	err = suite.cache.PutJobQuota(job)
	suite.NoError(err)
	usedQuota = suite.cache.GetUsedQuota()
	suite.T().Logf("%+v", usedQuota[quotaID][api.High]["A100"].QuotaComputingItem)
	suite.Equal(int32(2), usedQuota[quotaID][api.High]["A100"].AcceleratorCount)
	suite.Equal(int32(20), usedQuota[quotaID][api.High]["A100"].CpuCores)
	suite.Equal(int64(200), usedQuota[quotaID][api.High]["A100"].HostMemMiB)
	// scale job from 1 sub-job to 3 sub-jobs
	job.QuotaItems[0].Replica = 6
	err = suite.cache.PutJobQuota(job)
	suite.NoError(err)
	usedQuota = suite.cache.GetUsedQuota()
	suite.T().Logf("%+v", usedQuota[quotaID][api.High]["A100"].QuotaComputingItem)
	suite.Equal(int32(6), usedQuota[quotaID][api.High]["A100"].AcceleratorCount)
	suite.Equal(int32(60), usedQuota[quotaID][api.High]["A100"].CpuCores)
	suite.Equal(int64(600), usedQuota[quotaID][api.High]["A100"].HostMemMiB)
	// test insufficient quota
	job.QuotaItems[0].Replica = 12
	err = suite.cache.PutJobQuota(job)
	suite.NotNil(err)
	suite.T().Logf("%+v", err)
	usedQuota = suite.cache.GetUsedQuota()
	suite.T().Logf("%+v", usedQuota[quotaID][api.High]["A100"].QuotaComputingItem)
	suite.Equal(int32(6), usedQuota[quotaID][api.High]["A100"].AcceleratorCount)
	suite.Equal(int32(60), usedQuota[quotaID][api.High]["A100"].CpuCores)
	suite.Equal(int64(600), usedQuota[quotaID][api.High]["A100"].HostMemMiB)
	// test delete job
	job.QuotaItems[0].Replica = 0
	err = suite.cache.PutJobQuota(job)
	suite.NoError(err)
	usedQuota = suite.cache.GetUsedQuota()
	suite.Equal(true, reflect.DeepEqual(api.PriorityComputingQuotaMap{}, usedQuota[quotaID]))
	// duplicate delete job should not change the used quota
	job.QuotaItems[0].Replica = 0
	err = suite.cache.PutJobQuota(job)
	suite.NoError(err)
	usedQuota = suite.cache.GetUsedQuota()
	suite.Equal(true, reflect.DeepEqual(api.PriorityComputingQuotaMap{}, usedQuota[quotaID]))
	// TODO: some func for failover

	job2 := &pbcommon.JobQuotaRequestDetail{
		QuotaItems: []*pbcommon.ComputingQuotaItem{
			{
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 10,
					CpuCores:         10,
					HostMemMib:       100,
				},
				Replica: 4,
			},
		},
		QueueId:  queueID.String(),
		JobId:    types.NewUUID().String(),
		Priority: types.High,
	}
	_, err = suite.cache.PreCheck(PbJobRequestToConsumerInfo(job2, quotaID))
	suite.NotNil(err)
	suite.Equal(
		true,
		strings.Contains(err.Error(), "the requested acceleratorCount exceeds the per-node physical limit."),
	)
	job2.QuotaItems[0].ComputingResourceSpec.MachineModel = "A100-fake"
	_, err = suite.cache.PreCheck(PbJobRequestToConsumerInfo(job2, quotaID))
	suite.NotNil(err)
	suite.T().Logf("%+v", err)
	suite.Equal(true, strings.Contains(err.Error(), "no physical machines found, machine model"))
	job2.QuotaItems[0].ComputingResourceSpec.MachineModel = "A100"
	job2.QuotaItems[0].Replica = 10
	job2.QuotaItems[0].ComputingResourceSpec.AcceleratorCount = 1
	_, err = suite.cache.PreCheck(PbJobRequestToConsumerInfo(job2, quotaID))
	suite.NotNil(err)
	suite.Equal(
		true,
		strings.Contains(err.Error(), "the requested AcceleratorCount exceeds the queue's capability quota."),
	)

	p, err := suite.cache.GetPhysicalMachine("A100")
	suite.Nil(err)
	suite.Equal(true, reflect.DeepEqual(physicalMachines[0], p))
	p, err = suite.cache.GetPhysicalMachine("A100")
	suite.Nil(err)
	suite.T().Logf("physicalMachine %v", p)
	suite.T().Logf("physicalMachine %v", physicalMachines[0])
	suite.Equal(true, reflect.DeepEqual(physicalMachines[0], p))
	suite.Equal("nvidia.com/gpu", physicalMachines[0].AcceleratorResourceName)
	_, err = suite.cache.GetPhysicalMachine("A100-2")
	suite.NotNil(err)
	suite.Equal(true, strings.Contains(err.Error(), "no physical machines found"))
}

func (suite *ComputingQuotaCacheSuite) TestComputingSum() {
	quotaID := types.NewUUID()
	totalQuota := api.PriorityComputingQuotaMap{}
	totalQuota[api.High] = api.ComputingQuotaMap{}
	totalQuota[api.High]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         api.High,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	totalQuota[api.Guaranteed] = api.ComputingQuotaMap{}
	totalQuota[api.Guaranteed]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 16,
			CpuCores:         160,
			HostMemMiB:       1600,
		},
	}
	totalQuota[api.NonGuaranteed] = api.ComputingQuotaMap{}
	totalQuota[api.NonGuaranteed]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         api.NonGuaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	used := api.PriorityComputingQuotaMap{}
	used[api.NonGuaranteed] = api.ComputingQuotaMap{}
	used[api.NonGuaranteed]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         api.NonGuaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 4,
			CpuCores:         40,
			HostMemMiB:       400,
		},
	}
	available := CalculateAvailableQuota(totalQuota, used)
	suite.Equal(available[api.NonGuaranteed]["A100"].AcceleratorCount, int32(20))
}
