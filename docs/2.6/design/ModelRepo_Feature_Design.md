# 模型仓库 v2.6 功能设计：模型类别二次重构 + LoRA Adapter 纳管

#技术/平台调研 #平台产品/模型仓库

---

## 1. 背景与目标

### 1.1 背景

随着平台纳管的模型种类持续扩展（LLM → 多模态模型 → Embedding/Rerank → CV 模型 → LoRA Adapter），原有 `models.type` 单层枚举已无法满足：

- 精细化检索与过滤
- 入库校验的类型化语义
- 不同形态模型的属性标准化

与此同时，引入LoRA Adapter模型的纳管， 其强依赖特性（必须绑定基座 revision）需要独立的依赖关系建模，单纯通过 `extra_info.base_revision_id` 字段不足以支撑治理。

### 1.2 目标

基于现有模型仓库架构（`models` / `model_revisions` / `model_revision_sources`），建立一套可持续扩展的模型分类体系与 LoRA Adapter 纳管方案，满足：

- **功能需求**：支持多组别模型（语言、多模态、视觉、音频）的标准化入库与治理；支持 LoRA Adapter（仅 PEFT/Transformers 格式）创建并完成 Base 依赖关系建模。
- **非功能需求**：保持老数据兼容，预留后续扩展性，不破坏现有状态机与权限机制。

---

## 2. 现状与问题分析

### 2.1 现有 `models` 表标签性字段全量梳理

通过阅读 `deploy/platform/schema/model.sql` 与 `internal/platformcenter/modelrepo/domain/model_revision.go`，`models` 表中现有的标签性/分类性字段如下：

| 字段 | 类型 | 当前约束 | 实际取值（来自 testdata） | 语义定位 |
|---|---|---|---|---|
| `type` | VARCHAR(50) | CHECK 枚举 | `LLM` / `MLLM` / `EMBEDDING` / `RERANK` | 模型类型（当前兼做粗分类） |
| `usage` | VARCHAR(50) | NOT NULL，**无枚举约束** | `CHAT` / `EMBEDDING` / `RERANK` | 模型用途，当前语义不清，与 type 部分重叠 |
| `language` | VARCHAR(50) | CHECK 枚举 | `EN` / `CN` / `CN_EN` / `OTHERS` | 支持语言 |
| `frameworks` | JSONB | 数组 | `["pytorch","transformers"]`、`["diffusers"]` 等 | 支持的推理框架 |
| `tags` | JSONB | 数组，无约束 | `["test","demo","production-ready"]` 等任意字符串 | 自由标签（当前无治理规范） |
| `builtin` | BOOLEAN | DEFAULT FALSE | TRUE/FALSE | 是否平台内置 |
| `recommended` | BOOLEAN | DEFAULT FALSE | TRUE/FALSE | 是否平台推荐 |
| `specs` | JSONB | `models.specs` 字段 | LLM：`max_context_length`/`model_family`/ `support_thinking`；Embedding：`embedding_dimensions`/`embedding_tokens`；Rerank：`{}` | 类型化规格（当前仅覆盖 LLM/Embedding，Rerank 为空） |

### 2.2 现有字段的结构性缺陷

#### 2.2.1 现有 `type` 的问题

`type` CHECK 约束仅有 4 个枚举值（`LLM` / `MLLM` / `EMBEDDING` / `RERANK`），存在严重的架构与语义问题：

1. **分类逻辑与业界主流脱层**：HuggingFace、ModelScope 等主流生态均采用“领域(Domain) -> 任务(Task)”的层级架构（如 NLP -> Text Classification, Audio -> ASR）。当前方案将领域（LLM/MLLM）与具体任务/原子工具（Embedding/Rerank）在顶层混为一谈，导致逻辑碎片化。
2. **顶层维度缺失导致“语义污染”**：由于没有 Category 顶级分类，`MLLM` 沦为一个包含 CV、ASR、TTS 等各种异质模型的“兜底垃圾桶(Catch-all)”。
3. **理解成本高与扩展性差**：将 Embedding 和 Rerank 直接与 LLM 平起平坐，在理解上违背了“通用能力 vs 垂直任务”的直觉。目前这种扁平结构在扩展视觉 Embedding 或跨模态 Rerank 时，无法提供有效的架构支持。

在 testdata 中可见此类结构性问题引发的典型误用：

| 模型 | 当前 type | 正确归类 | 痛点描述 |
|---|---|---|---|
| Whisper-Large-v3 | `MLLM` | 音频多模态任务 | 因缺少 AUDIO 领域，被迫塞入多模态大模型(MLLM)桶中 |
| ResNet-50 | `MLLM` | 图片分类 | 与大语言模型无关的纯 CV 模型，无处安置 |
| Stable-Diffusion-v1.5 | `MLLM` | 图片生成 | 生成类任务被错误映射到理解类(MLLM)类型中 |
| BERT-Large | `EMBEDDING` | 语言/OTHER | BERT 是通用 Backbone，而非单一的 Embedding 文本向量工具 |

**根本原因**：当前元数据模型缺乏层级深度，采用扁平化“一维枚举”难以承载日益复杂的模型生态。

#### 2.2.2 现有 `usage` 的问题

`usage` 字段**无枚举约束**：

- 覆盖不全：`CHAT`（LLM/MLLM 通用），`EMBEDDING`（文本向量），`RERANK`（文本排序）
- `usage` 与 `type` 存在高度重叠（`EMBEDDING` type 的 `usage` 也是 `EMBEDDING`），职责未分清


#### 2.2.3 各字段分工设计建议

从上述问题可见，当前将分类体系全压在一个 `type` 字段上是不合理的。合理的元数据设计应各司其职：
- **粗分类（组别）**：第一层过滤（大模型、视觉、音频）。
- **细分类（类型）**：决定底层的校验逻辑与规格定义。
- **能力标签（用途）**：用于业务侧应用过滤（如"支持代码生成"、"支持向量检索"），允许多选。

### 2.3 LoRA Adapter 特性与现有方案的缺口

LoRA/Adapter 是参数高效微调产物，本质是增量权重，必须依赖 base model revision 才可运行：

- **强依赖**：必须绑定具体 base revision。
- **强版本耦合**：base 版本变更可能引发维度不匹配，不允许 latest，必须精确到 uuid。
- **extra_info 不能满足要求**：`extra_info.base_revision_id` 无外键约束、无删除保护、无依赖图校验，且对"被依赖 revision 软删除后 Adapter 应如何处理"无任何治理。

#### 附：Adapter与不同模型形态的核心差异

| 维度 | 自然语言模型（LLM） | 视觉模型（CV） | LoRA Adapter |
|---|---|---|---|
| 独立可运行性 | 是 | 是 | 否，必须依附基座 |
| 文件体积 | GB～百 GB | MB～百 MB | MB～百 MB |
| 典型格式 | safetensors/gguf | pt/onnx/safetensors/engine | safetensors + adapter_config |
| 核心配置文件 | config.json | 可选或极简 | adapter_config.json（PEFT 必备） |
| 推理方式 | 直接加载 | 直接加载 | 合并或动态注入基座 |
| 版本耦合 | 弱 | 弱（engine 与 GPU/CUDA 强绑定） | 强（基座版本锁定） |

---


## 3. 核心问题总结

