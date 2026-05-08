// Package config provides the configuration for the application.
package config

import (
	"sync"
	"time"
)

// DBConfig Database configs.
type DBConfig struct {
	Host            string        `mapstructure:"host"            validate:"required"`
	Port            string        `mapstructure:"port"            validate:"required"`
	DBName          string        `mapstructure:"dbName"          validate:"required"`
	User            string        `mapstructure:"user"            validate:"required"`
	Password        string        `mapstructure:"password"        validate:"required"`
	MaxOpenConns    int           `mapstructure:"maxOpenConns"    validate:"required,min=1"`
	MaxIdleConns    int           `mapstructure:"maxIdleConns"    validate:"required,min=1,ltefield=MaxOpenConns"`
	ConnMaxLifetime time.Duration `mapstructure:"connMaxLifetime"`
	Debug           bool          `mapstructure:"debug"`
	LogSQL          bool          `mapstructure:"logSQL"`
}

// Databases configs for all databases
type Databases struct {
	Master DBConfig `mapstructure:"master"`
}

// Redis config
type Redis struct {
	ServerHost       string        `mapstructure:"serverHost"       validate:"required"`
	ServerPort       int           `mapstructure:"serverPort"       validate:"required"`
	MaxIdle          int           `mapstructure:"maxIdle"          validate:"required,min=1"`
	MaxActive        int           `mapstructure:"maxActive"        validate:"required,min=10,ltefield=maxActive"`
	IdleTimeout      time.Duration `mapstructure:"idleTimeout"`
	Password         string        `mapstructure:"password"`
	Encrypt          bool          `mapstructure:"encrypt"`
	SentinelAddrs    []string      `mapstructure:"sentinelAddrs"`
	MasterName       string        `mapstructure:"masterName"`
	SentinelPassword string        `mapstructure:"sentinelPassword"`
	DB               int           `mapstructure:"db"`
}

// RabbitMQ config
type RabbitMQ struct {
	Uri        string `mapstructure:"uri"         validate:"required"` //nolint // legacy
	RetryTimes int    `mapstructure:"retry_times" validate:"required"`
	WorkerNum  int    `mapstructure:"worker_num"  validate:"required"`
}

// AuthConf configuration related to token/key
type AuthConf struct {
	// require jwt valid time period to >=10 minutes and <=24 hours
	JWTDefaultExpire    int64  `mapstructure:"jwtDefaultExpire"    validate:"min=600,max=86400"`
	JWTSignKey          string `mapstructure:"jwtSignKey"`
	APIKeyDefaultExpire int64  `mapstructure:"apikeyDefaultExpire"`
}

// ImageRegistryConfig 镜像仓库配置
type ImageRegistryConfig struct {
	ProxyURL     string `mapstructure:"proxy"         validate:"omitempty,url"`
	Address      string `mapstructure:"address"       validate:"required"`
	Project      string `mapstructure:"project"       validate:"required"`
	StockProject string `mapstructure:"stock_project" validate:"required"`
	Username     string `mapstructure:"username"      validate:"required"`
	Password     string `mapstructure:"password"      validate:"required"`
}

// ImageQuotaConfig 镜像配额配置
type ImageQuotaConfig struct {
	QuotaManagerEndpoint string `mapstructure:"quota_manager_endpoint" validate:"required"`
}

// ImageCenterConfig 平台中心配置
type ImageCenterConfig struct {
	CenterEndpoint string `mapstructure:"center_endpoint"`
}

// ImageAPIServerConfig 镜像API服务配置
type ImageAPIServerConfig struct {
	Port int `mapstructure:"port" validate:"required"`
}

// ImageWorkerConfig 镜像worker配置
type ImageWorkerConfig struct {
	FailoverScanInterval           time.Duration `mapstructure:"failover_scan_interval"`
	PendingOperationAutoStartAfter time.Duration `mapstructure:"pending_operation_auto_start_after"`
	MaxParallelTasks               int           `mapstructure:"max_parallel_tasks"`
}

