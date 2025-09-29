package api

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/stretchr/testify/suite"
)

type QuotaDetailSuite struct {
	*types.DatabaseSuite
}

func TestPhysicalMachine(t *testing.T) {
	s := &QuotaDetailSuite{
		DatabaseSuite: types.NewDatabaseSuite(),
	}

	suite.Run(t, s)
}

func (suite *QuotaDetailSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
}

func (suite *QuotaDetailSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *QuotaDetailSuite) TestNewQuotaDetailByMachineModelAndPriority() {
	machineModel := "A100"
	priority := "high"
	result := NewQuotaDetailByMachineModelAndPriority(machineModel, priority)
	suite.Equal("A100", result.MachineModel)
	suite.Equal("high", result.Priority)
}

func (suite *QuotaDetailSuite) TestAdd() {
	addend1 := &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 1,
			HostMemMiB:       10,
			CpuCores:         1,
			MachineModel:     "A100",
			Priority:         "high",
		},
		QuotaOwnerBinding: QuotaOwnerBinding{},
	}
	addend2 := &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 1,
			HostMemMiB:       10,
			CpuCores:         1,
			MachineModel:     "A100",
			Priority:         "high",
		},
		QuotaOwnerBinding: QuotaOwnerBinding{},
	}
	addend1.Add(addend2)
	suite.Equal(int32(2), addend1.QuotaComputingItem.AcceleratorCount)
	suite.Equal(int64(20), addend1.QuotaComputingItem.HostMemMiB)
	suite.Equal(int32(2), addend1.QuotaComputingItem.CpuCores)

	var addend3 *ComputingQuotaDetail = nil
	addend1.Add(addend3)
	suite.Equal(int32(2), addend1.AcceleratorCount)
	suite.Equal(int64(20), addend1.HostMemMiB)

	addend4 := &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 1,
			HostMemMiB:       10,
			CpuCores:         1,
			MachineModel:     "A200",
			Priority:         "high",
		},
		QuotaOwnerBinding: QuotaOwnerBinding{},
	}

	addend1.Add(addend4)
	suite.Equal(int32(2), addend1.AcceleratorCount)
	suite.Equal(int64(20), addend1.HostMemMiB)

	addend5 := &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 1,
			HostMemMiB:       10,
			CpuCores:         1,
			MachineModel:     "A100",
			Priority:         "low",
		},
		QuotaOwnerBinding: QuotaOwnerBinding{},
	}

	addend1.Add(addend5)
	suite.Equal(int32(2), addend1.AcceleratorCount)
	suite.Equal(int64(20), addend1.HostMemMiB)
}

func (suite *QuotaDetailSuite) TestSub() {
	subtrahend1 := &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 2,
			HostMemMiB:       20,
			CpuCores:         2,
			MachineModel:     "A100",
			Priority:         "high",
		},
		QuotaOwnerBinding: QuotaOwnerBinding{},
	}
	subtrahend2 := &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 1,
			HostMemMiB:       10,
			CpuCores:         1,
			MachineModel:     "A100",
			Priority:         "high",
		},
		QuotaOwnerBinding: QuotaOwnerBinding{},
	}
	subtrahend1.Sub(subtrahend2)
	suite.Equal(int32(1), subtrahend1.QuotaComputingItem.AcceleratorCount)
	suite.Equal(int64(10), subtrahend1.QuotaComputingItem.HostMemMiB)
	suite.Equal(int32(1), subtrahend1.QuotaComputingItem.CpuCores)

	var subtrahend3 *ComputingQuotaDetail = nil
	subtrahend1.Sub(subtrahend3)
	suite.Equal(int32(1), subtrahend1.QuotaComputingItem.AcceleratorCount)
	suite.Equal(int64(10), subtrahend1.QuotaComputingItem.HostMemMiB)
	suite.Equal(int32(1), subtrahend1.QuotaComputingItem.CpuCores)

	var subtrahend4 *ComputingQuotaDetail = &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 1,
			HostMemMiB:       10,
			CpuCores:         1,
			MachineModel:     "A200",
			Priority:         "high",
		},
		QuotaOwnerBinding: QuotaOwnerBinding{},
	}
	subtrahend1.Sub(subtrahend4)
	suite.Equal(int32(1), subtrahend1.QuotaComputingItem.AcceleratorCount)
	suite.Equal(int64(10), subtrahend1.QuotaComputingItem.HostMemMiB)
	suite.Equal(int32(1), subtrahend1.QuotaComputingItem.CpuCores)

	var subtrahend5 *ComputingQuotaDetail = &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 1,
			HostMemMiB:       10,
			CpuCores:         1,
			MachineModel:     "A100",
			Priority:         "low",
		},
		QuotaOwnerBinding: QuotaOwnerBinding{},
	}
	subtrahend1.Sub(subtrahend5)
	suite.Equal(int32(1), subtrahend1.QuotaComputingItem.AcceleratorCount)
	suite.Equal(int64(10), subtrahend1.QuotaComputingItem.HostMemMiB)
	suite.Equal(int32(1), subtrahend1.QuotaComputingItem.CpuCores)
}

