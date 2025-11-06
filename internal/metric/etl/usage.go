package etl

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/metric/db"
	"gitlab.bjuci.io/platform-be/internal/metric/helper"
	"gitlab.bjuci.io/platform-be/internal/metric/model"
)

// Usage ETL.
func Usage() {
	now := time.Now()
	scrapeFromQuota(now)
	scrapeFromPrometheus(now)
	sumUp(now)
}

// Scrapes allocations for platform, organization, project and queue scopes.
func scrapeFromQuota(now time.Time) {
	query := "id, quota_id, machine_model, priority, accelerator_count, cpu_cores, host_mem_mib"
	db.From[_QuotaItem]().Select(query).FindInBatches(func(raws []_QuotaItem) {
		owners := helper.Mapify[string](db.From[_QuotaOwner]().Pluck("quota_id", "owner_id"))
		scopeIDs := helper.Mapify[int32](model.Scopes().Wherekv("code", helper.Values(owners)).Pluck("code", "id"))
		machineCodes := helper.Map(raws, func(i int) string { return raws[i].MachineModel })
		machineIDs := helper.Mapify[int32](model.Machines().Wherekv("code", machineCodes).Pluck("code", "id"))
		priorityCodes := helper.Map(raws, func(i int) string { return raws[i].Priority })
		priorityIDs := helper.Mapify[int32](model.Priorities().Wherekv("code", priorityCodes).Pluck("code", "id"))
		usages := make([]model.Usage, 0, len(raws))
		for i := range raws {
			if usage := raws[i].toUsage(now, owners, scopeIDs, machineIDs, priorityIDs); usage != nil {
				usages = append(usages, *usage)
			}
		}
		if len(usages) > 0 {
			db.Metric().Save(usages)
		}
	})
}

// Scrapes allocations and usages for job scopes.
func scrapeFromPrometheus(now time.Time) {
	podData := etlFromPrometheus()
	db.From[_Job]().Select("id", "job_quota_request_detail").FindInBatches(func(raws []_Job) {
		jobCodes := helper.Map(raws, func(i int) string { return raws[i].ID.String() })
		scopeIDs := helper.Mapify[int32](model.Scopes().Wherekv("code", jobCodes).Pluck("code", "id"))
		machineCodes := slices.Concat(helper.Map(raws, func(i int) []string { return raws[i].machineCodes() })...)
		machineIDs := helper.Mapify[int32](model.Machines().Wherekv("code", machineCodes).Pluck("code", "id"))
		priorityCodes := slices.Concat(helper.Map(raws, func(i int) []string { return raws[i].priorityCodes() })...)
		priorityIDs := helper.Mapify[int32](model.Priorities().Wherekv("code", priorityCodes).Pluck("code", "id"))
		rawPods := db.From[_Pod]().Wherekv("job_id", jobCodes).Select("name", "job_id").Take()
		jobData := _Data{}
		for i := range rawPods {
			scopeID := scopeIDs[rawPods[i].JobID.String()]
			if _, ok := jobData[scopeID]; !ok {
				jobData[scopeID] = map[string]float64{}
			}
			for target, value := range podData[rawPods[i].Name] {
				jobData[scopeID][target] += value // FIXME: Sum up pods data for every job CURRENTLY
			}
		}
		usages := slices.Concat(helper.Map(raws, func(i int) []model.Usage {
			return raws[i].toUsages(now, scopeIDs, machineIDs, priorityIDs, jobData)
		})...)
		if len(usages) > 0 {
			db.Metric().Save(usages)
		}
	})
}

// Sums up allocations & usages from job to parent scopes.
func sumUp(now time.Time) {
	levels := []model.LevelEnum{model.JOB, model.QUEUE, model.PROJECT, model.ORGANIZATION}
	sql := `
		UPDATE metric_usages
		SET
			used_cpu_core_num = t.used_cpu_core_num,
			used_mem_size = t.used_mem_size,
			used_gpu_num = t.used_gpu_num,
			used_gpu_mem_size = t.used_gpu_mem_size,
			sub_cpu_core_num = t.sub_cpu_core_num,
			sub_mem_size = t.sub_mem_size,
			sub_gpu_num = t.sub_gpu_num,
			sub_gpu_mem_size = t.sub_gpu_mem_size
		FROM (
			SELECT
				metric_usages.created_at, metric_scopes.scope_id, metric_usages.machine_id, metric_usages.priority_id,
				sum(used_cpu_core_num) used_cpu_core_num,
				sum(used_mem_size) used_mem_size,
				sum(used_gpu_num) used_gpu_num,
				sum(used_gpu_mem_size) used_gpu_mem_size,
				sum(cpu_core_num) sub_cpu_core_num,
				sum(mem_size) sub_mem_size,
				sum(gpu_num) sub_gpu_num,
				sum(gpu_mem_size) sub_gpu_mem_size
			FROM metric_scopes
			JOIN metric_usages ON metric_scopes.id = metric_usages.scope_id
			WHERE metric_scopes.level = ? AND metric_usages.created_at = ?
			GROUP BY 1, 2, 3, 4
		) t
		WHERE metric_usages.created_at = t.created_at
		AND metric_usages.scope_id = t.scope_id
		AND metric_usages.machine_id = t.machine_id
		AND metric_usages.priority_id = t.priority_id
	`
	helper.Each(levels, func(i int) { db.Metric().Exec(sql, levels[i], now) })
	sql = `
		UPDATE metric_usages
		SET
			leaf_cpu_core_num = cpu_core_num,
			leaf_mem_size = mem_size,
			leaf_gpu_num = gpu_num,
			leaf_gpu_mem_size = gpu_mem_size
		FROM metric_scopes
		WHERE metric_scopes.id = metric_usages.scope_id AND metric_scopes.level = ? AND metric_usages.created_at = ?
	`
	db.Metric().Exec(sql, model.JOB, now)
	sql = `
		UPDATE metric_usages
		SET
			leaf_cpu_core_num = t.leaf_cpu_core_num,
			leaf_mem_size = t.leaf_mem_size,
			leaf_gpu_num = t.leaf_gpu_num,
			leaf_gpu_mem_size = t.leaf_gpu_mem_size
		FROM (
			SELECT
				metric_usages.created_at, metric_scopes.scope_id, metric_usages.machine_id, metric_usages.priority_id,
				sum(leaf_cpu_core_num) leaf_cpu_core_num,
				sum(leaf_mem_size) leaf_mem_size,
				sum(leaf_gpu_num) leaf_gpu_num,
				sum(leaf_gpu_mem_size) leaf_gpu_mem_size
			FROM metric_scopes
			JOIN metric_usages ON metric_scopes.id = metric_usages.scope_id
			WHERE metric_scopes.level = ? AND metric_usages.created_at = ?
			GROUP BY 1, 2, 3, 4
		) t
		WHERE metric_usages.created_at = t.created_at
		AND metric_usages.scope_id = t.scope_id
		AND metric_usages.machine_id = t.machine_id
		AND metric_usages.priority_id = t.priority_id
	`
	helper.Each(levels, func(i int) { db.Metric().Exec(sql, levels[i], now) })
}