// ImageCommonConfig 镜像公共配置
type ImageCommonConfig struct {
	Registry       ImageRegistryConfig `mapstructure:"registry"         validate:"required"`
	Quota          ImageQuotaConfig    `mapstructure:"quota"            validate:"required"`
	Center         ImageCenterConfig   `mapstructure:"center"`
	UtilsImageName string              `mapstructure:"utils_image_name"`
}

// ImageConfig 镜像服务配置
type ImageConfig struct {
	Common    ImageCommonConfig    `mapstructure:"common"     validate:"required"`
	APIServer ImageAPIServerConfig `mapstructure:"api_server" validate:"required"`
	Worker    ImageWorkerConfig    `mapstructure:"worker"     validate:"required"`
}

// Configuration is the global Configuration of the app. to be extended...
type Configuration struct {
	Databases Databases `mapstructure:"db"           validate:"required"`
	Redis     struct {
		Master Redis `mapstructure:"master"`
	} `mapstructure:"redis"        validate:"required"`
	Token        AuthConf             `mapstructure:"auth"`
	RabbitMQ     RabbitMQ             `mapstructure:"mq"           validate:"required"`
	Image        ImageConfig          `mapstructure:"image"`
	Common       CommonConfig         `mapstructure:"common"`
	Train        TrainConfig          `mapstructure:"train"`
	InferCenter  InferCenterConfig    `mapstructure:"infercenter"`
	Minio        MinioConfig          `mapstructure:"minio"`
	ModelRepo    ModelRepoFailoverCfg `mapstructure:"modelrepo"`
	Dataset      DatasetConfig        `mapstructure:"dataset"`
	LabelManager LabelManagerConfig   `mapstructure:"labelmanager"`
}

// Config is the global Configuration of the app.
type Config struct { //nolint // legacy
	sync.Mutex
	configuration *Configuration
}

// TrainConfig 训练服务配置
type TrainConfig struct {
	Basic   BasicConfig   `mapstructure:"basic"   validate:"required"`
	Service ServiceConfig `mapstructure:"service" validate:"required"`
	Pod     PodConfig     `mapstructure:"pod"     validate:"required"`
	RDMA    RDMAConfig    `mapstructure:"rdma"    validate:"required"`
	Runtime RuntimeConfig `mapstructure:"runtime" validate:"required"`
}

// BasicConfig 训练服务基础配置
type BasicConfig struct {
	Root         string `mapstructure:"root"          validate:"required"`
	MetricsURL   string `mapstructure:"metrics_url"   validate:"required"`
	SimNtPath    string `mapstructure:"sim_nt_path"   validate:"required"`
	Mode         string `mapstructure:"mode"          validate:"required"`
	IsFailover   bool   `mapstructure:"is_failover"   validate:"required"`
	TrainExpired string `mapstructure:"train_expired" validate:"required"`
	StorageURL   string `mapstructure:"storage_url"   validate:"required"`
}

// ServiceConfig 训练服务配置
type ServiceConfig struct {
	Key string `mapstructure:"key" validate:"required"`
}

// PodConfig 训练服务Pod配置
type PodConfig struct {
	Namespace string `mapstructure:"namespace" validate:"required"`
	PVCName   string `mapstructure:"pvcname"   validate:"required"`
}

// RDMAConfig 训练服务RDMA配置
type RDMAConfig struct {
	Resource string            `mapstructure:"rdma_resource"`
	Unit     int32             `mapstructure:"rdma_unit"`
	Devices  map[string]string `mapstructure:"rdma_devices"`
}

// RuntimeConfig 运行时配置
type RuntimeConfig struct {
	NvidiaGPU      string `mapstructure:"nvidia_gpu"    validate:"required"`
	WithoutGPU     string `mapstructure:"without_gpu"   validate:"required"`
	WithTianShuGPU string `mapstructure:"tianshu_gpu"   validate:"required"`
	InferOffline   string `mapstructure:"infer_offline" validate:"required"`
	InferCmd       string `mapstructure:"infer_cmd"     validate:"required"`
}