1. `models.type` 仅 4 个枚举值（`LLM`/`MLLM`/`EMBEDDING`/`RERANK`），`MLLM` 成为兜底桶，Whisper/ResNet/StableDiffusion 等完全不同类别的模型被迫归入其中；需新增 `category` 组别层并扩充 `type` 枚举。
2. `models.usage` 无枚举约束、与 `type` 语义重叠（如 `EMBEDDING` type 的 `usage` 也填 `EMBEDDING`）；当前不引入高风险改动，仅明确分工，后续阶段规范。
3. `models.specs` 仅覆盖 LLM/Embedding，Rerank 为空 `{}`，需拆分视觉/音频模型类型，引入schema入库校验规则。
4. Adapter引入后，生命周期规则需更新，并覆盖"基座下线/变更"对 Adapter 的影响。

---


## 4. 需求定义

### 4.1 基本需求（必须）

1. 新增 `models.category` 组别层，并重新约束 `models.type` 在各组别下的可选值。
2. 修改 `models.usage` 为多选，并重新约束其在 `models.type` 下的可选值。
3. 支持 LoRA Adapter 的创建，强制绑定 Base Revision，且锁定具体 revision。
4. 支持按 `models.category`，`models.usage` 进行模型模型筛选。支持Adapter的模型筛选。
5. 不破坏现有权限、归属、状态机、配额、failover 机制。
6. 支持入库强校验与明确错误码。
7. 保持老数据兼容，可迁移上线。

### 4.2 扩展需求（未来）

1. 支持多依赖类型（ControlNet、双编码器、Ensemble）。
2. 支持依赖强弱（required/optional）。
3. 支持 DAG 校验、递归展开、循环依赖阻断。
4. 支持兼容性声明与重验机制。

---

## 5. 总体方案

### 5.1 架构演进：四层递进体系

采用"**四层递进**"架构：

#### 1. 组别层与类型层 (Category & Type)
* **核心改变**：引入主流的 "领域(Domain) -> 任务(Task)" 划分。
* **体系架构**：建立涵盖 `NLP`、`MULTIMODAL`、`CV`、`AUDIO` 的分类树。
* **核心理念**：`category` 是粗粒度的业务划分（选大类）；`type` 是细粒度的模型形态（定校验逻辑）。两者都是**单选**。

#### 2. 能力标签 (Usage)
* **核心改变**：将 `usage` 剥离类型定义，回到真实的"模型用途"本位。
* **对标 HuggingFace Task**：如 `text-to-image`、`object-detection`。
* **核心理念**：`usage` 是**多选**的，用于展示和过滤。

#### 3. 类型化规格 (Specs & Schema Version)
* **创新设计**：引入动态 JSON Schema 与 `schema_version`（重点针对视觉模型（CV））。
* **核心理念**：视觉模型（CV）流派多、变动快，引入 `schema_version` 作为前后兼容的重构锚点；音频模型处于早期阶段则暂不校验（抓大放小，逐步规范）。

#### 4. 依赖作为第五要素 (Dependency Table)
* **核心改变**：新增 `model_revision_dependencies` 表。
* **核心理念**：通过 `is_adapter = true` 结合依赖表，让 Adapter 成为现有体系的子集；预留 `dependency_type` 枚举，为 ControlNet/Ensemble 等多实体关系纳管铺路。

该方案的合理性：
- 它平滑地将模型元数据从"一维枚举"过渡到"立体四维（Category+Type+Usage+Specs）"。
- 与现有主表结构兼容，不重构核心生命周期。
- 将视觉模型（CV）的"属性复杂性"和 Adapter 的"依赖复杂性"分别放到合适层次，避免场景化改表。

### 5.2 各字段语义分工

基于现状梳理，本次重构明确各字段的语义边界，最小化改动范围：

| 字段 | 语义定位（本次明确后） | 选值规则 | 本次改动 |
|---|---|---|---|
| `category`（新增） | **组别**：能力域顶层分类，粗粒度，供展示和快速过滤 | **单选** | 新增列，5个枚举值 |
| `type` | **类型**：在 category 内的细分，精确描述模型形态，承载校验语义 | **单选**，受 category 约束 | 扩充枚举值 |
| `usage` | **任务标签**：描述模型支持的推理任务，参考 HuggingFace task | **多选**（JSONB 数组），下一阶段规范枚举 | 改为多选 |
| `frameworks` | **框架支持**：推理框架列表，可选，有则校验合法性，已有 GIN 索引 | **多选**（JSONB 数组） | 不改动 |
| `tags` | **自由标签**：用户自定义标签，无结构约束 | **多选**（JSONB 数组） | 不改动 |
| `builtin` | **内置标记**：平台级内置模型 | bool | 不改动 |
| `recommended` | **推荐标记**：平台推荐模型 | bool | 不改动 |
| `is_adapter` | **形态标记**：是否为 Adapter 类模型 | bool | 新增列 |
| `specs` | **类型化规格**：用户手动填写的特殊属性（如上下文长度、维度等），按 category+type 路由校验的 JSON Schema | JSONB 对象 | 扩展校验覆盖范围 |
| `conf` | **原始配置清单**：系统自动从模型文件（`config.json` 或 `adapter_config.json`）中抓取的全量原始配置，供高级检索或调度参考 | JSONB 对象 | 新增列（仅挂载于 revision 表） |

### 5.3 Category → Type → Usage/Specs 对照表

> 快速查阅各类型的典型 usage 值与 specs 校验策略，便于入库侧对齐。`category` 与 `type` 均为**单选**；`usage` 为**多选**（JSONB 数组），全量枚举见 §6.1.3。

| category | type | 典型 usage 值 | specs 校验策略（第一阶段） | 典型模型示例 |
|---|---|---|---|---|
| `NLP` | `LLM` | `CHAT` / `TEXT_GENERATION` | **强校验**：`model_family` 与 `support_thinking` 必填（其余可选） | Qwen2.5, LLaMA3, Deepseek-R1 |
| `NLP` | `EMBEDDING` | `EMBEDDING` | **宽松校验**：`embedding_dimensions` 与 `embedding_tokens` 可选 | BGE, text-embedding-3 |
| `NLP` | `RERANK` | `RERANK` | 宽松校验：specs 可为空，有则拒绝 LLM/Embedding 字段 | BGE-Reranker |
| `NLP` | `OTHER` | `feature-extraction` | 不校验 | BERT-Large |
| `MULTIMODAL` | `MLLM` | `CHAT` | **强校验**：同 LLM，`model_family` 与 `support_thinking` 必填 | Qwen-VL, InternVL, LLaVA |
| `MULTIMODAL` | `OTHER` | `feature-extraction` | 不校验 | CLIP, SigLIP |
| `CV` | `IMAGE_GENERATION` | `image-to-image` / `text-to-image` | 仅校验 `schema_version`（必填） | Stable Diffusion, FLUX |
| `CV` | `IMAGE_DETECTION` | `object-detection` | 仅校验 `schema_version`（必填） | YOLO, DETR |
| `CV` | `IMAGE_CLASSIFICATION` | `image-classification` | 仅校验 `schema_version`（必填） | ResNet, ViT |
| `CV` | `VIDEO_GENERATION` | `text-to-video` / `image-to-video` | 仅校验 `schema_version`（必填） | CogVideoX, Wan |
| `CV` | `VIDEO_DETECTION` | `object-detection` | 仅校验 `schema_version`（必填） | — |
| `CV` | `VIDEO_CLASSIFICATION` | `video-classification` | 仅校验 `schema_version`（必填） | — |
| `AUDIO` | `TTS` | `text-to-speech` | **不校验** | CosyVoice, ChatTTS |
| `AUDIO` | `TEXT_TO_AUDIO` | `text-to-audio` | **不校验** | AudioLDM |
| `AUDIO` | `ASR` | `automatic-speech-recognition` | **不校验** | Whisper, Paraformer |
| `AUDIO` | `AUDIO_TO_AUDIO` | `audio-to-audio` | **不校验** | SenseVoice |
| `AUDIO` | `AUDIO_CLASSIFICATION` | `audio-classification` | **不校验** | AudioCLIP, PANNs |
| `AUDIO` | `VAD` | `voice-activity-detection` | **不校验** | Silero-VAD |
| _(任意，is_adapter=true)_ | _(继承基座)_ | _(继承基座)_ | **宽松校验**：基于 conf 采集，参数均可选 | LoRA for Qwen/LLaMA |