func etlFromPrometheus() _Data {
	targetQueries := map[string][]string{
		"gpu_num":      {"DCGM_FI_DEV_GPU_UTIL", "IXGPU_GPU_UTILIZATION_RATES"},
		"gpu_mem_size": {"DCGM_FI_DEV_MEM_COPY_UTIL", "IXGPU_MEMORY_UTILIZATION_RATES"},
		"cpu_core_num": {"rate(container_cpu_usage_seconds_total[1m])"},
		"mem_size":     {"container_memory_working_set_bytes"},
	}
	targets := helper.Keys(targetQueries)
	data := _Data{}
	for i := range targets {
		target := targets[i]
		queries := targetQueries[target]
		for i := range queries {
			body := getFromPrometheus(queries[i])
			if body == nil {
				continue
			}
			results := (*helper.ParseJSON(body, &helper.M{}))["data"].(helper.M)["result"].([]any)
			for j := range results {
				result := results[j].(helper.M)
				if podName, ok := result["metric"].(helper.M)["pod"].(string); ok {
					if _, ok := data[podName]; !ok {
						data[podName] = map[string]float64{}
					}
					if value, err := strconv.ParseFloat(result["value"].([]any)[1].(string), 64); err == nil {
						data[podName][target] += value // FIXME: Sum up queries data for every pod CURRENTLY
					}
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
		_gpuMemSizes = helper.Mapify[int64](sizes)
	}
	return _gpuMemSizes
}

type _IDMap = map[string]int32

type _Data = map[any]map[string]float64

func getFromPrometheus(query string) []byte {
	baseURL := env.GetEnvOrDefault("PROMETHEUS_BASE_URL", "http://localhost:9090")
	url := fmt.Sprintf("%s/api/v1/query?%s", baseURL, url.Values{"query": {query}}.Encode())
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			return
		}
	}()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil
	}
	return body
}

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

func (job *_Job) toUsages(
	now time.Time,
	scopeIDs _IDMap,
	machineIDs _IDMap,
	priorityIDs _IDMap,
	jobData _Data,
) []model.Usage {
	usages := make([]model.Usage, 0, len(job.JobQuotaRequestDetail.QuotaItems))
	scopeID := scopeIDs[job.ID.String()]
	for i := range job.JobQuotaRequestDetail.QuotaItems {
		item := job.JobQuotaRequestDetail.QuotaItems[i]
		machineID := machineIDs[item.MachineModel]
		priorityID := priorityIDs[item.Priority]
		if scopeID == 0 || machineID == 0 || priorityID == 0 {
			continue
		}
		totalGpuNum := item.Replica * item.AcceleratorCount
		totalGpuMemSize := int64(item.Replica) * int64(item.AcceleratorCount) * gpuMemSizes()[item.MachineModel]
		usages = append(usages, model.Usage{
			Basefact:       model.Basefact{CreatedAt: now},
			ScopeID:        scopeID,
			MachineID:      machineID,
			PriorityID:     priorityID,
			CPUCoreNum:     item.Replica * item.CPUCores,
			MemSize:        int64(item.Replica) * item.HostMemMiB * int64(math.Pow(2, 20)),
			GpuNum:         totalGpuNum,
			GpuMemSize:     totalGpuMemSize,
			UsedCPUCoreNum: jobData[scopeID]["cpu_core_num"],
			UsedMemSize:    jobData[scopeID]["mem_size"],
			UsedGpuNum:     jobData[scopeID]["gpu_num"] / 100 * float64(totalGpuNum),
			UsedGpuMemSize: jobData[scopeID]["gpu_mem_size"] / 100 * float64(totalGpuMemSize),
		})
	}
	return usages
}
