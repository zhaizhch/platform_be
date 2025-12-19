package types

// Environment variable names
const (
	EnvDLTrainCode               = "DL_TRAIN_CODE"
	EnvDLJobRole                 = "DL_JOB_ROLE"
	EnvDLJobParams               = "DL_JOB_PARAMS"
	EnvDLUserCmd                 = "DL_USER_CMD"
	EnvDLWorkDir                 = "DL_WORK_DIR"
	EnvVLLMWorkerMultiProcMethod = "VLLM_WORKER_MULTIPROC_METHOD"
	EnvTFUseLegacyKeras          = "TF_USE_LEGACY_KERAS"
	EnvCodeSSLIgnore             = "DL_CODE_SSL_IGNORE"
	EnvDLCodeBranch              = "DL_CODE_BRANCH"
)

// Default values
const (
	DefaultDLTrainCode               = "BUILTIN-TRAINING"
	DefaultVLLMWorkerMultiProcMethod = "spawn"
	DefaultGpuMemoryUtilization      = 0.9
	DefaultMaxTokens                 = 2048
	DefaultTFUseLegacyKeras          = "1"
	DefaultDeepspeedStage            = 3
	DefaultTrainMicroBatchSizePerGpu = "auto"
	DefaultTrue                      = "true"
)

// JSON parameter keys for DL_JOB_PARAMS
const (
	ParamGpuMemoryUtilization = "gpu_memory_utilization"
	ParamInputPath            = "input_path"
	ParamMaxTokens            = "max_tokens"
	ParamOutputPath           = "output_path"
	ParamParams               = "params"
	ParamSamplingParams       = "sampling_params"
	ParamSystemPrompt         = "system_prompt"
	ParamUserPrompt           = "user_prompt"
	ParamOutputSuffix         = "_exported"
)