---

## 6. 技术方案明细

### 6.1 数据模型改造

#### 6.1.1 `models.category` + `models.type` 分层重构

在 `type` 外新增 `category`（组别）层，分类树如下：

```text
模型
├── 自然语言模型（NLP）
│   ├── 大语言模型（LLM）
│   ├── 文本向量（EMBEDDING）
│   ├── 文本排序（RERANK）
│   └── 其他（OTHER，例如 BERT 系列）
├── 多模态模型（MULTIMODAL）
│   ├── 多模态大模型（MLLM）
│   └── 其他（OTHER，例如 CLIP 系列）
├── 视觉模型（CV）
│   ├── 图片生成（IMAGE_GENERATION）
│   ├── 图片检测（IMAGE_DETECTION）
│   ├── 图片分类（IMAGE_CLASSIFICATION）
│   ├── 视频生成（VIDEO_GENERATION）
│   ├── 视频检测（VIDEO_DETECTION）
│   └── 视频分类（VIDEO_CLASSIFICATION）
└── 音频模型（AUDIO）
    ├── 文本转语音（TTS，例如 CosyVoice、ChatTTS）
    ├── 文本转音频（TEXT_TO_AUDIO，例如 AudioLDM）
    ├── 语音识别（ASR，例如 Whisper、Paraformer）
    ├── 音频转音频（AUDIO_TO_AUDIO，例如语音转换、降噪）
    ├── 音频分类（AUDIO_CLASSIFICATION，例如 AudioCLIP、PANNs）
    └── 声音活动检测（VAD，例如 Silero-VAD）
```

枚举定义：

**`models.category`**

| 枚举值 | 说明 |
|---|---|
| `NLP` | 自然语言模型 |
| `MULTIMODAL` | 多模态模型 |
| `CV` | 视觉模型（CV） |
| `AUDIO` | 音频模型 |

**`models.type`**（按 category 约束可选值）

| category | type 可选值 | 说明 |
|---|---|---|
| `NLP` | `LLM` | 大语言模型 |
| `NLP` | `EMBEDDING` | 文本向量 |
| `NLP` | `RERANK` | 文本排序 |
| `NLP` | `OTHER` | 其他自然语言模型（如 BERT 系列） |
| `MULTIMODAL` | `MLLM` | 多模态大模型 |
| `MULTIMODAL` | `OTHER` | 其他多模态模型（如 CLIP 系列） |
| `CV` | `IMAGE_GENERATION` | 图片生成 |
| `CV` | `IMAGE_DETECTION` | 图片检测 |
| `CV` | `IMAGE_CLASSIFICATION` | 图片分类 |
| `CV` | `VIDEO_GENERATION` | 视频生成 |
| `CV` | `VIDEO_DETECTION` | 视频检测 |
| `CV` | `VIDEO_CLASSIFICATION` | 视频分类 |
| `AUDIO` | `TTS` | 文本转语音（如 CosyVoice、ChatTTS） |
| `AUDIO` | `TEXT_TO_AUDIO` | 文本转音频（如 AudioLDM） |
| `AUDIO` | `ASR` | 语音识别（如 Whisper、Paraformer） |
| `AUDIO` | `AUDIO_TO_AUDIO` | 音频转音频（如语音转换、降噪） |
| `AUDIO` | `AUDIO_CLASSIFICATION` | 音频分类（如 AudioCLIP、PANNs） |
| `AUDIO` | `VAD` | 声音活动检测（如 Silero-VAD） |

**LoRA Adapter 的归属**：

LoRA Adapter 不作为独立的 `category` 或 `type`，而是通过以下方式区分：
- 新增 `models.is_adapter BOOLEAN DEFAULT FALSE` 列，标识该模型是否为 Adapter 形态。
- 其 `category` / `type` 继承所依赖的基座模型类别（如基于 LLM 的 LoRA → `NLP` / `LLM`）。
- 依赖关系通过 `model_revision_dependencies` 表管理。

#### 6.1.2 字段变更汇总

| 变更 | 内容 |
|---|---|
| 新增列 | `models.category VARCHAR(50) NOT NULL`（**单选**，枚举约束） |
| 新增列 | `models.is_adapter BOOLEAN NOT NULL DEFAULT FALSE` |
| 修改列 | `models.type`：**单选**，在 category 约束下重新定义可选值 |
| 不变 | `models.usage`：**多选** JSONB 数组，本次加枚举约束 |
| 新增表 | `model_revision_dependencies` |

**约束规则**：

- `(category, type)` 组合必须符合分类树定义（应用层枚举映射校验为主；可选配 DB CHECK 约束作为兜底，但枚举扩展时需同步维护 CHECK 表达式）。
- `is_adapter = TRUE` 时，必须在 `model_revision_dependencies` 中存在至少一条 `BASE_MODEL` 依赖（**应用层校验**，在 CreateModelRevision 事务中强制执行；DB 层不做 CHECK 约束，因依赖表写入与 revision 写入在同一事务内）。

#### 6.1.3 各 Category 对应的全量 Usage 列表（供 UI 联动筛选）

`usage` 为 JSONB 数组（**多选**），参考 HuggingFace task 体系。
**UI 联动约束**：前端在产品界面（如新建模型以及列表筛选）上，当用户选择了特定的 `category` 之后，下拉框应联动，仅列出对应 `category` 下的的所有 `type` 和下文列出的 `usage` 供用户选取。

当前阶段底层入库接口暂不强制拦截其它值；但前端和下一阶段的 DB 强约束应按以下映射关系收口：

**1. `MULTIMODAL` (多模态模型) 对应 Usage**

| 枚举值 | 中文说明 |
|---|---|
| `audio-text-to-text` | 音频文本到文本 |
| `image-text-to-text` | 图像文本到文本 |
| `image-text-to-image` | 图像文本到图像 |
| `image-text-to-video` | 图像文本到视频 |
| `visual-question-answering` | 视觉问答 |
| `document-question-answering` | 文档问答 |
| `video-text-to-text` | 视频文本到文本 |
| `visual-document-retrieval` | 视觉文档检索 |
| `any-to-any` | 任意到任意 |

**2. `CV` (视觉模型) 对应 Usage**

| 枚举值 | 中文说明 |
|---|---|
| `depth-estimation` | 深度估计 |
| `image-classification` | 图像分类 |
| `object-detection` | 目标检测 |
| `image-segmentation` | 图像分割 |
| `text-to-image` | 文本生成图像 |
| `image-to-text` | 图像生成文本 |
| `image-to-image` | 图像到图像 |
| `image-to-video` | 图像生成视频 |
| `unconditional-image-generation` | 无条件图像生成 |
| `video-classification` | 视频分类 |
| `text-to-video` | 文本生成视频 |
| `zero-shot-image-classification` | 零样本图像分类 |
| `mask-generation` | 掩码生成 |
| `zero-shot-object-detection` | 零样本目标检测 |
| `text-to-3d` | 文本生成三维模型 |
| `image-to-3d` | 图像生成三维模型 |
| `image-feature-extraction` | 图像特征提取 |
| `keypoint-detection` | 关键点检测 |
| `video-to-video` | 视频到视频 |

