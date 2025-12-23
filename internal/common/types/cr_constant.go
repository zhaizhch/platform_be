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
	EnvDLPersonalDriveEndpoint   = "DL_PERSONAL_DRIVE_ENDPOINT_URL"
	EnvAwsAccessKeyID            = "AWS_ACCESS_KEY_ID"
	// EnvAwsSecretAccessKey is the environment variable name to access the actual credential value,
	// which should be provided through secure means like Kubernetes Secrets, not hard-coded in the source.
	EnvAwsSecretAccessKey = "AWS_SECRET_ACCESS_KEY" // #nosec G101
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
	DefaultDLPersonalDriveMount      = "mnt"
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
	ParamMinioMountName       = "my-s3-mount"
	ParamAccessKeyID          = "access_key_id"
	ParamSecretAccessKey      = "secret_access_key"
	ParamOutputSuffix         = "_exported"
)
