package etl

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/db"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/report/model"
	"gitlab.bjuci.io/platform-be/internal/report/prometheus"
)

// Usage ETL.
func Usage() {
	now := time.Now()
	scrapeFromQuota(now)
	scrapeFromPrometheus(now)
	sumUp(now)
}

var tempPriorities = map[string]string{
	api.High:          types.High,
	api.Guaranteed:    types.Medium,
	api.NonGuaranteed: types.Low,
}

// Scrapes allocations for platform, organization, project and queue scopes.
func scrapeFromQuota(now time.Time) {
	query := "id, quota_id, machine_model, priority, accelerator_count, cpu_cores, host_mem_mib"
	db.From[_QuotaItem]().Where("deleted_at IS NULL").Select(query).FindInBatches(func(raws []_QuotaItem) {
		for i := range raws {
			raws[i].Priority = tempPriorities[raws[i].Priority] // Temporarily map guaranteed to medium
		}
		owners := util.Mapify[string](db.From[_QuotaOwner]().Pluck("quota_id", "owner_id"))
		scopeIDs := util.Mapify[int32](model.Scopes().Wherekv("code", util.Values(owners)).Pluck("code", "id"))
		machineCodes := util.Map(raws, func(i int) string { return raws[i].MachineModel })
		machineIDs := util.Mapify[int32](model.Machines().Wherekv("code", machineCodes).Pluck("code", "id"))
		priorityCodes := util.Map(raws, func(i int) string { return raws[i].Priority })
		priorityIDs := util.Mapify[int32](model.Priorities().Wherekv("code", priorityCodes).Pluck("code", "id"))
		usages := make([]model.Usage, 0, len(raws))
		for i := range raws {
			if usage := raws[i].toUsage(now, owners, scopeIDs, machineIDs, priorityIDs); usage != nil {
				usages = append(usages, *usage)
			}
		}
		if len(usages) > 0 {
			db.Report().Create(usages)
		}
	})
	sql := `
		UPDATE report_usages
		SET
			cpu_core_num = cpu_core_num - high_cpu_core_num,
			mem_size = mem_size - high_mem_size,
			gpu_num = gpu_num - high_gpu_num,
			gpu_mem_size = gpu_mem_size - high_gpu_mem_size
		FROM (
			SELECT
				scope_id, machine_id,
				cpu_core_num high_cpu_core_num,
				mem_size high_mem_size,
				gpu_num high_gpu_num,
				gpu_mem_size high_gpu_mem_size
			FROM report_usages
			WHERE priority_id = ? AND created_at = ?
		) t
		WHERE report_usages.created_at = ?
		AND report_usages.scope_id = t.scope_id
		AND report_usages.machine_id = t.machine_id
		AND report_usages.priority_id = ?
	` // Finally make medium = guaranteed - high
	db.Report().Exec(sql, model.PriorityID(types.High), now, now, model.PriorityID(types.Medium))
}

// activeJobStates is a list of job states that are responsible for quota-in-use.
var activeJobStates = []domain.JobState{
	domain.JobStateScheduled,
	domain.JobStateStarting,
	domain.JobStateRunning,
	domain.JobStateStopping,
}