// LeaderDelegateConfig follower→leader 扩缩容 JM 委托的 gRPC 寻址（K8s 无头服务或静态列表）
type LeaderDelegateConfig struct {
	HeadlessHost  string   `mapstructure:"headlessHost"`  // 无头 Service DNS，解析出各副本 Pod IP
	StaticTargets []string `mapstructure:"staticTargets"` // 显式 host:port（本地多进程等）；非空时优先于 HeadlessHost
	GRPCPort      int      `mapstructure:"grpcPort"`      // 与 HeadlessHost 解析出的 IP 组合；0 则默认 22111
}

// InferCenterConfig 推理中心配置
type InferCenterConfig struct {
	Runtime struct {
		DefaultArch string            `mapstructure:"defaultArch"`
		Definitions map[string]string `mapstructure:"definitions"`
	} `mapstructure:"runtime"`
	LeaderElection struct {
		Enabled       bool          `mapstructure:"enabled"`
		LockName      string        `mapstructure:"lockName"`
		LockNamespace string        `mapstructure:"lockNamespace"`
		Identity      string        `mapstructure:"identity"`
		LeaseDuration time.Duration `mapstructure:"leaseDuration"`
		RenewDeadline time.Duration `mapstructure:"renewDeadline"`
		RetryPeriod   time.Duration `mapstructure:"retryPeriod"`
	} `mapstructure:"leaderElection"`
	LeaderDelegate LeaderDelegateConfig `mapstructure:"leaderDelegate"`
	// Housekeeping leader 定时扫描长时间卡在 sending 的 deploying/scaling 任务并重试 JM（与 StartServingTask 注释中的 housekeeping 一致）
	Housekeeping struct {
		Enabled          bool          `mapstructure:"enabled"`
		PollInterval     time.Duration `mapstructure:"pollInterval"`
		MinStuckDuration time.Duration `mapstructure:"minStuckDuration"` // 仅处理 updated_at 早于此宽限之前的行，避免与正常路径竞态
		BatchSize        int           `mapstructure:"batchSize"`
	} `mapstructure:"housekeeping"`
	DataRecovery struct {
		SyncTimeout time.Duration `mapstructure:"syncTimeout"`
		PageSize    int32         `mapstructure:"pageSize"`
		MQConsumer  struct {
			MaxRetries    int           `mapstructure:"maxRetries"`
			RetryInterval time.Duration `mapstructure:"retryInterval"`
		} `mapstructure:"mqConsumer"`
	} `mapstructure:"dataRecovery"`
	MQConsumer struct {
		WorkerNum      int `mapstructure:"workerNum"`
		PrefetchCount  int `mapstructure:"prefetchCount"`
		MessageTimeout int `mapstructure:"messageTimeout"`
	} `mapstructure:"mqConsumer"`
	Prometheus struct {
		Job           string        `mapstructure:"job"`
		PollingPeriod time.Duration `mapstructure:"pollingPeriod"`
	} `mapstructure:"prometheus"`
	// ServingEvent infer_serving 事件表 Outbox 与清理（阶段 A/B 配置）
	ServingEvent struct {
		Outbox struct {
			Enabled       bool          `mapstructure:"enabled"`
			PollInterval  time.Duration `mapstructure:"pollInterval"`
			BatchSize     int           `mapstructure:"batchSize"`
			ListenNotify  bool          `mapstructure:"listenNotify"`  // true：主库 INSERT 后 pg_notify 唤醒，可把 pollInterval 拉大做兜底
			NotifyChannel string        `mapstructure:"notifyChannel"` // 须与库内触发器 pg_notify 通道一致；空则 infer_serving_event_outbox
			// StateMQTaskTypes STATE 投递 MQ 的 task_type 白名单（数值与 ServingTaskType 一致）；仅列表内的任务会 Publish，其余仅 MarkPublished。
			// 空列表表示一律不向 MQ 投递 STATE（全部跳过发布）。
			StateMQTaskTypes []int32 `mapstructure:"stateMQTaskTypes"`
			// PublishHealthStatusChanges 实例 health_status 变化时追加 STATE（HEALTH_CHANGED）并入 Outbox；未配置时默认开启，显式 false 关闭。
			PublishHealthStatusChanges *bool `mapstructure:"publishHealthStatusChanges"`
		} `mapstructure:"outbox"`
		Purge struct {
			Enabled                   bool          `mapstructure:"enabled"`
			Interval                  time.Duration `mapstructure:"interval"`
			RetentionDays             int           `mapstructure:"retentionDays"`
			BatchSize                 int           `mapstructure:"batchSize"`
			StateUnpublishedGraceDays int           `mapstructure:"stateUnpublishedGraceDays"`
		} `mapstructure:"purge"`
	} `mapstructure:"servingEvent"`
}

