package business

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	batchv1 "k8s.io/api/batch/v1"
	"sigs.k8s.io/yaml"
)

var (
	factoryOnce sync.Once
	factory     *runtime.FactoryWithAdapter
	factoryErr  error
)

// getFactory 获取单例工厂实例
func getFactory() (*runtime.FactoryWithAdapter, error) {
	factoryOnce.Do(func() {
		factory, factoryErr = runtime.NewFactoryWithAdapter("./template")
	})
	return factory, factoryErr
}

// BuildPreprocessK8sJob 构建预处理任务的K8s Job对象
func BuildPreprocessK8sJob(
	ctx context.Context,
	jobCtx *PreprocessK8sJobCreationContext,
) (*batchv1.Job, error) {
	log := trace.GetLogger(ctx)
	// 构建参数
	params := buildPreprocessJobParams(jobCtx)

	// 获取运行时工厂实例
	factory, err := getFactory()
	if err != nil {
		return nil, fmt.Errorf("failed to get runtime factory: %w", err)
	}

	// 渲染模版
	jobBytes, err := factory.GetTemplateBytes("preprocess-job/preprocess_job_default", params)
	if err != nil {
		return nil, fmt.Errorf("failed to generate job template: %w", err)
	}

	// 调试：打印生成的YAML内容
	log.Debugf("Generated job YAML content:\n%s", string(jobBytes))

	// 将YAML转换为JSON
	jsonBytes, err := yaml.YAMLToJSON(jobBytes)
	if err != nil {
		// 更详细的错误信息
		return nil, fmt.Errorf("failed to convert YAML to JSON: %w\nYAML content: %s", err, string(jobBytes))
	}

	// 解析Job对象
	var job batchv1.Job
	if err := json.Unmarshal(jsonBytes, &job); err != nil {
		return nil, fmt.Errorf("failed to unmarshal job: %w", err)
	}

	return &job, nil
}

// getCPUCountFromRequest 从请求中获取CPU核数
func getCPUCountFromRequest(computingQuota *pbcommon.ComputingQuotaItem) int {
	// 从请求中解析CPU核数，如果未指定则默认为1
	if computingQuota != nil && computingQuota.ComputingResourceSpec != nil {
		// 获取CPU核心数
		CpuCores := int(computingQuota.ComputingResourceSpec.CpuCores) //nolint:revive // protobuf field name
		if CpuCores > 0 {
			return CpuCores
		}
	}

	// 默认返回1核
	return 1
}

// buildPreprocessJobParams 构建预处理任务的参数
func buildPreprocessJobParams(
	cTxc *PreprocessK8sJobCreationContext,
) map[string]any {
	// 从请求中获取CPU核数
	CpuCores := getCPUCountFromRequest(cTxc.ComputingQuota) //nolint:revive // protobuf field name

	// 计算内存（基于CPU核数，每核1GB）
	memoryGB := CpuCores

	// 构建参数映射
	params := map[string]any{
		"preprocess_id":   cTxc.PreprocessJobID.String(),
		"organization_id": cTxc.OrgID.String(),
		"project_id":      cTxc.ProjID.String(),
		"user_id":         fmt.Sprintf("%d", cTxc.UserID),
		"dataset_id":      cTxc.OriginalDatasetID.String(),
		"version_id":      cTxc.OriginalVersionID.String(),
		"input_path":      cTxc.InputPath,
		"output_path":     cTxc.OutputPath,
		"soft_link_path":  cTxc.SoftLinkPath,
		"format":          string(cTxc.OriginalDataset.Dataset.Format),
		"category":        string(cTxc.OriginalDataset.Dataset.Category),
		"purpose":         cTxc.OriginalDataset.Dataset.Purpose,
		"cpu_cores":       fmt.Sprintf("%d", CpuCores),
		"memory_gb":       fmt.Sprintf("%d", memoryGB),
	}

	return params
}
