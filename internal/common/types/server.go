package types

// ServerType related info
type ServerType = string

const (
	// ServerTypeDefault for jiuding
	ServerTypeDefault ServerType = "default"
	// ServerTypeJingNeng for jingneng
	ServerTypeJingNeng ServerType = "jingneng"
)

// ServerRole
type ServerRole = string

const (
	// ServerRoleCalc The computing cluster is responsible for executing
	ServerRoleCalc ServerRole = "calc"
	// ServerRoleCenter the central cluster is responsible for management
	ServerRoleCenter ServerRole = "center"
	// ServerRoleMonolith the monolithc cluster is responsible for both management and executing
	ServerRoleMonolith ServerRole = "monolith"
)

// Server Special config

var SSHProxyPort int

var (
	// ClientToolsHostPath in host path
	ClientToolsHostPath = "/mnt/airs-business/client-tools/tools/bin"
	// DefaultInitContainerImage default init container image
	DefaultInitContainerImage = "harbor-dev.platform.baai-inner.ac.cn/airs-system/business/airs-container-init:latest"
	// DataSetInfoURL  dataset manager get info url
	DataSetInfoURL = "/service/data/v1/getDataListToJiuDing"
	// DataSetTagList dataset manager get tag list url
	DataSetTagList = "/service/data/v1/getDataTagList"
	// DataSetTrimPrefix prefix to be trimmed
	DataSetTrimPrefix = "/data1"
	// NetworkConfigPath network config file path
	NetworkConfigPath = "configs/network-config/network-config.yaml"
)

const (
	// DatasetAPIVersionV1 old api
	DatasetAPIVersionV1 = "v1"
	DatasetAPIVersionV3 = "v3"
	// DatasetAPIVersionV4 new api
	DatasetAPIVersionV4 = "v4"
)