// PublishHealthStatusChangesEnabled 健康变化是否写入事件表并可经 Outbox 发 MQ；yaml 未写 publishHealthStatusChanges 时默认为 true。
func (c *InferCenterConfig) PublishHealthStatusChangesEnabled() bool {
	if c == nil {
		return true
	}
	p := c.ServingEvent.Outbox.PublishHealthStatusChanges
	if p == nil {
		return true
	}
	return *p
}

// MinioConfig minio配置
type MinioConfig struct {
	Hostname          string `mapstructure:"hostname"`
	Port              int    `mapstructure:"port"`
	ConsoleURL        string `mapstructure:"consoleURL"`
	DefaultConsoleURL string `mapstructure:"defaultConsoleURL"`
	ConsolePort       int    `mapstructure:"consolePort"`
	UserName          string `mapstructure:"username"`
	Password          string `mapstructure:"password"`
}

// DatasetConfig 数据集服务配置
type DatasetConfig struct {
	Failover FailoverConfig `mapstructure:"failover"`
}

// LabelManagerConfig 标注管理服务配置
type LabelManagerConfig struct {
	Runtime LabelManagerRuntimeConfig `mapstructure:"runtime"`
	Ports   LabelManagerPortsConfig   `mapstructure:"ports"`
	Timeout LabelManagerTimeoutConfig `mapstructure:"timeout"`
	Paths   LabelManagerPathsConfig   `mapstructure:"paths"`
}

// LabelManagerRuntimeConfig 标注管理运行时配置
type LabelManagerRuntimeConfig struct {
	LabelStudio LabelManagerLabelStudioConfig `mapstructure:"label_studio"`
}

// LabelManagerLabelStudioConfig Label Studio 配置
type LabelManagerLabelStudioConfig struct {
	AMD64 string `mapstructure:"amd64"`
	ARM64 string `mapstructure:"arm64"`
}

// LabelManagerPortsConfig 端口配置
type LabelManagerPortsConfig struct {
	Service int `mapstructure:"service"`
	Agent   int `mapstructure:"agent"`
}

// LabelManagerTimeoutConfig 超时配置
type LabelManagerTimeoutConfig struct {
	StartupSeconds int `mapstructure:"startup_seconds"`
}

// LabelManagerPathsConfig 路径配置
type LabelManagerPathsConfig struct {
	Infer string `mapstructure:"infer"`
	Mount string `mapstructure:"mount"`
	Data  string `mapstructure:"data"`
}

// FailoverConfig 故障转移配置
type FailoverConfig struct {
	Enabled bool `mapstructure:"enabled"`

	// 等待下游客户端就绪的最大重试次数，默认12次
	DownwardClientsMaxRetries int `mapstructure:"downward_clients_max_retries"`

	// 等待下游客户端就绪的重试间隔(秒)，默认5秒
	DownwardClientsRetryInterval int `mapstructure:"downward_clients_retry_interval"`

	// failover daemon 扫描间隔，默认10分钟
	ScanInterval time.Duration `mapstructure:"scan_interval"`

	// 中间状态卡顿超时，默认10分钟
	StuckTimeout time.Duration `mapstructure:"stuck_timeout"`

	// Init状态任务超时时间，默认10分钟
	InitJobTimeout time.Duration `mapstructure:"init_job_timeout"`

	// PreprocessComplete状态任务超时时间，默认10分钟
	CompleteJobTimeout time.Duration `mapstructure:"complete_job_timeout"`

	// 分布式锁过期时间，默认10分钟
	LockExpiration time.Duration `mapstructure:"lock_expiration"`
}