**3. `NLP` (自然语言模型) 对应 Usage**

| 枚举值 | 中文说明 |
|---|---|
| `text-classification` | 文本分类 |
| `token-classification` | 词元分类 |
| `table-question-answering` | 表格问答 |
| `question-answering` | 问答 |
| `zero-shot-classification` | 零样本分类 |
| `translation` | 翻译 |
| `summarization` | 摘要 |
| `feature-extraction` | 特征提取 |
| `text-generation` | 文本生成 |
| `fill-mask` | 掩码填充 |
| `sentence-similarity` | 句子相似度 |
| `text-ranking` | 文本排序 |
| `CHAT` | 对话（平台兼容老数据枚举值） |
| `EMBEDDING` | 文本向量（平台兼容老数据枚举值） |
| `RERANK` | 文本排序（平台兼容老数据枚举值） |

**4. `AUDIO` (音频模型) 对应 Usage**

| 枚举值 | 中文说明 |
|---|---|
| `text-to-speech` | 文本转语音 |
| `text-to-audio` | 文本转音频 |
| `automatic-speech-recognition` | 自动语音识别 |
| `audio-to-audio` | 音频到音频 |
| `audio-classification` | 音频分类 |
| `voice-activity-detection` | 声音活动检测 |


### 6.1.4 `specs` 与 `conf` 的双轨设计

考虑到某些类型强校验字段（如上下文长度）需要索引，而大量基座原生配置（如 transformer 层数、rope theta 等）结构复杂多变，我们采用双轨制：

1. **`specs` (规格)**：用户手动输入，严谨强校验，取必须被调度或业务检索的关键属性。
2. **`conf` (原生配置 - 新增)**：系统后台静默抓取，不校验，仅作信息补充存储。

**`conf` 字段处理策略**：
- 在 `model_revisions` 新增 `conf JSONB` 列。模型（Model）级别的 `conf` 展示时，使用其最新版本（Revision）的 `conf`。
- **抓取目标**：
  - **Adapter 模型**：优先寻找 `adapter_config.json`（或 `adapter_conf.json`），若无则寻找 `conf.json`（或 `config.json`）。
  - **非 Adapter 模型**：寻找 `conf.json`（或 `config.json`）。
- **保护机制**：若文件大小 $\le$ 1KB，则完整抓取内容并反序列化写入 DB；若大小 $>$ 1KB，则放弃抓取或仅保留基础结构（防止超大 JSON 拖垮 DB 性能），此过程由 Worker 在 `IMPORTING` 阶段异步完成。

**`specs` 校验策略**基于 `conf` 的双轨机制大幅简化：所有与模型类型强相关的属性录入，**除了 `model_family` 和 `support_thinking` 外，其余均改为可选**。

| 类型 | specs 校验策略 |
|---|---|
| `LLM` | specs 可选；`model_family` 必填；`support_thinking` 必填；`max_context_length` 改为可选, >0；Embedding 字段有则拒绝 |
| `MLLM` | 同 LLM，复用相同校验逻辑（现有代码已实现） |
| `EMBEDDING` | specs 可选；`embedding_dimensions` 可选；`embedding_tokens` 可选；LLM 字段有则拒绝 |
| `RERANK` | specs 可为空（nil）；有 specs 时拒绝 LLM/Embedding 字段传入 |
| `CV/*` 生成类 | 所有 specs 业务属性均按可选处理 |
| `CV/*` 检测/分类类 | 所有 specs 业务属性均按可选处理 |
| `AUDIO/*` | 第一阶段：不做 specs 校验，内容由入库方自行填写 |
| `OTHER` (NLP/MULTIMODAL) | 第一阶段：不做 specs 校验 |
| `LoRA Adapter` | specs 可选；`adapter_type`、`rank`、`alpha`、`target_modules`、`base_arch` 均改为可选 |

**注**：现有 `ModelSpecs` 结构体字段为：`max_context_length`、`model_family`、`support_thinking`（LLM）与 `embedding_dimensions`、`embedding_tokens`（Embedding）。新类型如需扩展内容，延伸此结构体。

**视觉模型（CV）specs 细化说明**：

**`schema_version` 的作用**：仅 CV 引入此字段。原因：CV specs 为自由 JSONB，字段结构因 type 差异大且未来演进可能性高，`schema_version` 作为版本锚点，当 schema 发生不兼容变更时可路由不同校验逻辑、无需强制迁移历史 revision；而 LLM/Embedding 等类型由 Go 强类型结构体约束，schema 演进即代码变更，不需要额外的版本字段。

由于引入 `conf` 双轨机制，原计划各 type 的业务必填字段均已降维为**可选**。
系统会直接从 `conf` 落盘的原生参数中挖掘配置，用户如遇必须修改的特性可按以下结构自愿配置（仅作示意）：

| type | 说明 | 可选字段 |
|---|---|---|
| `IMAGE_GENERATION` | 所有业务字段均可选 | `schema_version`、`input_spec`、`output_spec`、`conditioning_type` |
| `IMAGE_DETECTION` | 所有业务字段均可选 | `schema_version`、`input_spec.shape`、`output_spec`、`postprocess` |
| `IMAGE_CLASSIFICATION` | 所有业务字段均可选 | `schema_version`、`num_classes`、`input_spec.shape`、`label_format` |
| `VIDEO_GENERATION` | 所有业务字段均可选 | `schema_version`、`input_spec`、`output_spec`、`conditioning_type` |
| `VIDEO_DETECTION` | 所有业务字段均可选 | `schema_version`、`input_spec`、`output_spec` |
| `VIDEO_CLASSIFICATION` | 所有业务字段均可选 | `schema_version`、`num_classes`、`input_spec`、`label_format` |


**示例 — LLM/MLLM specs**：

```json
{
  "max_context_length": 131072,
  "model_family": "QWEN",
  "support_thinking": true
}
```

**示例 — EMBEDDING specs**：

```json
{
  "embedding_dimensions": 1536,
  "embedding_tokens": 8192
}
```

**示例 — RERANK specs**：

```json
{}
```

**示例 — 视觉模型（CV） — IMAGE_DETECTION specs**（参考）：

```json
{
  "schema_version": "1.0",
  "task_type": "DETECTION",
  "input_spec": {"shape": [3, 640, 640], "color_space": "RGB"},
  "output_spec": {"format": "BBOX", "num_classes": 80}
}
```

**示例 — LoRA Adapter specs**：

```json
{
  "adapter_type": "LORA",
  "rank": 16,
  "alpha": 32,
  "target_modules": ["q_proj", "v_proj"],
  "base_arch": "LLAMA"
}
```

---

#### 6.1.5 新增依赖关系表（关键）

新增：`model_revision_dependencies`

建议字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | UUID PRIMARY KEY | |
| `revision_id` | UUID NOT NULL | 当前 revision |
| `depends_on_revision_id` | UUID NOT NULL | 被依赖 revision |
| `dependency_type` | VARCHAR(50) NOT NULL | 见下方枚举 |
| `required` | BOOLEAN NOT NULL DEFAULT TRUE | 是否强依赖 |
| `binding_config` | JSONB NOT NULL DEFAULT '{}' | 附加绑定配置 |
| `created_at / updated_at / deleted_at` | TIMESTAMP WITH TIME ZONE | |

`dependency_type` 枚举（第一阶段支持base_model）：