func (suite *QuotaDetailSuite) TestDeepCopy() {
	original := &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
			QuotaID:          types.NewUUID(),
			Priority:         "high",
			MachineModel:     "A100",
			AcceleratorCount: 2,
			CpuCores:         8,
			HostMemMiB:       16384,
			CreatorID:        1,
		},
		QuotaOwnerBinding: QuotaOwnerBinding{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
			QuotaID:        types.NewUUID(),
			OwnerID:        types.NewUUID(),
			OwnerType:      "project",
			OrganizationID: types.NewUUID(),
			ProjectID:      types.NewUUID(),
			QueueID:        types.NewUUID(),
			CreatorID:      1,
		},
	}
	now := original.DeepCopy()
	suite.NotSame(original, now)
	suite.Equal(original.QuotaComputingItem.ID, now.QuotaComputingItem.ID)
	suite.Equal(original.Priority, now.Priority)
	suite.Equal(original.MachineModel, now.MachineModel)
	suite.Equal(original.AcceleratorCount, now.AcceleratorCount)
	suite.Equal(original.CpuCores, now.CpuCores)
	suite.Equal(original.HostMemMiB, now.HostMemMiB)
	suite.Equal(original.OwnerID, now.OwnerID)
	suite.Equal(original.OwnerType, now.OwnerType)
	suite.Equal(original.OrganizationID, now.OrganizationID)
	suite.Equal(original.ProjectID, now.ProjectID)

}

func (suite *QuotaDetailSuite) TestHasEnoughResource() {
	qd := &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 1,
			HostMemMiB:       10,
			CpuCores:         1,
			MachineModel:     "A100",
			Priority:         "high",
		},
		QuotaOwnerBinding: QuotaOwnerBinding{},
	}
	request := &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 1,
			HostMemMiB:       10,
			CpuCores:         1,
			MachineModel:     "A100",
			Priority:         "high",
		},
		QuotaOwnerBinding: QuotaOwnerBinding{},
	}
	ok, n := qd.HasEnoughResource(request)
	suite.True(ok)
	suite.Nil(n)

	request.AcceleratorCount = 2
	ok, e := qd.HasEnoughResource(request)
	suite.False(ok)
	suite.Error(e)

	request = &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 1,
			HostMemMiB:       10,
			CpuCores:         1,
			MachineModel:     "A200",
			Priority:         "high",
		},
		QuotaOwnerBinding: QuotaOwnerBinding{},
	}
	ok, e = qd.HasEnoughResource(request)
	suite.False(ok)
	suite.Error(e)
	request.MachineModel = "A100"

	request.Priority = "low"
	ok, e = qd.HasEnoughResource(request)
	suite.False(ok)
	suite.Error(e)
	request.Priority = "high"

	request.CpuCores = 2
	ok, e = qd.HasEnoughResource(request)
	suite.False(ok)
	suite.Error(e)

	request.CpuCores = 0
	ok, e = qd.HasEnoughResource(request)
	suite.True(ok)
	suite.Nil(e)
	request.CpuCores = 1

	request.HostMemMiB = 20
	ok, e = qd.HasEnoughResource(request)
	suite.False(ok)
	suite.Error(e)

	request.HostMemMiB = 0
	ok, e = qd.HasEnoughResource(request)
	suite.True(ok)
	suite.Nil(e)

}

func (suite *QuotaDetailSuite) TestIsEqual() {
	qd := &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 1,
			HostMemMiB:       10,
			CpuCores:         1,
			MachineModel:     "A100",
			Priority:         "high",
		},
		QuotaOwnerBinding: QuotaOwnerBinding{},
	}
	comparator := &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 1,
			HostMemMiB:       10,
			CpuCores:         1,
			MachineModel:     "A100",
			Priority:         "high",
		},
		QuotaOwnerBinding: QuotaOwnerBinding{},
	}
	suite.True(qd.IsEqual(comparator))
	comparator.AcceleratorCount = 5
	suite.False(qd.IsEqual(comparator))

	comparator.MachineModel = "A200"
	suite.False(qd.IsEqual(comparator))

	comparator.Priority = "low"
	suite.False(qd.IsEqual(comparator))
}