// Scrapes allocations and usages for job scopes.
func scrapeFromPrometheus(now time.Time) {
	podData := etlFromPrometheus()
	query := "id, priority, job_quota_request_detail"
	db.From[_Job]().Wherekv("state", activeJobStates).Select(query).FindInBatches(func(raws []_Job) {
		jobCodes := util.Map(raws, func(i int) string { return raws[i].ID.String() })
		scopeIDs := util.Mapify[int32](model.Scopes().Wherekv("code", jobCodes).Pluck("code", "id"))
		machineCodes := slices.Concat(util.Map(raws, func(i int) []string { return raws[i].machineCodes() })...)
		machineIDs := util.Mapify[int32](model.Machines().Wherekv("code", machineCodes).Pluck("code", "id"))
		priorityCodes := slices.Concat(util.Map(raws, func(i int) []string { return raws[i].priorityCodes() })...)
		priorityIDs := util.Mapify[int32](model.Priorities().Wherekv("code", priorityCodes).Pluck("code", "id"))
		rawPods := db.From[_Pod]().Wherekv("job_id", jobCodes).Select("name", "job_id").Take()
		jobData := _Data{}
		for i := range rawPods {
			scopeID := scopeIDs[rawPods[i].JobID.String()]
			if _, ok := jobData[scopeID]; !ok {
				jobData[scopeID] = map[string]float64{}
			}
			for target, value := range podData[rawPods[i].Name] {
				jobData[scopeID][target] += value
			}
		}
		usages := []*model.Usage{}
		for i := range raws {
			if usage := raws[i].toUsage(now, scopeIDs, machineIDs, priorityIDs, jobData); usage != nil {
				usages = append(usages, usage)
			}
		}
		if len(usages) > 0 {
			db.Report().Create(usages)
		}
	})
}

// Sums up allocations & usages from job to parent scopes.
func sumUp(now time.Time) {
	levels := []model.LevelEnum{model.JOB, model.QUEUE, model.PROJECT, model.ORGANIZATION}
	sql := `
		UPDATE report_usages
		SET
			used_cpu_core_num = t.used_cpu_core_num,
			used_mem_size = t.used_mem_size,
			used_gpu_num = t.used_gpu_num,
			used_gpu_mem_size = t.used_gpu_mem_size,
			leaf_cpu_core_num = t.leaf_cpu_core_num,
			leaf_mem_size = t.leaf_mem_size,
			leaf_gpu_num = t.leaf_gpu_num,
			leaf_gpu_mem_size = t.leaf_gpu_mem_size
		FROM (
			SELECT
				report_scopes.scope_id, report_usages.machine_id, report_usages.priority_id,
				sum(used_cpu_core_num) used_cpu_core_num,
				sum(used_mem_size) used_mem_size,
				sum(used_gpu_num) used_gpu_num,
				sum(used_gpu_mem_size) used_gpu_mem_size,
				sum(leaf_cpu_core_num) leaf_cpu_core_num,
				sum(leaf_mem_size) leaf_mem_size,
				sum(leaf_gpu_num) leaf_gpu_num,
				sum(leaf_gpu_mem_size) leaf_gpu_mem_size
			FROM report_scopes
			JOIN report_usages ON report_scopes.id = report_usages.scope_id
			WHERE report_scopes.level = ? AND report_usages.created_at = ?
			GROUP BY 1, 2, 3
		) t
		WHERE report_usages.created_at = ?
		AND report_usages.scope_id = t.scope_id
		AND report_usages.machine_id = t.machine_id
		AND report_usages.priority_id = t.priority_id
	`
	util.Each(levels, func(i int) { db.Report().Exec(sql, levels[i], now, now) })
}

func etlFromPrometheus() _Data {
	targetQueries := map[string][]string{
		"gpu_num":      {"DCGM_FI_DEV_GPU_UTIL / 100", "ix_gpu_utilization / 100"},
		"gpu_mem_size": {"DCGM_FI_DEV_FB_USED * 1024 * 1024", "ix_mem_used * 1024 * 1024"},
		"cpu_core_num": {"irate(container_cpu_usage_seconds_total{image=''}[1m])"},
		"mem_size":     {"container_memory_working_set_bytes{image=''}"},
	}
	targets := util.Keys(targetQueries)
	data := _Data{}
	for i := range targets {
		target := targets[i]
		queries := targetQueries[target]
		for i := range queries {
			query := fmt.Sprintf("sum(%s) by (pod)", queries[i]) // Sum up pods data for corresponding jobs
			results := prometheus.SimpleQuery(query, nil)
			for _, result := range results {
				resultMetric, _ := result["metric"].(util.M)
				podName, _ := resultMetric["exported_pod"].(string) // ix-exporter
				if podName == "" {
					podName, _ = resultMetric["pod"].(string) // dcgm-exporter
				}
				if podName == "" {
					continue
				}
				if _, ok := data[podName]; !ok {
					data[podName] = map[string]float64{}
				}
				resultValue, _ := result["value"].([]any)
				if len(resultValue) < 2 {
					continue
				}
				stringValue, _ := resultValue[1].(string)
				if value, err := strconv.ParseFloat(stringValue, 64); err == nil {
					data[podName][target] = value
				}
			}
		}
	}
	return data
}