| 值 | 适用场景 |
|---|---|
| `BASE_MODEL` | LoRA Adapter 基座依赖 |
| `CONTROL_BRANCH` | ControlNet 控制分支 |
| `AUX_WEIGHT` | 辅助权重（如 VAE） |
| `TEXT_ENCODER` | 双编码器中的文本编码器 |
| `CV_ENCODER` | 双编码器中的视觉编码器 |
| `PROJECTION_LAYER` | 映射层 |
| `ENSEMBLE_MEMBER` | Ensemble 成员 |

约束与索引：

- FK：`revision_id` → `model_revisions.id`（`ON DELETE CASCADE`：Adapter revision 被物理删除时，其依赖记录自动清理；实际使用软删除，此 FK 通常不会被触发）
- FK：`depends_on_revision_id` → `model_revisions.id`（不加 `ON DELETE CASCADE`；删除保护在应用层实现——先做反向依赖检查，有存活依赖则拒绝；正常流程为软删除，FK 不会被物理触发）
- UNIQUE：`(revision_id, dependency_type, depends_on_revision_id)`（`deleted_at IS NULL`）
- INDEX：`(revision_id)`、`(depends_on_revision_id)`、`(dependency_type)`、`deleted_at`

---

### 6.2 各组别入库校验策略（第一阶段）

**整体原则**：已有校验逻辑在现有代码基础上扩展；新类型校验方案未明确的第一阶段跳过 specs 校验。

#### 6.2.1 自然语言模型（NLP）

- **LLM**：`config.json` 存在；`framework` 可选（有则校验枚举合法性）；specs 中仅 `model_family` 与 `support_thinking` 必填，`max_context_length` 及其他原必填项转为可选。
- **EMBEDDING**： specs 中 `embedding_dimensions` 和 `embedding_tokens` 转为可选；LLM 字段有则拒绝。
- **RERANK**： specs 可为空（nil）；有 specs 时拒绝 LLM/Embedding 字段传入（现有代码已实现）。
- **OTHER**：`usage` 必填（如 `feature-extraction`）；`framework` 可选；specs 第一阶段不校验。

#### 6.2.2 多模态模型（MULTIMODAL）

- **MLLM**：`input_modalities` 必填；`framework` 可选。
- **OTHER**：`input_modalities` 必填（如 Vision-Language pair）；`framework` 可选。

#### 6.2.3 视觉模型（CV）

- **图片/视频生成（IMAGE_GENERATION / VIDEO_GENERATION）**：`usage` 必填；`input_spec` 与 `output_spec` 均可选；`framework` 可选。
- **图片/视频检测/分类（IMAGE_DETECTION / IMAGE_CLASSIFICATION / VIDEO_DETECTION / VIDEO_CLASSIFICATION）**：`usage(task_type)` 第一阶段强制；`input_shape`、`architecture`、`output_format`、`training_dataset` 等均转为可选；硬件约束字段仅保留扩展位，不纳入当前处理范围。
- **入库行为**：遇到业务特征缺失不拒绝入库（依赖 conf 兜底）。

#### 6.2.4 音频模型（AUDIO）

> specs 校验方案未确定，第一阶段不做 specs 校验。

- **所有 AUDIO type**：`usage` 必填；`framework` 可选；`specs` 内容由入库方自行填写，不做模式校验。

#### 6.2.5 LoRA Adapter（PEFT/Transformers）

- 第一阶段仅支持 PEFT/Transformers 格式；`adapter_config.json` 必须存在且可解析；`base_model_name_or_path` 非空。
- `category` 和 `type` **必须**被指定为 (`NLP`, `LLM`) 或 (`MULTIMODAL`, `MLLM`)。
- 创建时必须手动传入 `base_model_revision_id`（所有创建入口统一要求）。
- `base_model_revision_id` 校验通过（存在、可见、状态可用、架构兼容）才允许创建。
- Kohya/LyCORIS/Diffusers 格式不支持，入库请求直接拒绝。

---

### 6.3 场景映射与依赖规则

#### 6.3.1 LoRA Adapter

- 必须有 1 条 `BASE_MODEL` 依赖，且 `required=true`
- 必须锁定到具体 `depends_on_revision_id`（内部 UUID）
- 创建时校验 base revision 的存在、可见、状态可用、架构兼容
- **`depends_on_revision_id` 指向的 revision 必须满足 `is_adapter = false`**（即 Adapter 不能以另一个 Adapter 作为 Base）

> **无环保证（第一阶段）**：依赖关系只能由 Adapter 发出，且 Base 必须是非 Adapter revision；Adapter 不能互相依赖，Base 也不会反向依赖 Adapter。因此整个依赖图天然形成**二级单向结构（Bipartite DAG）**，无需额外 DAG 环检测。未来扩展 Ensemble/ControlNet 等多依赖场景时，再引入 BFS/DFS 的完整 DAG 校验。

#### 6.3.2 其他依赖类型（扩展预留）

`dependency_type` 表中已预留 `CONTROL_BRANCH` / `AUX_WEIGHT` / `TEXT_ENCODER` / `CV_ENCODER` / `PROJECTION_LAYER` / `ENSEMBLE_MEMBER`，供 ControlNet、双编码器、Ensemble 等多依赖场景扩展使用，第一阶段不实现。

---

### 6.4 生命周期与状态治理

不扩展现有 model/revision 主状态枚举（保持 `CREATED`/`AVAILABLE`/`UNAVAILABLE` 等不变）。

**废弃机制**：增加 `deprecated` 状态标识（保留软删除语义）。
**Adapter 基座下线处理**：不增加 `orphaned` 状态枚举。Adapter 的 base 失效时，模型状态保持不变，在 `Get/List` 接口中通过扩展的 `base_revision_status` 字段动态计算并标识（详见 §6.6.6），以此降低状态同步的复杂度。

说明：治理语义优先放 `extra_info`，不新增主状态枚举；若成为高频检索字段，再演进为独立列或索引。

---

### 6.5 API 与业务层改造（第一阶段）

结合现有 `model_api.go` 接口定义，针对“增、删、改、查”接口的全面改造计划如下：

#### 6.5.1 增：CreateModel / CreateModelRevision
- **入参（修改）**：原 `Usage` 字段由单值改为多值数组 `[]Usage` / `[]string`；新增 `Category` (必填)。
- **入参（新增）**：`IsAdapter` (bool，可选默认 false)；`BaseModelRevisionID` (Adapter必填)；`Dependencies`（暂支持 `BASE_MODEL`）。
- **流程补充**：
  1. `(category, type)` 合法性校验。
  2. `specs`schema 校验（按 category+type，大部分可选依靠 conf）。
  3. `base_model_revision_id` 校验（仅 Adapter 触发）：目标基座版本必须存在、可见、状态可用且 `is_adapter=false`（即基座本身不能是 Adapter）。
  4. 事务层：revision 创建时同事务写入 `model_revision_dependencies` 表。

#### 6.5.2 改：UpdateModel / UpdateModelRevision
- **入参（修改）**：`UpdateModelInfo` 中的 `Usage` 同步改为多值数组 `[]Usage`。
- **保护策略**：`Category`、`Type`、`IsAdapter` 不可修改（形态字段一经创建即锁定）。
- **版本控制**：对于 Revision，`base_model_revision_id` 绝不支持二次更换（需换 Base 请新建 Adapter 模型）。

