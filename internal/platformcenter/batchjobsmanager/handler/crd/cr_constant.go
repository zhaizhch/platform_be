package crd

// Environment variable names
const (
	EnvDLTrainCode               = "DL_TRAIN_CODE"
	EnvDLJobRole                 = "DL_JOB_ROLE"
	EnvDLJobParams               = "DL_JOB_PARAMS"
	EnvDLUserCmd                 = "DL_USER_CMD"
	EnvDLWorkDir                 = "DL_WORK_DIR"
	EnvVLLMWorkerMultiProcMethod = "VLLM_WORKER_MULTIPROC_METHOD"
)

// Default values
const (
	DefaultDLTrainCode               = "BUILTIN-TRAINING"
	DefaultVLLMWorkerMultiProcMethod = "spawn"
)

// JSON parameter keys for DL_JOB_PARAMS
const (
	ParamInputPath    = "input_path"
	ParamOutputPath   = "output_path"
	ParamSystemPrompt = "system_prompt"
	ParamUserPrompt   = "user_prompt"
)