var _gpuMemSizes map[string]int64

func gpuMemSizes() map[string]int64 {
	if _gpuMemSizes == nil {
		sizes := db.From[_Machine]().Pluck("machine_model", "device_mem_gib * pow(2, 30)::bigint")
		_gpuMemSizes = util.Mapify[int64](sizes)
	}
	return _gpuMemSizes
}

type _IDMap = map[string]int32

type _Data = map[any]map[string]float64

func (item *_QuotaItem) toUsage(
	now time.Time,
	owners map[string]string,
	scopeIDs _IDMap,
	machineIDs _IDMap,
	priorityIDs _IDMap,
) *model.Usage {
	scopeID := scopeIDs[owners[item.QuotaID.String()]]
	machineID := machineIDs[item.MachineModel]
	priorityID := priorityIDs[item.Priority]
	if scopeID == 0 || machineID == 0 || priorityID == 0 {
		return nil
	}
	return &model.Usage{
		Basefact:   model.Basefact{CreatedAt: now},
		ScopeID:    scopeID,
		MachineID:  machineID,
		PriorityID: priorityID,
		CPUCoreNum: item.CPUCores,
		MemSize:    item.HostMemMiB * int64(math.Pow(2, 20)),
		GpuNum:     item.AcceleratorCount,
		GpuMemSize: int64(item.AcceleratorCount) * gpuMemSizes()[item.MachineModel],
	}
}

func (job *_Job) toUsage(
	now time.Time,
	scopeIDs _IDMap,
	machineIDs _IDMap,
	priorityIDs _IDMap,
	jobData _Data,
) *model.Usage {
	quotaItems := job.JobQuotaRequestDetail.QuotaItems
	if len(quotaItems) == 0 {
		return nil
	}
	scopeID := scopeIDs[job.ID.String()]
	machineID := machineIDs[quotaItems[0].MachineModel] // Just grab one since the parent has only one machine model
	priorityID := priorityIDs[job.Priority]
	if scopeID == 0 || machineID == 0 || priorityID == 0 {
		return nil
	}
	cpuCoreNum, memSize, gpuNum, gpuMemSize := int32(0), int64(0), int32(0), int64(0)
	for i := range quotaItems {
		item := quotaItems[i]
		cpuCoreNum += item.Replica * item.CPUCores
		memSize += int64(item.Replica) * item.HostMemMiB * int64(math.Pow(2, 20))
		gpuNum += item.Replica * item.AcceleratorCount
		gpuMemSize += int64(item.Replica) * int64(item.AcceleratorCount) * gpuMemSizes()[item.MachineModel]
	}
	return &model.Usage{
		Basefact:       model.Basefact{CreatedAt: now},
		ScopeID:        scopeID,
		MachineID:      machineID,
		PriorityID:     priorityID,
		CPUCoreNum:     cpuCoreNum,
		MemSize:        memSize,
		GpuNum:         gpuNum,
		GpuMemSize:     gpuMemSize,
		UsedCPUCoreNum: jobData[scopeID]["cpu_core_num"],
		UsedMemSize:    jobData[scopeID]["mem_size"],
		UsedGpuNum:     jobData[scopeID]["gpu_num"],
		UsedGpuMemSize: jobData[scopeID]["gpu_mem_size"],
		LeafCPUCoreNum: cpuCoreNum,
		LeafMemSize:    memSize,
		LeafGpuNum:     gpuNum,
		LeafGpuMemSize: gpuMemSize,
	}
}