#### 6.5.3 删：BatchDeleteModels / DeleteWithScope
- **API本身无结构性变动**。
- **业务逻辑补充**：
  - **不级联删除**：默认允许删除 Base Model。Adapter 失去 Base 时不触发级联删除，保留存活记录，依赖项缺失由调度层或前端展示发现。
  - **删除保护**：尝试删除 Adapter 时，必须验证无部署端 / Job 强引用。
  - `force` 模式：强制软删，无视占用情况。

#### 6.5.4 查：Get / List / Statistics

1. **GetModel / GetModelRevision**
   - **出参**：模型模型实体新增返回 `Category`、`IsAdapter`、`Usages(数组)` 字段；新增支持 `include_dependencies` 开关以返回底层完整依赖图信息。
   - **失效标注**：对 `IsAdapter=true` 的查询，接口内进行一层 Join 动态返回 `base_revision_status`（`AVAILABLE` / `UNAVAILABLE` / `NOT_FOUND`），不额外引入“孤儿状态”枚举。

2. **ListModels**
   - **入参（新增过滤条件）**：支持按 `Category []string`、`IsAdapter *bool`、`BaseModelRevisionID *string` 过来进行查询。
   - **入参（修改）**：`Usages` 从单值改由多值查询（使用 GIN 索引的包含查询：`usage @> ?`）。

3. **GetModelStatistics**
   - **现有结构**：目前仅有 `Total`、`PrivateModelsCount`、`SharedModelsCount`。
   - **改造建议**：前端模型大盘通常需要按 Domain(组别) 分类的数据总览。建议在统计响应中新增 `CategoryDistribution map[string]int64` 供大图表展示（按 NLP、CV、AUDIO 统计总数）。

---

### 6.6 Adapter 完整生命周期设计

> 以下逻辑基于现有代码 `CreateModel`（3-事务设计）、`ShareModelRevision`、`BatchDeleteModels` 扩展而来。

**核心约束（全局）**：
- Adapter 的 `base_model_revision_id` 必须精确到 UUID，不接受 latest。
- `base_model_revision_id` 所指 revision 的 `is_adapter` 必须为 `false`（Adapter 不能以另一个 Adapter 作为 Base）。
- Adapter 与 Base Model/Revision 的归属关系**相互独立**：删除一方不级联删除另一方；使用时依赖不可满足则报错。

---

#### 6.6.0 依赖关系写入时机（设计决策）

**结论：所有创建模式统一在事务1（tx1，revision 创建事务）中写入 `model_revision_dependencies`。**

理由：

| 考量维度 | tx1（选用） | tx3 之后（rejected） |
|---|---|---|
| 完整性 | revision 与依赖记录原子提交，不存在「revision 有，dep 无」的窗口 | tx1 与 dep 写入之间有空档，若 tx2/tx3 失败则需单独补偿 dep |
| 错误处理 | tx1 回滚 → dep 自动回滚，无需额外清理 | dep 写入失败需回滚或补偿已完成的 tx1/tx2 |
| 与 failover 协作 | failover 删除 stuck revision → FK ON DELETE CASCADE 自动清理 dep，无需感知 adapter 逻辑 | dep 写入在 failover 范围之外，需单独 daemon 清理 |
| worker 兼容性验证 | 兼容性校验在 tx1 **之前**同步执行（pre-check 阶段），不依赖 worker 结果 | 无额外收益，仅增加 dep 写入窗口 |
| SHARE 模式 | SHARE 无独立三事务，在 revision 副本创建事务中一并写 dep，保持一致 | — |

**pre-check 阶段**（tx1 之前，同步执行，校验失败直接拒绝不产生任何 DB 记录）：
1. base revision 存在、未软删除
2. base revision 的 `is_adapter = false`
3. base revision 处于 `AVAILABLE` 状态
4. 当前用户对 base revision 有可见权限
5. 格式/架构兼容性校验（PEFT 格式、adapter rank 等）

---

#### 6.6.1 创建：DOWNLOAD / MANUAL_UPLOAD / SAVE_AS

三种模式共享相同事务结构，仅 tx3 任务类型不同：

| 步骤 | DOWNLOAD | MANUAL_UPLOAD | SAVE_AS |
|---|---|---|---|
| pre-check | ← 5项校验（见6.6.0）→ | ← 同左 | ← 同左 |
| **tx1** | 创建 Model + Revision（`CREATED`）<br>**写入 `model_revision_dependencies`** |  ← 同左 |  ← 同左 |
| tx2 | 分配配额 | 分配配额（按 `upload_estimated_size`） | 分配配额 |
| tx3 | 下发 download worker 任务 | 生成工单（ticket）等待用户推文件 | 下发 save-as worker 任务 |

**tx1 失败**：自动回滚，dep 记录随之回滚，无需额外处理。  
**tx2/tx3 失败**：revision 留在 `CREATED`/`ALLOCATED`，failover daemon 超时后删除 revision，FK CASCADE 清理 dep 记录。

---

#### 6.6.2 创建：SHARE（分享到其他空间）

分享流程走 `ShareModelRevision`，不走 `CreateModel`。Adapter 与 Base 在分享时**完全解耦**：分享 Adapter 时不操作 base revision，用户自行确保目标空间的 base revision 已就绪。

| 步骤 | 操作 | 说明 |
|---|---|---|
| 1 | 校验 Adapter revision 归属和权限 | 同普通 Share |
| 2 | 校验用户指定的 `base_model_revision_id` | 存在、未删除、`is_adapter = false`、状态 `AVAILABLE` |
| 3 | 创建 Adapter revision 副本（目标空间） | specs/adapter_config 一同复制；**不操作 base revision** |
| 4 | 在同一事务中写入 dep 记录 | 指向用户提供的 `base_model_revision_id` |

---

#### 6.6.3 多版本管理

Adapter 模型支持多版本（多 revision），语义是**在同一个 Base Revision 上迭代 Adapter 权重**（例如不同的训练轮次、不同的超参数）。

**约束：同一 Adapter 模型的所有 revision 必须指向相同的 `base_model_revision_id`**，通过 `model_revision_dependencies` 表关联。若需要换 Base，应创建一个新的 Adapter 模型（`CreateModel`），而非在同一模型下新增 revision。

**版本管理策略（最简化）**：

| 操作 | 策略 |
|---|---|
| 新增版本 | 调用 `CreateModelRevision`，需校验入参中的 `base_model_revision_id` 与该模型已有 revision 的 base 一致；若不一致拒绝 |
| 列出版本 | 调用 `ListModelRevisions`，返回各 revision 信息，base 字段从 dep 表 join 补充 |
| 删除版本 | 同 §6.6.5 删除逻辑；dep 记录随 revision 软删（CASCADE） |

---

#### 6.6.4 编辑（Update）

**Model 级（`UpdateModel`）**：
- 可编辑：`name`、`description`、`tags`、`usage`、`frameworks`、`recommended`
- 不可编辑：`category`、`type`、`is_adapter`（形态字段创建后锁定）

**Revision 级**：
- `base_model_revision_id` **不可更换**（与 §6.6.3 约束一致，同一 Adapter 模型的所有 revision 绑定同一个 Base）。
- 可编辑：`readme`（通过 `UpdateModelRevisionReadme`）。

---

#### 6.6.5 删除

**原则：不级联删除，调用侧报错即可。**

**删除 Base Model/Revision**：

| 场景 | 策略 |
|---|---|
| 普通/force | 直接允许删除，不做反向依赖检查；依赖它的 Adapter 后续部署时报 `BASE_RECV_NOT_FOUND` |

**删除 Adapter Model/Revision**：

