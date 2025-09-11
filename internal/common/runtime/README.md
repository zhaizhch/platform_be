# Runtime Template Factory

这是一个通用的运行时模板工厂系统，支持从YAML文件加载模板并使用placeholder替换机制生成Kubernetes CR对象。

注意: 一般只是生成一个基本的CR对象, 还需要业务模块在代码里对CR对象进行额外的补充形成完整的CR（例如，补充计算资源，额外的存储，RDMA设置等 ）。

## 特性

- **模板工厂**: 从目录自动加载YAML模板文件
- **Placeholder替换**: 支持Go template语法进行参数替换
- **适配器模式**: 提供通用的CR转换适配器接口
- **类型安全**: 返回强类型的Kubernetes对象
- **扩展性**: 易于添加新的模板和适配器
- **业务解耦**: 具体的适配器实现在对应的业务模块中

## 架构设计

```
TemplateFactory (核心模板工厂)
    ↓
FactoryWithAdapter (带适配器的工厂)
    ↓
CRAdapter (适配器接口)
    ↓
业务模块中的具体实现 (InferExampleAdapter/TrainExampleAdapter)
```

## 快速开始

### 1. 创建模板工厂

```go
// 创建带适配器的运行时工厂
factory, err := runtime.NewFactoryWithAdapter("../../template")
if err != nil {
    log.Fatal(err)
}

// 注意：具体的适配器需要在对应的业务模块中注册
// 在servingmanager中：factory.RegisterAdapter("single-serving", NewInferExampleAdapter())
// 在trainmanager中：factory.RegisterAdapter("training", NewTrainExampleAdapter())
```

### 2. 推理场景使用

```go
// 推理参数
inferenceParams := map[string]any{
    "model_id":   "llama2-7b",
    "serv_id":    "serv-12345",
    "project_id": "proj-67890",
    "user_id":    "user-abcde",
    "replicas":   int32(2),
}

// 生成Deployment CR（需要先注册inference适配器）
deployment, err := factory.GenerateCR("dl-inference/default", "single-serving", inferenceParams)
if err != nil {
    log.Fatal(err)
}
```

### 3. 训练场景使用

```go
// 训练参数
trainingParams := map[string]any{
    "train_id":       "train-12345",
    "project_id":     "proj-67890",
    "user_id":        "user-abcde",
    "train_framework": "pytorch",
    "job_type":       "fine_tuning",
    "parallelism":    int32(4),
}

// 生成Job CR（需要先注册training适配器）
job, err := factory.GenerateCR("dl-training/default", "training", trainingParams)
if err != nil {
    log.Fatal(err)
}
```

### 4. 直接获取渲染后的YAML

```go
// 获取渲染后的bytes数组
templateBytes, err := factory.GetTemplateBytes("dl-inference/default", inferenceParams)
if err != nil {
    log.Fatal(err)
}

// 可以直接使用这些bytes应用到K8s集群
fmt.Printf("Rendered YAML:\n%s\n", string(templateBytes))
```

## 模板语法

模板使用Go template语法，支持以下特性：

### 基本替换
```yaml
metadata:
  name: {{.deployment_name}}
  labels:
    model.aibrix.ai/name: {{.model_id}}
```

### 默认值
```yaml
spec:
  replicas: {{.replicas | default 1}}
  schedulerName: {{.scheduler_name | default "volcano"}}
```

### 条件渲染
```yaml
env:
  {{if .fine_tune_type}}- name: DL_FINE_TUNE_TYPE
    value: {{.fine_tune_type}}{{end}}
```

## 当前模板文件

### 推理模板 (dl-inference/)
- `default.yaml` - 基础推理Deployment模板
- `distributed.yaml` - 分布式推理模板（待实现）
- `xpyd.yaml` - XPYd推理模板（待实现）

### 训练模板 (dl-training/)
- `default.yaml` - 基础训练Job模板

## 适配器接口

### CRAdapter接口
```go
type CRAdapter interface {
    // BuildCR 根据模板渲染结果构建具体的CR对象
    BuildCR(templateBytes []byte, params map[string]any) (any, error)

    // GetResourceType 返回此适配器处理的资源类型
    GetResourceType() string

    // ValidateParams 验证参数是否符合要求
    ValidateParams(params map[string]any) error
}
```

### 业务模块中的实现

#### 在ServingManager中实现InferenceAdapter
```go
type InferenceAdapter struct {
    decoder runtime.Decoder
}

func (ia *InferenceAdapter) BuildCR(templateBytes []byte, params map[string]any) (any, error) {
    // 实现推理CR构建逻辑
}

func (ia *InferenceAdapter) GetResourceType() string {
    return "inference"
}

func (ia *InferenceAdapter) ValidateParams(params map[string]any) error {
    // 验证推理参数
}
```

#### 在TrainingManager中实现TrainingAdapter
```go
type TrainingAdapter struct {
    decoder runtime.Decoder
}

func (ta *TrainingAdapter) BuildCR(templateBytes []byte, params map[string]any) (any, error) {
    // 实现训练CR构建逻辑
}

func (ta *TrainingAdapter) GetResourceType() string {
    return "training"
}

func (ta *TrainingAdapter) ValidateParams(params map[string]any) error {
    // 验证训练参数
}
```

## 扩展指南

### 添加新的适配器

1. 在对应的业务模块中实现`CRAdapter`接口：

```go
type CustomAdapter struct {
    decoder runtime.Decoder
}

func (ca *CustomAdapter) BuildCR(templateBytes []byte, params map[string]an y) (any, error) {
    // 实现CR构建逻辑
}

func (ca *CustomAdapter) GetResourceType() string {
    return "custom"
}

func (ca *CustomAdapter) ValidateParams(params map[string]any) error {
    // 实现参数验证逻辑
}
```

2. 在业务模块中注册适配器：

```go
factory.RegisterAdapter("custom", NewCustomAdapter())
```

### 添加新的模板

1. 在相应目录下创建YAML文件
2. 使用Go template语法添加placeholder
3. 模板会自动被加载，路径为相对于模板根目录的路径

## 文件结构总结

```
internal/common/runtime/
├── factory.go              # 核心模板工厂
├── adapter.go              # 适配器接口和集成工厂
└── README.md               # 详细文档

template/
├── dl-inference/          # 推理模板
│   ├── default.yaml       # 基础推理Deployment
│   ├── distributed.yaml   # 分布式推理（待实现）
│   └── xpyd.yaml          # XPYd推理（待实现）
└── dl-training/           # 训练模板
    └── default.yaml       # 基础训练Job