func (suite *QuotaDetailSuite) TestSubComputingQuotaDetail() {
	minuend := &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 5,
			HostMemMiB:       50,
			CpuCores:         5,
			MachineModel:     "A100",
			Priority:         "high",
		},
	}
	subtrahend := &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			AcceleratorCount: 2,
			HostMemMiB:       20,
			CpuCores:         2,
			MachineModel:     "A100",
			Priority:         "high",
		},
	}
	result := SubComputingQuotaDetail(minuend, subtrahend)
	suite.Equal(int32(3), result.AcceleratorCount)
	suite.Equal(int64(30), result.HostMemMiB)
	suite.Equal(int32(3), result.CpuCores)
}

func (suite *QuotaDetailSuite) TestPbQuotaItemToQuotaDetail() {
	quotaItem := &pbcommon.ComputingQuotaItem{
		ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
			MachineModel:     "A100",
			AcceleratorCount: 2,
			CpuCores:         4,
			HostMemMib:       16000,
		},
		Replica:  int32(2),
		Priority: "high",
	}
	detail := PbQuotaItemToQuotaDetail(quotaItem, "high")
	suite.Equal(int32(4), detail.AcceleratorCount)
	suite.Equal(int64(32000), detail.HostMemMiB)
	suite.Equal(int32(8), detail.CpuCores)
	suite.Equal("A100", detail.MachineModel)
	suite.Equal("high", detail.Priority)

}

func (suite *QuotaDetailSuite) TestPbQuotaItemsToQuotaDetails() {
	quotaItems := []*pbcommon.ComputingQuotaItem{
		&pbcommon.ComputingQuotaItem{
			ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
				MachineModel:     "A100",
				CpuCores:         4,
				HostMemMib:       16000,
				AcceleratorCount: 2,
			},
		},
		&pbcommon.ComputingQuotaItem{
			ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
				MachineModel:     "A100",
				CpuCores:         2,
				HostMemMib:       32000,
				AcceleratorCount: 1,
			},
		},
	}
	quotaDetailList := PbQuotaItemsToQuotaDetails(quotaItems, "high")
	suite.Len(quotaDetailList, 2)
	suite.Equal("A100", quotaDetailList[0].MachineModel)
	suite.Equal("A100", quotaDetailList[1].MachineModel)
}

func (suite *QuotaDetailSuite) TestQuotaDetailList_ToPriorityComputingResourceMap() {
	qdl := &QuotaDetailList{
		&ComputingQuotaDetail{
			QuotaComputingItem: QuotaComputingItem{
				AcceleratorCount: 1,
				HostMemMiB:       10,
				CpuCores:         1,
				MachineModel:     "A200",
				Priority:         "high",
			},
			QuotaOwnerBinding: QuotaOwnerBinding{},
		},
		&ComputingQuotaDetail{
			QuotaComputingItem: QuotaComputingItem{
				AcceleratorCount: 2,
				HostMemMiB:       20,
				CpuCores:         2,
				MachineModel:     "A100",
				Priority:         "high",
			},
			QuotaOwnerBinding: QuotaOwnerBinding{},
		},
	}
	par := qdl.ToPriorityComputingResourceMap()
	suite.Equal(int32(2), par["high"]["A100"].AcceleratorCount)
	suite.Equal(int64(20), par["high"]["A100"].HostMemMiB)
	suite.Equal(int32(2), par["high"]["A100"].CpuCores)
	suite.Equal(int32(1), par["high"]["A200"].AcceleratorCount)
	suite.Equal(int64(10), par["high"]["A200"].HostMemMiB)
	suite.Equal(int32(1), par["high"]["A200"].CpuCores)
}

func (suite *QuotaDetailSuite) TestComputingQuotaItemList_ToPriorityComputingResourceMap() {
	qil := &ComputingQuotaItemList{
		&QuotaComputingItem{
			AcceleratorCount: 2,
			HostMemMiB:       20,
			CpuCores:         2,
			MachineModel:     "A200",
			Priority:         "high",
		},
		&QuotaComputingItem{
			AcceleratorCount: 3,
			HostMemMiB:       30,
			CpuCores:         3,
			MachineModel:     "A100",
			Priority:         "high",
		},
	}
	par := qil.ToPriorityComputingResourceMap()
	suite.Equal(int32(3), par["high"]["A100"].QuotaComputingItem.AcceleratorCount)
	suite.Equal(int32(3), par["high"]["A100"].QuotaComputingItem.CpuCores)
	suite.Equal(int64(30), par["high"]["A100"].QuotaComputingItem.HostMemMiB)
	suite.Equal(int32(2), par["high"]["A200"].AcceleratorCount)
	suite.Equal(int64(20), par["high"]["A200"].HostMemMiB)
	suite.Equal(int32(2), par["high"]["A200"].CpuCores)
}