| 场景 | 策略 |
|---|---|
| 普通删除 | 检查 in-use（被 Job 引用）；无引用则允许软删；dep 记录 FK CASCADE 随之软删 |
| force 删除 | 跳过 in-use 检查，强制软删；记录审计日志 |

> 不引入 `orphaned` 状态，降低复杂度。如后续孤儿 Adapter 大量积累，再补清理 daemon。

---

#### 6.6.6 失效 Adapter 的发现与标注

**不引入新接口，也不引入 `orphaned` 状态**，通过扩展现有响应字段低成本实现失效 Adapter 的可见性。

**方案**：`GetModelRevision` 和 `ListModelRevisions` 对 `is_adapter = true` 的 revision，返回时额外 LEFT JOIN `model_revision_dependencies` + `model_revisions`，计算并追加：

```json
"base_revision_status": "AVAILABLE" | "UNAVAILABLE" | "NOT_FOUND"
```

| 取值 | 含义 |
|---|---|
| `AVAILABLE` | base revision 正常，Adapter 可正常部署 |
| `UNAVAILABLE` | base revision 存在但状态非 AVAILABLE（如 `IMPORTING`、`UNAVAILABLE`） |
| `NOT_FOUND` | base revision 已软删除，或 dep 记录指向不存在的 revision |

- 该字段仅在 `is_adapter = true` 时有意义。
- 计算是一次 LEFT JOIN，与 revision 查询合并，无额外接口或异步任务。
- 前端根据此字段在 Adapter 卡片上展示警告，引导用户处理。
- 如后续需要批量查询失效 Adapter，在 `ListModelRevisions` 上增加 `has_valid_base=false` 过滤参数即可。

**批量清理失效 Adapter（不需要新接口）**：

第一阶段，UI 侧两步完成批量清理，无需新接口：

1. `ListModelRevisions(is_adapter=true, has_valid_base=false)` → 拿到所有失效 Adapter revision 列表
2. `BatchDeleteModelRevisions(ids)` → 批量删除

这两个接口均已存在（`ListModelRevisions` 需扩展 `has_valid_base` 过滤参数，`BatchDeleteModelRevisions` 现有接口无需改动）。

> **第二阶段可选**：如清理场景高频，可封装一个 `CleanupOrphanedAdapters` 接口，内部原子执行上述两步，并返回清理报告（清理数量、失败 ID 列表等）。

---

#### 6.6.7 边界情况

| 场景 | 处理策略 |
|---|---|
| 创建时 base revision 状态为 `IMPORTING`/`UNAVAILABLE` | pre-check 拒绝 |
| 创建时 base revision 已软删除 | pre-check 拒绝 |
| 多个 Adapter 共享同一 base revision，base 被删 | 各 Adapter 独立留存，部署时各自报错 |
| Adapter 已 share 到多个空间，source 侧 Adapter revision 被删 | 目标空间副本独立存在，不受影响 |
| `UpdateModel` 尝试修改 `is_adapter` | 拒绝；形态字段不可变 |
| SHARE 时用户指定的 base revision 状态非 `AVAILABLE` | 拒绝 |

### 6.7 部署配方输出（扩展能力）

该能力作为未来扩展方向：仓库输出标准部署配方，供调度层消费。

```json
{
  "base_model": "registry://language/Qwen2.5-7B-Instruct",
  "adapter": "registry://language/Qwen2.5-7B-medical-lora",
  "load_strategy": "dynamic",
  "framework": "vllm",
  "framework_args": "--enable-lora --max-lora-rank 16"
}
```

---

### 6.8 前端适配建议 (Frontend Adjustments)

按照新的分类体系与 Adapter 依赖模型，建议前端交互进行以下几点关键重构：

**1. 分类导航与列表筛选 (Navigation & Filtering)**
- **淘汰扁平的 Type 选框**：将原先基于 `Type` 一把抓的下拉框，改进为基于 `Category` 的顶级 Tab 或主筛选器（语言、视觉、多模态、音频）。
- **级联筛选方案**：正如 `6.1.3` 小节所述，当用户点选某 `Category` 时，再级联展开对应的 `Type` 和 `Usage` 列表。
- **适配器快速查看**：在列表中建议增加一个 “仅查看 Adapter (LoRA)” 的快捷 Switch 过滤按钮。

**2. 模型创建与编辑表单 (Create/Edit Form)**
- **Usage 组件重构**：将原 `Usage`（用途）的单选框替换为 **多选下拉框 (Multi-select)** 或 Tag 选择器。
- **Adapter 模式分流**：
  - 新增一处清晰的 `IsAdapter (是否为由微调产生的 Adapter 权重)` 开关。
  - 打开后，前端需强制展示一个必填的模型选取器：`选择基础基座模型 (Base Model Revision)`，并提供关联列表供检索点选。
- **动态 Specs 表单**：所有针对 `specs` 的参数输入框（如 Embedding Dimensions），除 LLM 的 `model_family` 等少数特定字段维持必填外，其余全部调整为可选折叠面板；提示用户“通常系统可自动解析配置，特殊场景可手工指定”。

**3. 模型大盘与卡片展示 (Model Cards & Dashboard)**
- **基座失联告警**：在卡片渲染模型列表时，通过判断接口返回的 `base_revision_status`，对于状态是 `UNAVAILABLE` 或 `NOT_FOUND` 的 Adapter 模型卡片，**应渲染明显的警告图标**（如：“⚠️ 基座模型不可用/已下线，当前 Adapter 无法部署”），引导用户清理废弃项。
- **统计视图更新**：如果 Dashboard 大屏包含模型占比的梳理饼图，需要从原有的 `Type` 维度升级为 `Category` 维度，使聚合数据更收敛和易读。

---

## 7. SQL 草案

### 7.1 models 表变更

```sql
-- 迁移策略：分三步上线，避免存量非自然语言模型被错误默认为 NLP
-- Step 1: 先加 NULLABLE 列（不设 DEFAULT，拒绝存量污染）
ALTER TABLE models ADD COLUMN IF NOT EXISTS category VARCHAR(50);

-- 新增 is_adapter 列（默认 false，存量数据安全）
ALTER TABLE models ADD COLUMN IF NOT EXISTS is_adapter BOOLEAN NOT NULL DEFAULT FALSE;

-- Step 2: 数据迁移——按存量 type 映射补录 category（需按实际枚举覆盖完整）
UPDATE models SET category = 'NLP'   WHERE type IN ('LLM', 'EMBEDDING', 'RERANK', 'OTHER') AND category IS NULL;
UPDATE models SET category = 'MULTIMODAL' WHERE type IN ('MLLM', 'OTHER') AND category IS NULL;
UPDATE models SET category = 'CV'     WHERE type IN ('IMAGE_GENERATION', 'IMAGE_DETECTION', 'IMAGE_CLASSIFICATION', 'VIDEO_GENERATION', 'VIDEO_DETECTION', 'VIDEO_CLASSIFICATION') AND category IS NULL;
UPDATE models SET category = 'AUDIO'      WHERE type IN ('MLLM', 'MULTIMODAL_TASK') AND category IS NULL;
-- 兜底：未能映射的暂标为 NLP，迁移后需人工复核
UPDATE models SET category = 'NLP'   WHERE category IS NULL;

-- Step 3: 补录完成后加 NOT NULL 约束
ALTER TABLE models ALTER COLUMN category SET NOT NULL;

-- 建议索引
CREATE INDEX IF NOT EXISTS idx_models_category ON models(category) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_models_category_type ON models(category, type) WHERE deleted_at IS NULL;
-- is_adapter=false 为绝大多数，仅对 true 建稀疏索引
CREATE INDEX IF NOT EXISTS idx_models_is_adapter ON models(is_adapter) WHERE is_adapter = TRUE AND deleted_at IS NULL;
```

