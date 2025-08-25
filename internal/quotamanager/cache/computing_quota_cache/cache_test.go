package computing_quota_cache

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
		&api.PhysicalMachine{
			MachineModel:            "A100",
			MachineCount:            100,
			AcceleratorResourceName: "nvidia.com/gpu",
			AcceleratorModel:        "A100",
			AcceleratorCount:        8,
			CPUCores:                160,
			HostMemMiB:              1600,
			CpuCoresLimit:           160,
			HostMemMibLimit:         1600,
			CreatorID:               1001,
		},
		&api.PhysicalMachine{
			MachineModel:            "V100",
			MachineCount:            100,
			AcceleratorResourceName: "nvidia.com/gpu",
			AcceleratorModel:        "V100",
			AcceleratorCount:        8,
			CPUCores:                160,
			HostMemMiB:              1600,
			CpuCoresLimit:           160,
			HostMemMibLimit:         1600,
			CreatorID:               1001,
		},
	}
	err := suite.DB().CreateInBatches(physicalMachines, 10).Error
	suite.Nil(err)
	quotaID := types.NewUUID()
	quotaItems := make(api.PriorityComputingQuotaMap)
	quotaItems["high"] = make(api.ComputingQuotaMap)
	quotaItems["high"]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         "high",
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	quotaItems["high"]["V100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         "high",
			MachineModel:     "V100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	quotaItems["medium"] = make(api.ComputingQuotaMap)
	quotaItems["medium"]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         "medium",
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	quotaItems["medium"]["V100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         "medium",
			MachineModel:     "V100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	quotaItems["low"] = make(api.ComputingQuotaMap)
	quotaItems["low"]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         "low",
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	quotaItems["low"]["V100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID,
			Priority:         "low",
			MachineModel:     "V100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	suite.cache.UpdateTotalQuotaOfQueue(quotaID, quotaItems)

	totalQuota := suite.cache.GetTotalQuota()
	suite.Equal(true, reflect.DeepEqual(quotaItems, totalQuota[quotaID]))

	job := &pbcommon.JobQuotaRequestDetail{
		QuotaItems: []*pbcommon.ComputingQuotaItem{
			&pbcommon.ComputingQuotaItem{
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 1,
					CpuCores:         10,
					HostMemMib:       100,
				},
				QuotaId:  quotaID.String(),
				Replica:  2,
				Priority: "high",
			},
		},
		SubJobCount: 2,
		QuotaId:     quotaID.String(),
		JobId:       types.NewUUID().String(),
		Priority:    "high",
	}

	_, err = suite.cache.PreCheck(PbJobRequestToConsumerInfo(job))
	suite.Nil(err)
	err = suite.cache.PutJobQuota(job)
	suite.NoError(err)
	usedQuota := suite.cache.GetUsedQuota()
	suite.T().Logf("%+v", usedQuota[quotaID]["high"]["A100"].QuotaComputingItem)
	suite.Equal(int32(4), usedQuota[quotaID]["high"]["A100"].AcceleratorCount)
	suite.Equal(int32(40), usedQuota[quotaID]["high"]["A100"].CpuCores)
	suite.Equal(int64(400), usedQuota[quotaID]["high"]["A100"].HostMemMiB)
	// duplicate job should not change the used quota
	err = suite.cache.PutJobQuota(job)
	suite.NoError(err)
	usedQuota = suite.cache.GetUsedQuota()
	suite.T().Logf("%+v", usedQuota[quotaID]["high"]["A100"].QuotaComputingItem)
	suite.Equal(int32(4), usedQuota[quotaID]["high"]["A100"].AcceleratorCount)
	suite.Equal(int32(40), usedQuota[quotaID]["high"]["A100"].CpuCores)
	suite.Equal(int64(400), usedQuota[quotaID]["high"]["A100"].HostMemMiB)
	// scale job from 2 sub-jobs to 1 sub-job
	job.SubJobCount = 1
	err = suite.cache.PutJobQuota(job)
	suite.NoError(err)
	usedQuota = suite.cache.GetUsedQuota()
	suite.T().Logf("%+v", usedQuota[quotaID]["high"]["A100"].QuotaComputingItem)
	suite.Equal(int32(2), usedQuota[quotaID]["high"]["A100"].AcceleratorCount)
	suite.Equal(int32(20), usedQuota[quotaID]["high"]["A100"].CpuCores)
	suite.Equal(int64(200), usedQuota[quotaID]["high"]["A100"].HostMemMiB)
	// scale job from 1 sub-job to 3 sub-jobs
	job.SubJobCount = 3
	err = suite.cache.PutJobQuota(job)
	suite.NoError(err)
	usedQuota = suite.cache.GetUsedQuota()
	suite.T().Logf("%+v", usedQuota[quotaID]["high"]["A100"].QuotaComputingItem)
	suite.Equal(int32(6), usedQuota[quotaID]["high"]["A100"].AcceleratorCount)
	suite.Equal(int32(60), usedQuota[quotaID]["high"]["A100"].CpuCores)
	suite.Equal(int64(600), usedQuota[quotaID]["high"]["A100"].HostMemMiB)
	// test insufficient quota
	job.SubJobCount = 6
	err = suite.cache.PutJobQuota(job)
	suite.NotNil(err)
	suite.T().Logf("%+v", err)
	usedQuota = suite.cache.GetUsedQuota()
	suite.T().Logf("%+v", usedQuota[quotaID]["high"]["A100"].QuotaComputingItem)
	suite.Equal(int32(6), usedQuota[quotaID]["high"]["A100"].AcceleratorCount)
	suite.Equal(int32(60), usedQuota[quotaID]["high"]["A100"].CpuCores)
	suite.Equal(int64(600), usedQuota[quotaID]["high"]["A100"].HostMemMiB)
	// test delete job
	job.SubJobCount = 0
	err = suite.cache.PutJobQuota(job)
	suite.NoError(err)
	usedQuota = suite.cache.GetUsedQuota()
	suite.Equal(true, reflect.DeepEqual(api.PriorityComputingQuotaMap{}, usedQuota[quotaID]))
	// duplicate delete job should not change the used quota
	job.SubJobCount = 0
	err = suite.cache.PutJobQuota(job)
	suite.NoError(err)
	usedQuota = suite.cache.GetUsedQuota()
	suite.Equal(true, reflect.DeepEqual(api.PriorityComputingQuotaMap{}, usedQuota[quotaID]))
	//TODO: some func for failover

	job2 := &pbcommon.JobQuotaRequestDetail{
		QuotaItems: []*pbcommon.ComputingQuotaItem{
			&pbcommon.ComputingQuotaItem{
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 10,
					CpuCores:         10,
					HostMemMib:       100,
				},
				QuotaId:  quotaID.String(),
				Replica:  2,
				Priority: "high",
			},
		},
		SubJobCount: 2,
		QuotaId:     quotaID.String(),
		JobId:       types.NewUUID().String(),
		Priority:    "high",
	}
	_, err = suite.cache.PreCheck(PbJobRequestToConsumerInfo(job2))
	suite.NotNil(err)
	suite.Equal(true, strings.Contains(err.Error(), "the requested acceleratorCount exceeds the per-node physical limit."))
	job2.QuotaItems[0].ComputingResourceSpec.MachineModel = "A100-fake"
	_, err = suite.cache.PreCheck(PbJobRequestToConsumerInfo(job2))
	suite.NotNil(err)
	suite.T().Logf("%+v", err)
	suite.Equal(true, strings.Contains(err.Error(), "no physical machines found, machine model"))
	job2.QuotaItems[0].ComputingResourceSpec.MachineModel = "A100"
	job2.SubJobCount = 5
	job2.QuotaItems[0].ComputingResourceSpec.AcceleratorCount = 1
	_, err = suite.cache.PreCheck(PbJobRequestToConsumerInfo(job2))
	suite.NotNil(err)
	suite.Equal(true, strings.Contains(err.Error(), "the requested AcceleratorCount exceeds the queue's capability quota."))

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