// CommonConfig Platform通用配置
type CommonConfig struct {
	Version          string `mapstructure:"version"`
	SharefsRoot      string `mapstructure:"sharefs_root"`
	SharefsMethod    string `mapstructure:"sharefs_method"`
	SharefsTotalSize int    `mapstructure:"sharefs_total_size"` // in GB
	SharefsPVCName   string `mapstructure:"sharefs_pvc_name"`   // PVC name when sharefs_method=pvc
	// SharefsGroup 写入 Serving agent 容器 runAsGroup 与 Pod FSGroup（与 run_as_root 无关，含 0）。
	SharefsGroup int64              `mapstructure:"sharefs_group"`
	RDMA         CommonRDMAConfig   `mapstructure:"rdma"`
	Dataplane    DataplaneConfig    `mapstructure:"dataplane"`
	NodeAffinity NodeAffinityConfig `mapstructure:"node_affinity"`
}

// CommonRDMAConfig 通用RDMA配置
type CommonRDMAConfig struct {
	Resource string `mapstructure:"resource"`
	Unit     int32  `mapstructure:"unit"`
}

// DataplaneConfig 数据平面配置
type DataplaneConfig struct {
	Endpoint         string `mapstructure:"endpoint"`
	InternalEndpoint string `mapstructure:"internalEndpoint"`
	InferURLPrefix   string `mapstructure:"inferUrlPrefix"`
	AgentURLPrefix   string `mapstructure:"agentUrlPrefix"`
	Namespace        string `mapstructure:"namespace"`   // Kubernetes 命名空间，用于创建 K8s 资源
	GatewayName      string `mapstructure:"gatewayName"` // Gateway 名称，用于 HTTPRoute 的 parentRefs
}

// NodeAffinityConfig 节点亲和性配置
type NodeAffinityConfig struct {
	Enabled bool              `mapstructure:"enabled"`
	Labels  map[string]string `mapstructure:"labels"`
}

// ModelRepoFailoverCfg 模型仓库 failover 相关配置
// 配置示例（YAML）:
// modelrepo:
//
//	failover_scan_interval: 10m
//	deleting_stuck_timeout: 10m
//	importing_stuck_grace_period: 10m
//	allocated_stuck_timeout: 10m
//	allocating_stuck_timeout: 5m
//	import_committing_stuck_timeout: 10m
//	model_no_revision_grace_period: 5m
type ModelRepoFailoverCfg struct {
	FailoverScanInterval         time.Duration `mapstructure:"failover_scan_interval"`
	DeletingStuckTimeout         time.Duration `mapstructure:"deleting_stuck_timeout"`
	ImportingStuckGracePeriod    time.Duration `mapstructure:"importing_stuck_grace_period"`
	AllocatedStuckTimeout        time.Duration `mapstructure:"allocated_stuck_timeout"`
	AllocatingStuckTimeout       time.Duration `mapstructure:"allocating_stuck_timeout"`
	ImportCommittingStuckTimeout time.Duration `mapstructure:"import_committing_stuck_timeout"`
	ModelNoRevisionGracePeriod   time.Duration `mapstructure:"model_no_revision_grace_period"`

	// TopRecommendModelLimit 首推截取条数（topK），<=0 时业务层回退默认
	TopRecommendModelLimit int `mapstructure:"top_recommend_model_limit"`
	// RecommendModelLimit 一般推荐截取条数（topN），<=0 时业务层回退默认
	RecommendModelLimit int `mapstructure:"recommend_model_limit"`
	// MinPlatformRecommendedModelLimit 取消推荐/删除推荐模型时，平台最少保留的推荐模型数
	MinPlatformRecommendedModelLimit int `mapstructure:"min_platform_recommended_model_limit"`
}