### 7.2 model_revision_dependencies 表

```sql
CREATE TABLE IF NOT EXISTS model_revision_dependencies (
    id UUID PRIMARY KEY,
    revision_id UUID NOT NULL,
    depends_on_revision_id UUID NOT NULL,
    dependency_type VARCHAR(50) NOT NULL,
    required BOOLEAN NOT NULL DEFAULT TRUE,
    binding_config JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP WITH TIME ZONE,
    FOREIGN KEY (revision_id) REFERENCES model_revisions(id) ON DELETE CASCADE,
    FOREIGN KEY (depends_on_revision_id) REFERENCES model_revisions(id)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_mrd_unique
ON model_revision_dependencies(revision_id, dependency_type, depends_on_revision_id)
WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_mrd_revision_id
ON model_revision_dependencies(revision_id) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_mrd_depends_on_revision_id
ON model_revision_dependencies(depends_on_revision_id) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_mrd_dependency_type
ON model_revision_dependencies(dependency_type) WHERE deleted_at IS NULL;
```

---

### 7.3 索引策略

#### 7.3.1 核心查询模式分析

| 查询场景 | 过滤条件 | 需覆盖索引 |
|---|---|---|
| 按组别/类型列表模型 | `category`, `type`, `deleted_at` | `(category, type)` 复合索引 |
| 按 adapter 过滤 | `is_adapter = TRUE`, `deleted_at` | 稀疏索引（`is_adapter = TRUE`） |
| 按 usage/tags 过滤 | JSONB 数组包含查询 | GIN 索引（已有） |
| 查询某 revision 的所有依赖 | `revision_id` | `idx_mrd_revision_id` |
| 删除前反查被依赖关系 | `depends_on_revision_id` | `idx_mrd_depends_on_revision_id` |

#### 7.3.2 `models` 表 — 新增索引

```sql
-- category 单独索引（快速按领域过滤）
CREATE INDEX IF NOT EXISTS idx_models_category
ON models(category) WHERE deleted_at IS NULL;

-- (category, type) 复合索引（最常见的二级过滤）
CREATE INDEX IF NOT EXISTS idx_models_category_type
ON models(category, type) WHERE deleted_at IS NULL;

-- is_adapter 稀疏索引（adapter 占比极低，用稀疏索引避免写放大）
CREATE INDEX IF NOT EXISTS idx_models_is_adapter
ON models(is_adapter) WHERE is_adapter = TRUE AND deleted_at IS NULL;
```

**不建议**为 `specs`（JSONB）加全局 GIN 索引：CV specs 字段结构差异大，GIN 开销高且查询模式不固定，等出现具体慢 SQL 后再按表达式建局部索引。

#### 7.3.3 `model_revision_dependencies` 表 — 已有索引说明

| 索引 | 用途 |
|---|---|
| `UNIQUE (revision_id, dependency_type, depends_on_revision_id) WHERE deleted_at IS NULL` | 防止同一 revision 对同一 base 重复建依赖 |
| `(revision_id) WHERE deleted_at IS NULL` | 按 adapter revision 查询其所有依赖 |
| `(depends_on_revision_id) WHERE deleted_at IS NULL` | 反查依赖某 base 的所有 adapter（删除保护） |
| `(dependency_type) WHERE deleted_at IS NULL` | 按依赖类型批量查询（扩展预留） |

#### 7.3.4 索引维护原则

- **全部加 `WHERE deleted_at IS NULL`**：软删除数据随时间积累，过滤掉可大幅降低索引体积和扫描成本。
- **避免过早复合索引**：`(category, type, is_adapter)` 三列组合无实测慢 SQL 场景，待出现后再添加。
- **JSONB 字段**（`usage`、`tags`、`frameworks`）：现有 GIN 索引已覆盖 `@>` 数组包含查询，无需改动。
- **按慢 SQL 驱动**：新索引原则上在发现实际性能问题后再补加，不预建未经验证的索引。

---

## 8. 分阶段实施计划

### 第一阶段（当前必须完成）

- [ ] 落地 `models.category` + `models.is_adapter` 新列与迁移脚本
- [ ] 落地 `models.type` 按 category 分层枚举约束
- [ ] 落地 `specs` 类型化校验（按 category+type 路由）
- [ ] 完成各组别模型基本入库与查询
- [ ] 新增 `model_revision_dependencies`（至少支持 `BASE_MODEL`）
- [ ] Adapter 创建强制传 `base_model_revision_id` 并完成创建前校验
- [ ] 创建时与 revision 同事务写入 `BASE_MODEL` 依赖
- [ ] 完成分享前依赖可见性校验、删除前反向依赖检查（无级联删除）
- [ ] 完成删除保护、被依赖检测
- [ ] 不引入硬件约束处理逻辑（仅保留扩展位）

### 未来扩展方向（暂不做）

- ControlNet/双编码器/Ensemble 多依赖模板化
- 全量 DAG 校验与依赖图递归展开
- 部署配方输出与索引优化
- 音频模型 specs 精细化

---

## 9. 风险与规避

| 风险 | 规避措施 |
|---|---|
| 循环依赖导致部署死循环 | 入库/变更时做 DAG 检测 |
| Adapter 与 Base 不兼容 | 创建期 + 部署期双阶段校验 |
| 查询性能退化 | 按慢 SQL 增补索引，避免过早过度索引 |
| 老数据无 category | 兼容读取，按存量 type 批量补录默认值，新增数据强约束 |
| category/type 非法组合 | 应用层枚举映射校验 + DB CHECK 约束双保险 |

---

## 10. 验收标准

- 能按组别（category）+ 类型（type）创建并查询各类模型。
- `(category, type)` 非法组合时明确拒绝并返回错误码。
- LoRA revision 必须绑定 Base Revision，且锁定具体 revision UUID。
- 入库缺关键字段时按规则拒绝并返回明确错误码。
- 删除被依赖的 base revision 时默认拒绝，force 模式记录审计。
- 当前版本不要求实现硬件约束处理能力。

---

## 11. 结论

该方案通过"**组别分层 + 类型约束 + 规格标准化 + 依赖结构化**"四层递进，解决了平台模型种类爆炸带来的分类混乱、入库校验缺位和依赖关系弱约束三大问题。  
它不是为某一形态模型打补丁，而是为未来更多组合模型形态构建统一分类底座，技术路径合理、可分阶段落地、风险可控。

---

## 12. 上会反馈

> 以下为原始反馈内容，已在正文方案中吸收落地：

- 模型类型和模型 tag 进行重构，参考 HuggingFace
- 顶级类型（即本文 `category`）：自然语言模型、多模态模型、视觉模型（CV）、音频模型（会议原始反馈为"视觉 / 自然语言 / 多模态 / 其他"，经评审后扩展为四组别，增加音频模型，去除"其他"顶级类）
- `usage` 体系参考 HuggingFace task 标签（如 `text-generation`、`feature-extraction`），复用现有 `usage` 字段，不新增独立列
- `is_adapter` 加新 bool 列，默认 false（已采纳，见 §6.1.1）
- 删除不做级联删除，应用层做反向依赖检查（已采纳，见 §6.6.3 / §7.2）
- 基础模型精确到 revision UUID，Adapter 也支持 revision 粒度（已采纳，见 §6.3.1）
- 分享等创建方式由用户保证基础模型正确（已采纳，见 §6.6.2）
- 产品同步做 UI 改造方案（待产品侧跟进）