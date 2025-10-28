-- 测试模型数据
-- 包含13个测试模型，覆盖LLM、EMBEDDING、RERANK、MLLM等类型
-- 支持HUGGINGFACE_MIRROR和MODELSCOPE两种来源
-- 包含不同状态：AVAILABLE、IMPORTING、UNAVAILABLE
-- 包含不同导入方法：DOWNLOAD、MANUAL_UPLOAD、SAVE_AS


INSERT INTO models (
    id, name, type, usage, language, creator_id,
    builtin, recommended, cluster_id, organization_id, project_id, owner_id, owner_type,
    frameworks, description, readme, state,
    created_at, updated_at, deleted_at,
    source_website, source_model_id,
    specs, extra_info
) VALUES
(
    '5d6367c2-17a8-4d2a-b9ce-dd070229e442'::UUID,                    -- id
    'Qwen2.5-7B-Instruct',                        -- name
    'LLM',                        -- type
    'CHAT',                       -- usage
    'CN_EN',                    -- language
    1,                    -- creator_id
    true,          -- builtin
    true,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    NULL,  -- organization_id
    NULL,  -- project_id
    1,                      -- owner_id
    4,                      -- owner_type (4=PLATFORM)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    'Qwen2.5-7B-Instruct是阿里云开发的多语言大语言模型',                 -- description
    E'# Qwen2.5-7B-Instruct

## 模型简介
Qwen2.5-7B-Instruct是阿里云开发的多语言大语言模型',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-17T09:19:08.950144+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:52.073848+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'Qwen/Qwen2.5-7B-Instruct',             -- source_model_id
    '{"max_context_length": 32768, "model_family": "Qwen", "support_thinking": true}'::JSONB,    -- specs
    '{"input_example": [{"role": "user", "content": "\u8bf7\u4ecb\u7ecd\u4e00\u4e0b\u8fd9\u4e2a\u6a21\u578b\u7684\u529f\u80fd"}], "tags": ["test", "demo", "production-ready"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    '26dc0915-25fe-4100-a8d9-73ad1edc36d9'::UUID,                    -- id
    'BGE-M3',                        -- name
    'EMBEDDING',                        -- type
    'EMBEDDING',                       -- usage
    'CN_EN',                    -- language
    1,                    -- creator_id
    true,          -- builtin
    true,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    NULL,  -- organization_id
    NULL,  -- project_id
    1,                      -- owner_id
    4,                      -- owner_type (4=PLATFORM)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    'BGE-M3是多语言文本向量化模型',                 -- description
    E'# BGE-M3

## 模型简介
BGE-M3是多语言文本向量化模型',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-17T09:21:22.992753+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:22.891437+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'BAAI/bge-m3',             -- source_model_id
    '{"embedding_dimensions": 1024, "embedding_tokens": 8192}'::JSONB,    -- specs
    '{"input_example": [{"role": "user", "content": "\u8bf7\u4ecb\u7ecd\u4e00\u4e0b\u8fd9\u4e2a\u6a21\u578b\u7684\u529f\u80fd"}], "tags": ["test", "demo", "production-ready"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    '5889c803-be60-4075-9fcf-d4b5325dc780'::UUID,                    -- id
    'BGE-Reranker-v2-M3',                        -- name
    'RERANK',                        -- type
    'RERANK',                       -- usage
    'CN_EN',                    -- language
    1,                    -- creator_id
    true,          -- builtin
    true,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    NULL,  -- organization_id
    NULL,  -- project_id
    1,                      -- owner_id
    4,                      -- owner_type (4=PLATFORM)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    'BGE-Reranker-v2-M3是轻量级多语言重排序模型',                 -- description
    E'# BGE-Reranker-v2-M3

## 模型简介
BGE-Reranker-v2-M3是轻量级多语言重排序模型

## 技术规格
- 模型类型: RERANK
- 源模型: BAAI/bge-reranker-v2-m3
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("BAAI/bge-reranker-v2-m3")
tokenizer = AutoTokenizer.from_pretrained("BAAI/bge-reranker-v2-m3")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-17T09:18:11.792543+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:13.856168+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'BAAI/bge-reranker-v2-m3',             -- source_model_id
    '{}'::JSONB,    -- specs (RERANK类型不再支持specs)
    '{"input_example": [{"role": "user", "content": "\u8bf7\u4ecb\u7ecd\u4e00\u4e0b\u8fd9\u4e2a\u6a21\u578b\u7684\u529f\u80fd"}], "tags": ["test", "demo", "production-ready"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    'c0405ea3-74e9-4c9c-a9ec-7cfa11f01822'::UUID,                    -- id
    'Qwen-VL-7B-Instruct',                        -- name
    'MLLM',                        -- type
    'CHAT',                       -- usage
    'CN_EN',                    -- language
    1,                    -- creator_id
    true,          -- builtin
    true,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    NULL,  -- organization_id
    NULL,  -- project_id
    1,                      -- owner_id
    4,                      -- owner_type (4=PLATFORM)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    'Qwen-VL-7B-Instruct是多模态大语言模型',                 -- description
    E'# Qwen-VL-7B-Instruct

## 模型简介
Qwen-VL-7B-Instruct是多模态大语言模型',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-17T09:22:06.756018+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:54.190041+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'Qwen/Qwen-VL-7B-Instruct',             -- source_model_id
    '{"max_context_length": 8192, "model_family": "Qwen-VL", "support_thinking": true}'::JSONB,    -- specs
    '{"input_example": [{"role": "user", "content": "\u8bf7\u4ecb\u7ecd\u4e00\u4e0b\u8fd9\u4e2a\u6a21\u578b\u7684\u529f\u80fd"}], "tags": ["test", "demo", "production-ready"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    '4f15b8cd-afea-4b9a-abb5-62386491b09a'::UUID,                    -- id
    'Mixtral-8x7B-Instruct-v0.1',                        -- name
    'MLLM',                        -- type
    'CHAT',                       -- usage
    'EN',                    -- language
    1,                    -- creator_id
    true,          -- builtin
    true,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    NULL,  -- organization_id
    NULL,  -- project_id
    1,                      -- owner_id
    4,                      -- owner_type (4=PLATFORM)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    'Mixtral-8x7B-Instruct是专家混合模型',                 -- description
    E'# Mixtral-8x7B-Instruct-v0.1

## 模型简介
Mixtral-8x7B-Instruct是专家混合模型',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-17T09:19:23.667186+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:39.701418+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'mistralai/Mixtral-8x7B-Instruct-v0.1',             -- source_model_id
    '{"max_context_length": 32768, "model_family": "Mixtral", "support_thinking": false}'::JSONB,    -- specs
    '{"input_example": [{"role": "user", "content": "\u8bf7\u4ecb\u7ecd\u4e00\u4e0b\u8fd9\u4e2a\u6a21\u578b\u7684\u529f\u80fd"}], "tags": ["test", "demo", "production-ready"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    '7af0abb1-e43e-487e-a430-308203d7e7b0'::UUID,                    -- id
    'ChatGLM3-6B',                        -- name
    'LLM',                        -- type
    'CHAT',                       -- usage
    'CN_EN',                    -- language
    1,                    -- creator_id
    true,          -- builtin
    true,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    NULL,  -- organization_id
    NULL,  -- project_id
    1,                      -- owner_id
    4,                      -- owner_type (4=PLATFORM)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    'ChatGLM3-6B是智谱AI开发的中文对话大语言模型',                 -- description
    E'# ChatGLM3-6B

## 模型简介
ChatGLM3-6B是智谱AI开发的中文对话大语言模型

## 技术规格
- 模型类型: LLM
- 源模型: ZhipuAI/chatglm3-6b
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("ZhipuAI/chatglm3-6b")
tokenizer = AutoTokenizer.from_pretrained("ZhipuAI/chatglm3-6b")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-17T09:19:23.384993+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:28.773044+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'MODELSCOPE',              -- source_website
    'ZhipuAI/chatglm3-6b',             -- source_model_id
    '{"max_context_length": 8192, "model_family": "ChatGLM", "support_thinking": true}'::JSONB,    -- specs
    '{"input_example": [{"role": "user", "content": "\u8bf7\u4ecb\u7ecd\u4e00\u4e0b\u8fd9\u4e2a\u6a21\u578b\u7684\u529f\u80fd"}], "tags": ["test", "demo", "production-ready"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    'e0678d7d-bb81-43f3-a080-4a9b934c6e78'::UUID,                    -- id
    'BGE-large-zh-v1.5',                        -- name
    'EMBEDDING',                        -- type
    'EMBEDDING',                       -- usage
    'CN',                    -- language
    1,                    -- creator_id
    true,          -- builtin
    true,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    NULL,  -- organization_id
    NULL,  -- project_id
    1,                      -- owner_id
    4,                      -- owner_type (4=PLATFORM)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    'BGE-large-zh-v1.5是专门针对中文优化的文本向量化模型',                 -- description
    E'# BGE-large-zh-v1.5

## 模型简介
BGE-large-zh-v1.5是专门针对中文优化的文本向量化模型

## 技术规格
- 模型类型: EMBEDDING
- 源模型: BAAI/bge-large-zh-v1.5
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("BAAI/bge-large-zh-v1.5")
tokenizer = AutoTokenizer.from_pretrained("BAAI/bge-large-zh-v1.5")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-17T09:18:17.479589+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:21.518744+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'MODELSCOPE',              -- source_website
    'BAAI/bge-large-zh-v1.5',             -- source_model_id
    '{"embedding_dimensions": 1024, "embedding_tokens": 512}'::JSONB,    -- specs
    '{"input_example": [{"role": "user", "content": "\u8bf7\u4ecb\u7ecd\u4e00\u4e0b\u8fd9\u4e2a\u6a21\u578b\u7684\u529f\u80fd"}], "tags": ["test", "demo", "production-ready"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    'eae52c01-5e41-4ff7-9d45-d8bb7bbf6f8b'::UUID,                    -- id
    'CodeLlama-7B-Python',                        -- name
    'LLM',                        -- type
    'CHAT',                       -- usage
    'OTHERS',                    -- language
    1,                    -- creator_id
    true,          -- builtin
    true,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    NULL,  -- organization_id
    NULL,  -- project_id
    1,                      -- owner_id
    4,                      -- owner_type (4=PLATFORM)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    'CodeLlama-7B-Python是专门用于Python代码生成的编程语言模型',                 -- description
    E'# CodeLlama-7B-Python

## 模型简介
CodeLlama-7B-Python是专门用于Python代码生成的编程语言模型

## 技术规格
- 模型类型: LLM
- 源模型: codellama/CodeLlama-7b-Python-hf
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("codellama/CodeLlama-7b-Python-hf")
tokenizer = AutoTokenizer.from_pretrained("codellama/CodeLlama-7b-Python-hf")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    'IMPORTING',                       -- state
    '2025-09-17T09:21:52.132607+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:29.914141+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'codellama/CodeLlama-7b-Python-hf',             -- source_model_id
    '{"max_context_length": 16384, "model_family": "CodeLlama", "support_thinking": true}'::JSONB,    -- specs
    '{"input_example": [{"role": "user", "content": "\u8bf7\u4ecb\u7ecd\u4e00\u4e0b\u8fd9\u4e2a\u6a21\u578b\u7684\u529f\u80fd"}], "tags": ["test", "demo", "production-ready"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    '868b23e6-2d63-4ea2-a1fb-a13b962d96c3'::UUID,                    -- id
    'Whisper-Large-v3',                        -- name
    'MLLM',                        -- type
    'CHAT',                       -- usage
    'OTHERS',                    -- language
    1,                    -- creator_id
    true,          -- builtin
    true,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    NULL,  -- organization_id
    NULL,  -- project_id
    1,                      -- owner_id
    4,                      -- owner_type (4=PLATFORM)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    'Whisper-Large-v3是OpenAI开发的多语言语音识别模型',                 -- description
    E'# Whisper-Large-v3

## 模型简介
Whisper-Large-v3是OpenAI开发的多语言语音识别模型

## 技术规格
- 模型类型: MLLM
- 源模型: openai/whisper-large-v3
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("openai/whisper-large-v3")
tokenizer = AutoTokenizer.from_pretrained("openai/whisper-large-v3")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    'UNAVAILABLE',                       -- state
    '2025-09-17T09:18:16.388335+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:27.286202+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'openai/whisper-large-v3',             -- source_model_id
    '{"max_context_length": 448, "model_family": "Whisper", "support_thinking": false}'::JSONB,    -- specs
    '{"input_example": [{"role": "user", "content": "\u8bf7\u4ecb\u7ecd\u4e00\u4e0b\u8fd9\u4e2a\u6a21\u578b\u7684\u529f\u80fd"}], "tags": ["test", "demo", "production-ready"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    '7d178305-f827-4d49-bdeb-eebe7cd5017f'::UUID,                    -- id
    'Llama-2-7B-Chat',                        -- name
    'LLM',                        -- type
    'CHAT',                       -- usage
    'EN',                    -- language
    1,                    -- creator_id
    true,          -- builtin
    true,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    NULL,  -- organization_id
    NULL,  -- project_id
    1,                      -- owner_id
    4,                      -- owner_type (4=PLATFORM)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    'Llama-2-7B-Chat是Meta开发的开源对话大语言模型',                 -- description
    E'# Llama-2-7B-Chat

## 模型简介
Llama-2-7B-Chat是Meta开发的开源对话大语言模型

## 技术规格
- 模型类型: LLM
- 源模型: meta-llama/Llama-2-7b-chat-hf
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("meta-llama/Llama-2-7b-chat-hf")
tokenizer = AutoTokenizer.from_pretrained("meta-llama/Llama-2-7b-chat-hf")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-17T09:21:52.585526+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:07.354973+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'meta-llama/Llama-2-7b-chat-hf',             -- source_model_id
    '{"max_context_length": 4096, "model_family": "Llama", "support_thinking": true}'::JSONB,    -- specs
    '{"input_example": [{"role": "user", "content": "\u8bf7\u4ecb\u7ecd\u4e00\u4e0b\u8fd9\u4e2a\u6a21\u578b\u7684\u529f\u80fd"}], "tags": ["test", "demo", "production-ready"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    'cccb14b4-37ed-4c21-b4a6-1548c134711a'::UUID,                    -- id
    'Stable-Diffusion-v1.5',                        -- name
    'MLLM',                        -- type
    'CHAT',                       -- usage
    'OTHERS',                    -- language
    1,                    -- creator_id
    true,          -- builtin
    true,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    NULL,  -- organization_id
    NULL,  -- project_id
    1,                      -- owner_id
    4,                      -- owner_type (4=PLATFORM)
    '["pytorch", "diffusers"]'::JSONB,  -- frameworks
    'Stable-Diffusion-v1.5是开源的文本到图像生成模型',                 -- description
    E'# Stable-Diffusion-v1.5

## 模型简介
Stable-Diffusion-v1.5是开源的文本到图像生成模型

## 技术规格
- 模型类型: MLLM
- 源模型: runwayml/stable-diffusion-v1-5
- 支持框架: pytorch, diffusers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("runwayml/stable-diffusion-v1-5")
tokenizer = AutoTokenizer.from_pretrained("runwayml/stable-diffusion-v1-5")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-17T09:22:31.096406+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:16.557473+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'runwayml/stable-diffusion-v1-5',             -- source_model_id
    '{"max_context_length": 77, "model_family": "StableDiffusion", "support_thinking": false}'::JSONB,    -- specs
    '{"input_example": [{"role": "user", "content": "\u8bf7\u4ecb\u7ecd\u4e00\u4e0b\u8fd9\u4e2a\u6a21\u578b\u7684\u529f\u80fd"}], "tags": ["test", "demo", "production-ready"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    'e8e77328-f2a1-4895-ad55-7dac8b8cd051'::UUID,                    -- id
    'GPT-2-Large',                        -- name
    'LLM',                        -- type
    'CHAT',                       -- usage
    'EN',                    -- language
    1,                    -- creator_id
    true,          -- builtin
    true,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    NULL,  -- organization_id
    NULL,  -- project_id
    1,                      -- owner_id
    4,                      -- owner_type (4=PLATFORM)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    'GPT-2-Large是OpenAI开发的大规模语言模型',                 -- description
    E'# GPT-2-Large

## 模型简介
GPT-2-Large是OpenAI开发的大规模语言模型

## 技术规格
- 模型类型: LLM
- 源模型: gpt2-large
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("gpt2-large")
tokenizer = AutoTokenizer.from_pretrained("gpt2-large")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    'IMPORTING',                       -- state
    '2025-09-17T09:22:06.739244+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:09.843162+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'gpt2-large',             -- source_model_id
    '{"max_context_length": 1024, "model_family": "GPT", "support_thinking": true}'::JSONB,    -- specs
    '{"input_example": [{"role": "user", "content": "\u8bf7\u4ecb\u7ecd\u4e00\u4e0b\u8fd9\u4e2a\u6a21\u578b\u7684\u529f\u80fd"}], "tags": ["test", "demo", "production-ready"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    '34f794c4-1129-45df-9e97-b949f335368b'::UUID,                    -- id
    'BERT-Large-Uncased',                        -- name
    'EMBEDDING',                        -- type
    'EMBEDDING',                       -- usage
    'EN',                    -- language
    1,                    -- creator_id
    true,          -- builtin
    true,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    NULL,  -- organization_id
    NULL,  -- project_id
    1,                      -- owner_id
    4,                      -- owner_type (4=PLATFORM)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    'BERT-Large-Uncased是Google开发的大规模预训练语言模型',                 -- description
    E'# BERT-Large-Uncased

## 模型简介
BERT-Large-Uncased是Google开发的大规模预训练语言模型

## 技术规格
- 模型类型: EMBEDDING
- 源模型: bert-large-uncased
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("bert-large-uncased")
tokenizer = AutoTokenizer.from_pretrained("bert-large-uncased")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    'UNAVAILABLE',                       -- state
    '2025-09-17T09:21:40.358419+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:57.578779+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'bert-large-uncased',             -- source_model_id
    '{"embedding_dimensions": 1024, "embedding_tokens": 512}'::JSONB,    -- specs
    '{"input_example": [{"role": "user", "content": "\u8bf7\u4ecb\u7ecd\u4e00\u4e0b\u8fd9\u4e2a\u6a21\u578b\u7684\u529f\u80fd"}], "tags": ["test", "demo", "production-ready"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO model_revision_sources (
    id, source_website, source_model_id, source_version,
    created_at, updated_at, deleted_at, status, file_storage_path
) VALUES
(
    '0d7628a5-91fe-4be1-83a2-1328528b229f'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'Qwen/Qwen2.5-7B-Instruct',             -- source_model_id
    'v1.0.0',              -- source_version
    '2025-09-17T09:19:08.950144+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:52.073848+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                     -- status
    'pvc://model-storage:/models/Qwen_Qwen2.5-7B-Instruct/v1.0.0'           -- file_storage_path
),

(
    'd87e2374-d7b9-43c2-89c4-d3442a8b20a6'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'BAAI/bge-m3',             -- source_model_id
    'v1.0.0',              -- source_version
    '2025-09-17T09:21:22.992753+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:22.891437+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                     -- status
    'pvc://model-storage:/models/BAAI_bge-m3/v1.0.0'           -- file_storage_path
),

(
    '0ab50bfc-d534-44a8-ba1c-4b3360b571a8'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'BAAI/bge-reranker-v2-m3',             -- source_model_id
    'v1.0.0',              -- source_version
    '2025-09-17T09:18:11.792543+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:13.856168+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                     -- status
    'pvc://model-storage:/models/BAAI_bge-reranker-v2-m3/v1.0.0'           -- file_storage_path
),

(
    'dfd43fcd-b308-436e-964c-0c513e37cb6e'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'Qwen/Qwen-VL-7B-Instruct',             -- source_model_id
    'v1.0.0',              -- source_version
    '2025-09-17T09:22:06.756018+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:54.190041+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                     -- status
    'pvc://model-storage:/models/Qwen_Qwen-VL-7B-Instruct/v1.0.0'           -- file_storage_path
),

(
    '1ac7694e-93a6-4c76-9e75-556fa22bf768'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'mistralai/Mixtral-8x7B-Instruct-v0.1',             -- source_model_id
    'v1.0.0',              -- source_version
    '2025-09-17T09:19:23.667186+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:39.701418+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                     -- status
    'pvc://model-storage:/models/mistralai_Mixtral-8x7B-Instruct-v0.1/v1.0.0'           -- file_storage_path
),

(
    '2f93ffab-1fe8-4be2-94de-ea1e0607ced6'::UUID,                    -- id
    'MODELSCOPE',              -- source_website
    'ZhipuAI/chatglm3-6b',             -- source_model_id
    'v1.0.0',              -- source_version
    '2025-09-17T09:19:23.384993+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:28.773044+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                     -- status
    'pvc://model-storage:/models/ZhipuAI_chatglm3-6b/v1.0.0'           -- file_storage_path
),

(
    '4062dcdd-df43-42cf-a949-bc7ea4e8fcc5'::UUID,                    -- id
    'MODELSCOPE',              -- source_website
    'BAAI/bge-large-zh-v1.5',             -- source_model_id
    'v1.0.0',              -- source_version
    '2025-09-17T09:18:17.479589+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:21.518744+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                     -- status
    'pvc://model-storage:/models/BAAI_bge-large-zh-v1.5/v1.0.0'           -- file_storage_path
),

(
    'ac3fc2ee-bff8-49ff-9ba8-17f03bdb765e'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'codellama/CodeLlama-7b-Python-hf',             -- source_model_id
    'v1.0.0',              -- source_version
    '2025-09-17T09:21:52.132607+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:29.914141+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Downloading',                     -- status
    'pvc://model-storage:/models/codellama_CodeLlama-7b-Python-hf/v1.0.0'           -- file_storage_path
),

(
    '60fc77dd-75b9-4cb2-8a99-9782926678c9'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'openai/whisper-large-v3',             -- source_model_id
    'v1.0.0',              -- source_version
    '2025-09-17T09:18:16.388335+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:27.286202+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                     -- status
    'pvc://model-storage:/models/openai_whisper-large-v3/v1.0.0'           -- file_storage_path
),

(
    '3aaada52-0f24-4217-b168-43eed4fa96fa'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'meta-llama/Llama-2-7b-chat-hf',             -- source_model_id
    'v1.0.0',              -- source_version
    '2025-09-17T09:21:52.585526+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:07.354973+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                     -- status
    'pvc://model-storage:/models/meta-llama_Llama-2-7b-chat-hf/v1.0.0'           -- file_storage_path
),

(
    '9896244e-7465-46a3-8af8-91e7606d60e2'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'runwayml/stable-diffusion-v1-5',             -- source_model_id
    'v1.0.0',              -- source_version
    '2025-09-17T09:22:31.096406+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:16.557473+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                     -- status
    'pvc://model-storage:/models/runwayml_stable-diffusion-v1-5/v1.0.0'           -- file_storage_path
),

(
    '7b39dc97-9e47-4df1-850c-73178a0b9756'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'gpt2-large',             -- source_model_id
    'v1.0.0',              -- source_version
    '2025-09-17T09:22:06.739244+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:09.843162+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Downloading',                     -- status
    'pvc://model-storage:/models/gpt2-large/v1.0.0'           -- file_storage_path
),

(
    'b354c949-2dc9-41b8-9502-69385b20cd99'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'bert-large-uncased',             -- source_model_id
    'v1.0.0',              -- source_version
    '2025-09-17T09:21:40.358419+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:57.578779+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                     -- status
    'pvc://model-storage:/models/bert-large-uncased/v1.0.0'           -- file_storage_path
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO model_revisions (
    id, name, model_id, description,
    created_at, available_at, updated_at, deleted_at,
    state, import_method, source_id,
    file_mount_path, saveas_storage_path, readme,
    files, total_size, extra_info
) VALUES
(
    '8b9e3ce1-68ac-4a85-80f7-1df6285d2cc2'::UUID,                    -- id
    'v1.0.0',                        -- name
    '5d6367c2-17a8-4d2a-b9ce-dd070229e442'::UUID,              -- model_id
    'Qwen2.5-7B-Instruct的v1.0.0版本',                 -- description
    '2025-09-17T09:19:08.950144+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:19:08.950144+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-17T09:23:52.073848+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                     -- state
    'DOWNLOAD',             -- import_method
    '0d7628a5-91fe-4be1-83a2-1328528b229f'::UUID,           -- source_id
    'hostPath:///data/models/Qwen_Qwen2.5-7B-Instruct/v1.0.0',           -- file_mount_path
    'pvc://model-storage:/models/Qwen_Qwen2.5-7B-Instruct/v1.0.0',       -- saveas_storage_path
    E'# Qwen2.5-7B-Instruct

## 模型简介
Qwen2.5-7B-Instruct是阿里云开发的多语言大语言模型',  -- readme
    '[{"name": "model.bin", "size": 4988746311}, {"name": "config.json", "size": 5974}, {"name": "tokenizer.json", "size": 918311}, {"name": "tokenizer_config.json", "size": 4170}]'::JSONB,  -- files
    4990081366,  -- total_size (4988746311 + 5974 + 918311 + 4170)
    '{"checksum": "2af2bcb7c8c7211e9810ad89cf6e622ffc43efe0e345f4752d92ad78b4c2fd73", "download_url": "https://huggingface.com/Qwen/Qwen2.5-7B-Instruct", "license": "Apache-2.0", "model_size": "7B", "quantization": "none"}'::JSONB  -- extra_info
),

(
    '0f10f301-18cc-411f-904f-aa19adf7c5d9'::UUID,                    -- id
    'v1.0.0',                        -- name
    '26dc0915-25fe-4100-a8d9-73ad1edc36d9'::UUID,              -- model_id
    'BGE-M3的v1.0.0版本',                 -- description
    '2025-09-17T09:21:22.992753+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:21:22.992753+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-17T09:23:22.891437+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                     -- state
    'DOWNLOAD',             -- import_method
    'd87e2374-d7b9-43c2-89c4-d3442a8b20a6'::UUID,           -- source_id
    'hostPath:///data/models/BAAI_bge-m3/v1.0.0',           -- file_mount_path
    'pvc://model-storage:/models/BAAI_bge-m3/v1.0.0',       -- saveas_storage_path
    E'# BGE-M3

## 模型简介
BGE-M3是多语言文本向量化模型',  -- readme
    '[{"name": "model.bin", "size": 1667610218}, {"name": "config.json", "size": 1150}, {"name": "tokenizer.json", "size": 911737}, {"name": "tokenizer_config.json", "size": 1270}]'::JSONB,  -- files
    1668523375,  -- total_size (1667610218 + 1150 + 911737 + 1270)
    '{"checksum": "715a21ed9e08a3cd8bdff51d3e1eb57fa65696aea1e0b6aca6deb8aad42f2a7e", "download_url": "https://huggingface.com/BAAI/bge-m3", "license": "Apache-2.0", "model_size": "7B", "quantization": "none"}'::JSONB  -- extra_info
),

(
    'a9c1d0db-b488-45a6-a62e-2c243088cf3c'::UUID,                    -- id
    'v1.0.0',                        -- name
    '5889c803-be60-4075-9fcf-d4b5325dc780'::UUID,              -- model_id
    'BGE-Reranker-v2-M3的v1.0.0版本',                 -- description
    '2025-09-17T09:18:11.792543+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:18:11.792543+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-17T09:23:13.856168+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                     -- state
    'DOWNLOAD',             -- import_method
    '0ab50bfc-d534-44a8-ba1c-4b3360b571a8'::UUID,           -- source_id
    'hostPath:///data/models/BAAI_bge-reranker-v2-m3/v1.0.0',           -- file_mount_path
    'pvc://model-storage:/models/BAAI_bge-reranker-v2-m3/v1.0.0',       -- saveas_storage_path
    E'# BGE-Reranker-v2-M3

## 模型简介
BGE-Reranker-v2-M3是轻量级多语言重排序模型

## 技术规格
- 模型类型: RERANK
- 源模型: BAAI/bge-reranker-v2-m3
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("BAAI/bge-reranker-v2-m3")
tokenizer = AutoTokenizer.from_pretrained("BAAI/bge-reranker-v2-m3")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.bin", "size": 5845008706}, {"name": "config.json", "size": 9121}, {"name": "tokenizer.json", "size": 818856}, {"name": "tokenizer_config.json", "size": 1482}]'::JSONB,  -- files
    5846662965,  -- total_size (5845008706 + 9121 + 818856 + 1482)
    '{"checksum": "95b19ff82303995e8c10a3ecbb668a7cbee3535016a6d1565172a3eddb5de531", "download_url": "https://huggingface.com/BAAI/bge-reranker-v2-m3", "license": "Apache-2.0", "model_size": "7B", "quantization": "none"}'::JSONB  -- extra_info
),

(
    '98c2c4d6-d12d-489f-8d1d-94b6644b466e'::UUID,                    -- id
    'v1.0.0',                        -- name
    'c0405ea3-74e9-4c9c-a9ec-7cfa11f01822'::UUID,              -- model_id
    'Qwen-VL-7B-Instruct的v1.0.0版本',                 -- description
    '2025-09-17T09:22:06.756018+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:22:06.756018+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-17T09:23:54.190041+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                     -- state
    'DOWNLOAD',             -- import_method
    'dfd43fcd-b308-436e-964c-0c513e37cb6e'::UUID,           -- source_id
    'pvc://model-storage:/models/Qwen_Qwen-VL-7B-Instruct/v1.0.0',           -- file_mount_path
    'pvc://model-storage:/models/Qwen_Qwen-VL-7B-Instruct/v1.0.0',       -- saveas_storage_path
    E'# Qwen-VL-7B-Instruct

## 模型简介
Qwen-VL-7B-Instruct是多模态大语言模型',  -- readme
    '[{"name": "model.bin", "size": 9564512275}, {"name": "config.json", "size": 9673}, {"name": "tokenizer.json", "size": 603163}, {"name": "tokenizer_config.json", "size": 2495}]'::JSONB,  -- files
    9566121606,  -- total_size (9564512275 + 9673 + 603163 + 2495)
    '{"checksum": "610c46b24659d97eea67afca68400e684db9a4bfe8243229f3cb36869d9a9745", "download_url": "https://huggingface.com/Qwen/Qwen-VL-7B-Instruct", "license": "Apache-2.0", "model_size": "7B", "quantization": "none"}'::JSONB  -- extra_info
),

(
    'b6c4a82b-8b70-4fb1-847c-3d5f3c5c8dc8'::UUID,                    -- id
    'v1.0.0',                        -- name
    '4f15b8cd-afea-4b9a-abb5-62386491b09a'::UUID,              -- model_id
    'Mixtral-8x7B-Instruct-v0.1的v1.0.0版本',                 -- description
    '2025-09-17T09:19:23.667186+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:19:23.667186+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-17T09:23:39.701418+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                     -- state
    'DOWNLOAD',             -- import_method
    '1ac7694e-93a6-4c76-9e75-556fa22bf768'::UUID,           -- source_id
    'pvc://model-storage:/models/mistralai_Mixtral-8x7B-Instruct-v0.1/v1.0.0',           -- file_mount_path
    'pvc://model-storage:/models/mistralai_Mixtral-8x7B-Instruct-v0.1/v1.0.0',       -- saveas_storage_path
    E'# Mixtral-8x7B-Instruct-v0.1

## 模型简介
Mixtral-8x7B-Instruct是专家混合模型',  -- readme
    '[{"name": "model.bin", "size": 4128577766}, {"name": "config.json", "size": 6332}, {"name": "tokenizer.json", "size": 311285}, {"name": "tokenizer_config.json", "size": 1038}]'::JSONB,  -- files
    4128901421,  -- total_size (4128577766 + 6332 + 311285 + 1038)
    '{"checksum": "c066cf13a373a02787f0f91a08e28214c64283c716b3b8bafb11bd5d06117092", "download_url": "https://huggingface.com/mistralai/Mixtral-8x7B-Instruct-v0.1", "license": "Apache-2.0", "model_size": "7B", "quantization": "none"}'::JSONB  -- extra_info
),

(
    '1658a965-6819-4bec-9631-9e81ffd85a20'::UUID,                    -- id
    'v1.0.0',                        -- name
    '7af0abb1-e43e-487e-a430-308203d7e7b0'::UUID,              -- model_id
    'ChatGLM3-6B的v1.0.0版本',                 -- description
    '2025-09-17T09:19:23.384993+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:19:23.384993+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-17T09:23:28.773044+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                     -- state
    'DOWNLOAD',             -- import_method
    '2f93ffab-1fe8-4be2-94de-ea1e0607ced6'::UUID,           -- source_id
    'pvc://model-storage:/models/ZhipuAI_chatglm3-6b/v1.0.0',           -- file_mount_path
    'pvc://model-storage:/models/ZhipuAI_chatglm3-6b/v1.0.0',       -- saveas_storage_path
    E'# ChatGLM3-6B

## 模型简介
ChatGLM3-6B是智谱AI开发的中文对话大语言模型

## 技术规格
- 模型类型: LLM
- 源模型: ZhipuAI/chatglm3-6b
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("ZhipuAI/chatglm3-6b")
tokenizer = AutoTokenizer.from_pretrained("ZhipuAI/chatglm3-6b")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.bin", "size": 4798585439}, {"name": "config.json", "size": 1234}, {"name": "tokenizer.json", "size": 397962}, {"name": "tokenizer_config.json", "size": 2039}]'::JSONB,  -- files
    4799186674,  -- total_size (4798585439 + 1234 + 397962 + 2039)
    '{"checksum": "ac7137c8d20047d41566be7ebd65c18a5790eaad25f7360add3426e3b3698a98", "download_url": "https://modelscope.com/ZhipuAI/chatglm3-6b", "license": "Apache-2.0", "model_size": "7B", "quantization": "none"}'::JSONB  -- extra_info
),

(
    '1da614ff-cc8d-4d54-b084-146d7a43acb8'::UUID,                    -- id
    'v1.0.0',                        -- name
    'e0678d7d-bb81-43f3-a080-4a9b934c6e78'::UUID,              -- model_id
    'BGE-large-zh-v1.5的v1.0.0版本',                 -- description
    '2025-09-17T09:18:17.479589+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:18:17.479589+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-17T09:23:21.518744+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                     -- state
    'DOWNLOAD',             -- import_method
    '4062dcdd-df43-42cf-a949-bc7ea4e8fcc5'::UUID,           -- source_id
    'pvc://model-storage:/models/BAAI_bge-large-zh-v1.5/v1.0.0',           -- file_mount_path
    'pvc://model-storage:/models/BAAI_bge-large-zh-v1.5/v1.0.0',       -- saveas_storage_path
    E'# BGE-large-zh-v1.5

## 模型简介
BGE-large-zh-v1.5是专门针对中文优化的文本向量化模型

## 技术规格
- 模型类型: EMBEDDING
- 源模型: BAAI/bge-large-zh-v1.5
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("BAAI/bge-large-zh-v1.5")
tokenizer = AutoTokenizer.from_pretrained("BAAI/bge-large-zh-v1.5")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.bin", "size": 1875099888}, {"name": "config.json", "size": 5180}, {"name": "tokenizer.json", "size": 542255}, {"name": "tokenizer_config.json", "size": 4620}]'::JSONB,  -- files
    1876143943,  -- total_size (1875099888 + 5180 + 542255 + 4620)
    '{"checksum": "7451f9cf058c7f2a58de5482d9d330951120f69f6fbd9de0a64c5054e0e6f229", "download_url": "https://modelscope.com/BAAI/bge-large-zh-v1.5", "license": "Apache-2.0", "model_size": "7B", "quantization": "none"}'::JSONB  -- extra_info
),

(
    'a052c401-55ae-4616-8818-f0fd9873f4b9'::UUID,                    -- id
    'v1.0.0',                        -- name
    'eae52c01-5e41-4ff7-9d45-d8bb7bbf6f8b'::UUID,              -- model_id
    'CodeLlama-7B-Python的v1.0.0版本',                 -- description
    '2025-09-17T09:21:52.132607+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    NULL,  -- available_at
    '2025-09-17T09:23:29.914141+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'IMPORTING',                     -- state
    'DOWNLOAD',             -- import_method
    'ac3fc2ee-bff8-49ff-9ba8-17f03bdb765e'::UUID,           -- source_id
    'pvc://model-storage:/models/codellama_CodeLlama-7b-Python-hf/v1.0.0',           -- file_mount_path
    'pvc://model-storage:/models/codellama_CodeLlama-7b-Python-hf/v1.0.0',       -- saveas_storage_path
    E'# CodeLlama-7B-Python

## 模型简介
CodeLlama-7B-Python是专门用于Python代码生成的编程语言模型

## 技术规格
- 模型类型: LLM
- 源模型: codellama/CodeLlama-7b-Python-hf
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("codellama/CodeLlama-7b-Python-hf")
tokenizer = AutoTokenizer.from_pretrained("codellama/CodeLlama-7b-Python-hf")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.bin", "size": 7276532967}, {"name": "config.json", "size": 6056}, {"name": "tokenizer.json", "size": 791704}, {"name": "tokenizer_config.json", "size": 4858}]'::JSONB,  -- files
    7277928585,  -- total_size (7276532967 + 6056 + 791704 + 4858)
    '{"checksum": "30bb1acc594763feb0e91ddbebd206e1023a75e837e4bfaa6c42b01eb723061c", "download_url": "https://huggingface.com/codellama/CodeLlama-7b-Python-hf", "license": "Apache-2.0", "model_size": "7B", "quantization": "none"}'::JSONB  -- extra_info
),

(
    '5b43ef49-34df-4a43-bbe2-0c895186ed29'::UUID,                    -- id
    'v1.0.0',                        -- name
    '868b23e6-2d63-4ea2-a1fb-a13b962d96c3'::UUID,              -- model_id
    'Whisper-Large-v3的v1.0.0版本',                 -- description
    '2025-09-17T09:18:16.388335+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    NULL,  -- available_at
    '2025-09-17T09:23:27.286202+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'UNAVAILABLE',                     -- state
    'MANUAL_UPLOAD',             -- import_method
    '60fc77dd-75b9-4cb2-8a99-9782926678c9'::UUID,           -- source_id
    'pvc://model-storage:/models/openai_whisper-large-v3/v1.0.0',           -- file_mount_path
    'pvc://model-storage:/models/openai_whisper-large-v3/v1.0.0',       -- saveas_storage_path
    E'# Whisper-Large-v3

## 模型简介
Whisper-Large-v3是OpenAI开发的多语言语音识别模型

## 技术规格
- 模型类型: MLLM
- 源模型: openai/whisper-large-v3
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("openai/whisper-large-v3")
tokenizer = AutoTokenizer.from_pretrained("openai/whisper-large-v3")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.bin", "size": 9629261099}, {"name": "config.json", "size": 8508}, {"name": "tokenizer.json", "size": 240743}, {"name": "tokenizer_config.json", "size": 3729}]'::JSONB,  -- files
    9629541079,  -- total_size (9629261099 + 8508 + 240743 + 3729)
    '{"checksum": "fcd6cf784199bc3c2e0ff8411cebf36c5531419576286d6f7ad250dd5297edef", "download_url": "https://huggingface.com/openai/whisper-large-v3", "license": "Apache-2.0", "model_size": "7B", "quantization": "none"}'::JSONB  -- extra_info
),

(
    '238c6617-8c87-4e86-878e-923a7fe89b67'::UUID,                    -- id
    'v1.0.0',                        -- name
    '7d178305-f827-4d49-bdeb-eebe7cd5017f'::UUID,              -- model_id
    'Llama-2-7B-Chat的v1.0.0版本',                 -- description
    '2025-09-17T09:21:52.585526+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:21:52.585526+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-17T09:23:07.354973+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                     -- state
    'MANUAL_UPLOAD',             -- import_method
    '3aaada52-0f24-4217-b168-43eed4fa96fa'::UUID,           -- source_id
    'pvc://model-storage:/models/meta-llama_Llama-2-7b-chat-hf/v1.0.0',           -- file_mount_path
    'pvc://model-storage:/models/meta-llama_Llama-2-7b-chat-hf/v1.0.0',       -- saveas_storage_path
    E'# Llama-2-7B-Chat

## 模型简介
Llama-2-7B-Chat是Meta开发的开源对话大语言模型

## 技术规格
- 模型类型: LLM
- 源模型: meta-llama/Llama-2-7b-chat-hf
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("meta-llama/Llama-2-7b-chat-hf")
tokenizer = AutoTokenizer.from_pretrained("meta-llama/Llama-2-7b-chat-hf")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.bin", "size": 2238317080}, {"name": "config.json", "size": 9210}, {"name": "tokenizer.json", "size": 169930}, {"name": "tokenizer_config.json", "size": 1403}]'::JSONB,  -- files
    2238497623,  -- total_size (2238317080 + 9210 + 169930 + 1403)
    '{"checksum": "94cc558d8e868a5d0c553f13b1415c553ca61bf750c3f2a362139b442ab63359", "download_url": "https://huggingface.com/meta-llama/Llama-2-7b-chat-hf", "license": "Apache-2.0", "model_size": "7B", "quantization": "none"}'::JSONB  -- extra_info
),

(
    'e0f35553-ef90-49be-b8c8-1815daee6bf5'::UUID,                    -- id
    'v1.0.0',                        -- name
    'cccb14b4-37ed-4c21-b4a6-1548c134711a'::UUID,              -- model_id
    'Stable-Diffusion-v1.5的v1.0.0版本',                 -- description
    '2025-09-17T09:22:31.096406+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:22:31.096406+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-17T09:23:16.557473+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                     -- state
    'SAVE_AS',             -- import_method
    '9896244e-7465-46a3-8af8-91e7606d60e2'::UUID,           -- source_id
    'pvc://model-storage:/models/runwayml_stable-diffusion-v1-5/v1.0.0',           -- file_mount_path
    'pvc://model-storage:/models/runwayml_stable-diffusion-v1-5/v1.0.0',       -- saveas_storage_path
    E'# Stable-Diffusion-v1.5

## 模型简介
Stable-Diffusion-v1.5是开源的文本到图像生成模型

## 技术规格
- 模型类型: MLLM
- 源模型: runwayml/stable-diffusion-v1-5
- 支持框架: pytorch, diffusers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("runwayml/stable-diffusion-v1-5")
tokenizer = AutoTokenizer.from_pretrained("runwayml/stable-diffusion-v1-5")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.bin", "size": 2367497741}, {"name": "config.json", "size": 8628}, {"name": "tokenizer.json", "size": 427009}, {"name": "tokenizer_config.json", "size": 3564}]'::JSONB,  -- files
    2368332942,  -- total_size (2367497741 + 8628 + 427009 + 3564)
    '{"checksum": "9f14d64ce8bbf691d29469e2a15af772e72713b68ded7aac9bb60b34a7281fdf", "download_url": "https://huggingface.com/runwayml/stable-diffusion-v1-5", "license": "Apache-2.0", "model_size": "7B", "quantization": "none"}'::JSONB  -- extra_info
),

(
    '87cb2219-9c87-4a34-a9f1-86b23933e837'::UUID,                    -- id
    'v1.0.0',                        -- name
    'e8e77328-f2a1-4895-ad55-7dac8b8cd051'::UUID,              -- model_id
    'GPT-2-Large的v1.0.0版本',                 -- description
    '2025-09-17T09:22:06.739244+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    NULL,  -- available_at
    '2025-09-17T09:23:09.843162+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'IMPORTING',                     -- state
    'MANUAL_UPLOAD',             -- import_method
    '7b39dc97-9e47-4df1-850c-73178a0b9756'::UUID,           -- source_id
    'pvc://model-storage:/models/gpt2-large/v1.0.0',           -- file_mount_path
    'pvc://model-storage:/models/gpt2-large/v1.0.0',       -- saveas_storage_path
    E'# GPT-2-Large

## 模型简介
GPT-2-Large是OpenAI开发的大规模语言模型

## 技术规格
- 模型类型: LLM
- 源模型: gpt2-large
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("gpt2-large")
tokenizer = AutoTokenizer.from_pretrained("gpt2-large")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.bin", "size": 7065771826}, {"name": "config.json", "size": 7672}, {"name": "tokenizer.json", "size": 398042}, {"name": "tokenizer_config.json", "size": 4237}]'::JSONB,  -- files
    7066567777,  -- total_size (7065771826 + 7672 + 398042 + 4237)
    '{"checksum": "8926efab9b391cfef8db41dddd936fe6999ca2ef37a174c51f40b77be67fc486", "download_url": "https://huggingface.com/gpt2-large", "license": "Apache-2.0", "model_size": "7B", "quantization": "none"}'::JSONB  -- extra_info
),

(
    '89e39c63-aab0-439a-a29e-5635377852ae'::UUID,                    -- id
    'v1.0.0',                        -- name
    '34f794c4-1129-45df-9e97-b949f335368b'::UUID,              -- model_id
    'BERT-Large-Uncased的v1.0.0版本',                 -- description
    '2025-09-17T09:21:40.358419+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    NULL,  -- available_at
    '2025-09-17T09:23:57.578779+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'UNAVAILABLE',                     -- state
    'DOWNLOAD',             -- import_method
    'b354c949-2dc9-41b8-9502-69385b20cd99'::UUID,           -- source_id
    'pvc://model-storage:/models/bert-large-uncased/v1.0.0',           -- file_mount_path
    'pvc://model-storage:/models/bert-large-uncased/v1.0.0',       -- saveas_storage_path
    E'# BERT-Large-Uncased

## 模型简介
BERT-Large-Uncased是Google开发的大规模预训练语言模型

## 技术规格
- 模型类型: EMBEDDING
- 源模型: bert-large-uncased
- 支持框架: pytorch, transformers

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("bert-large-uncased")
tokenizer = AutoTokenizer.from_pretrained("bert-large-uncased")

# 使用示例
input_text = "Hello, how are you?"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.bin", "size": 5550434707}, {"name": "config.json", "size": 6710}, {"name": "tokenizer.json", "size": 879772}, {"name": "tokenizer_config.json", "size": 4415}]'::JSONB,  -- files
    5551315604,  -- total_size (5550434707 + 6710 + 879772 + 4415)
    '{"checksum": "852596ccdd1d47b8aef1c83f5b9862d58e4cb366455cb1c2e1d34138f881803c", "download_url": "https://huggingface.com/bert-large-uncased", "license": "Apache-2.0", "model_size": "7B", "quantization": "none"}'::JSONB  -- extra_info
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO model_revision_jobs (
    id, pid, status, source_id,
    file_storage_path, job_type, source_website,
    source_model_id, saveas_storage_path,
    created_at, updated_at, deleted_at
) VALUES
(
    '33f95447-1b00-4789-bdf2-127873b43290'::UUID,                        -- id
    9244,                              -- pid
    'COMPLETED',                         -- status
    '0d7628a5-91fe-4be1-83a2-1328528b229f'::UUID,                -- source_id
    'pvc://model-storage:/models/Qwen_Qwen2.5-7B-Instruct/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                       -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'Qwen/Qwen2.5-7B-Instruct',                -- source_model_id
    'pvc://model-storage:/models/Qwen_Qwen2.5-7B-Instruct/v1.0.0',            -- saveas_storage_path
    '2025-09-17T09:19:08.950144+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:52.073848+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    '298b492a-a50d-4ea3-8ece-bcb2fb56fca3'::UUID,                        -- id
    64533,                              -- pid
    'COMPLETED',                         -- status
    'd87e2374-d7b9-43c2-89c4-d3442a8b20a6'::UUID,                -- source_id
    'pvc://model-storage:/models/BAAI_bge-m3/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                       -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'BAAI/bge-m3',                -- source_model_id
    'pvc://model-storage:/models/BAAI_bge-m3/v1.0.0',            -- saveas_storage_path
    '2025-09-17T09:21:22.992753+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:22.891437+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    'ccdda008-4728-4c56-aa70-859dac57dada'::UUID,                        -- id
    29289,                              -- pid
    'COMPLETED',                         -- status
    '0ab50bfc-d534-44a8-ba1c-4b3360b571a8'::UUID,                -- source_id
    'pvc://model-storage:/models/BAAI_bge-reranker-v2-m3/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                       -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'BAAI/bge-reranker-v2-m3',                -- source_model_id
    'pvc://model-storage:/models/BAAI_bge-reranker-v2-m3/v1.0.0',            -- saveas_storage_path
    '2025-09-17T09:18:11.792543+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:13.856168+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    '091c7845-9b18-4cd6-9d4a-7d6cf47dfedc'::UUID,                        -- id
    64909,                              -- pid
    'COMPLETED',                         -- status
    'dfd43fcd-b308-436e-964c-0c513e37cb6e'::UUID,                -- source_id
    'pvc://model-storage:/models/Qwen_Qwen-VL-7B-Instruct/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                       -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'Qwen/Qwen-VL-7B-Instruct',                -- source_model_id
    'pvc://model-storage:/models/Qwen_Qwen-VL-7B-Instruct/v1.0.0',            -- saveas_storage_path
    '2025-09-17T09:22:06.756018+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:54.190041+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    '6449f953-000e-43ae-84d5-7d32ee88ebee'::UUID,                        -- id
    20217,                              -- pid
    'COMPLETED',                         -- status
    '1ac7694e-93a6-4c76-9e75-556fa22bf768'::UUID,                -- source_id
    'pvc://model-storage:/models/mistralai_Mixtral-8x7B-Instruct-v0.1/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                       -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'mistralai/Mixtral-8x7B-Instruct-v0.1',                -- source_model_id
    'pvc://model-storage:/models/mistralai_Mixtral-8x7B-Instruct-v0.1/v1.0.0',            -- saveas_storage_path
    '2025-09-17T09:19:23.667186+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:39.701418+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    '7e4cbf5d-5109-4589-b20e-06f84f54c1ad'::UUID,                        -- id
    55358,                              -- pid
    'COMPLETED',                         -- status
    '2f93ffab-1fe8-4be2-94de-ea1e0607ced6'::UUID,                -- source_id
    'pvc://model-storage:/models/ZhipuAI_chatglm3-6b/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                       -- job_type
    'MODELSCOPE',                 -- source_website
    'ZhipuAI/chatglm3-6b',                -- source_model_id
    'pvc://model-storage:/models/ZhipuAI_chatglm3-6b/v1.0.0',            -- saveas_storage_path
    '2025-09-17T09:19:23.384993+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:28.773044+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    'a6c54c0b-cac2-41fa-8ce9-e94d61ff8584'::UUID,                        -- id
    45069,                              -- pid
    'COMPLETED',                         -- status
    '4062dcdd-df43-42cf-a949-bc7ea4e8fcc5'::UUID,                -- source_id
    'pvc://model-storage:/models/BAAI_bge-large-zh-v1.5/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                       -- job_type
    'MODELSCOPE',                 -- source_website
    'BAAI/bge-large-zh-v1.5',                -- source_model_id
    'pvc://model-storage:/models/BAAI_bge-large-zh-v1.5/v1.0.0',            -- saveas_storage_path
    '2025-09-17T09:18:17.479589+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:21.518744+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    '958a7c49-cb39-475f-9ebc-9855aed63099'::UUID,                        -- id
    67957,                              -- pid
    'RUNNING',                         -- status
    'ac3fc2ee-bff8-49ff-9ba8-17f03bdb765e'::UUID,                -- source_id
    'pvc://model-storage:/models/codellama_CodeLlama-7b-Python-hf/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                       -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'codellama/CodeLlama-7b-Python-hf',                -- source_model_id
    'pvc://model-storage:/models/codellama_CodeLlama-7b-Python-hf/v1.0.0',            -- saveas_storage_path
    '2025-09-17T09:21:52.132607+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:29.914141+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    '6c6f6259-d046-437c-8c4d-b1370dfe0631'::UUID,                        -- id
    30624,                              -- pid
    'CANCELED',                         -- status
    '60fc77dd-75b9-4cb2-8a99-9782926678c9'::UUID,                -- source_id
    'pvc://model-storage:/models/openai_whisper-large-v3/v1.0.0',              -- file_storage_path
    'COPY',                       -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'openai/whisper-large-v3',                -- source_model_id
    'pvc://model-storage:/models/openai_whisper-large-v3/v1.0.0',            -- saveas_storage_path
    '2025-09-17T09:18:16.388335+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:27.286202+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    '72847a47-7418-4862-979f-1a9d12c426e1'::UUID,                        -- id
    72015,                              -- pid
    'COMPLETED',                         -- status
    '3aaada52-0f24-4217-b168-43eed4fa96fa'::UUID,                -- source_id
    'pvc://model-storage:/models/meta-llama_Llama-2-7b-chat-hf/v1.0.0',              -- file_storage_path
    'COPY',                       -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'meta-llama/Llama-2-7b-chat-hf',                -- source_model_id
    'pvc://model-storage:/models/meta-llama_Llama-2-7b-chat-hf/v1.0.0',            -- saveas_storage_path
    '2025-09-17T09:21:52.585526+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:07.354973+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    'cec2bd00-ebaa-4975-b2a6-16cb691b0296'::UUID,                        -- id
    92819,                              -- pid
    'COMPLETED',                         -- status
    '9896244e-7465-46a3-8af8-91e7606d60e2'::UUID,                -- source_id
    'pvc://model-storage:/models/runwayml_stable-diffusion-v1-5/v1.0.0',              -- file_storage_path
    'COPY',                       -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'runwayml/stable-diffusion-v1-5',                -- source_model_id
    'pvc://model-storage:/models/runwayml_stable-diffusion-v1-5/v1.0.0',            -- saveas_storage_path
    '2025-09-17T09:22:31.096406+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:16.557473+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    '9fe6e616-f090-45ab-9b30-7f75f2a59e9a'::UUID,                        -- id
    77951,                              -- pid
    'PENDING',                         -- status
    '7b39dc97-9e47-4df1-850c-73178a0b9756'::UUID,                -- source_id
    'pvc://model-storage:/models/gpt2-large/v1.0.0',              -- file_storage_path
    'COPY',                       -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'gpt2-large',                -- source_model_id
    'pvc://model-storage:/models/gpt2-large/v1.0.0',            -- saveas_storage_path
    '2025-09-17T09:22:06.739244+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:09.843162+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    '915b951a-758b-4aa8-9e16-97ba0263427c'::UUID,                        -- id
    17163,                              -- pid
    'FAILED',                         -- status
    'b354c949-2dc9-41b8-9502-69385b20cd99'::UUID,                -- source_id
    'pvc://model-storage:/models/bert-large-uncased/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                       -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'bert-large-uncased',                -- source_model_id
    'pvc://model-storage:/models/bert-large-uncased/v1.0.0',            -- saveas_storage_path
    '2025-09-17T09:21:40.358419+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-17T09:23:57.578779+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
)
ON CONFLICT (id) DO NOTHING;

-- 组织共享和项目共享模型数据
-- 基于deploy/platform/testdata/00-base.sql中的组织和项目结构

-- 插入共享模型数据
INSERT INTO models (
    id, name, type, usage, language, creator_id,
    builtin, recommended, cluster_id, organization_id, project_id, owner_id, owner_type,
    frameworks, description, readme, state,
    created_at, updated_at, deleted_at,
    source_website, source_model_id,
    specs, extra_info
) VALUES
(
    '57eabe3c-df7f-4cc1-ba49-18eb75357dca'::UUID,                    -- id
    'GPT-4o-Mini-Org1',                        -- name
    'LLM',                        -- type
    'CHAT',                       -- usage
    'EN',                    -- language
    3,                    -- creator_id
    false,          -- builtin
    false,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890'::UUID,  -- organization_id
    NULL,  -- project_id
    3,                      -- owner_id
    3,                      -- owner_type (3=ORGANIZATION)
    '["openai", "transformers"]'::JSONB,  -- frameworks
    '组织1共享的GPT-4o-Mini模型，用于组织内所有项目的通用对话任务',                 -- description
    E'# GPT-4o-Mini-Org1

组织1共享的GPT-4o-Mini模型，用于组织内所有项目的通用对话任务',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-19T03:10:06.622149+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622149+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,  -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'openai/gpt-4o-mini',             -- source_model_id
    '{"max_context_length": 128000, "model_family": "GPT", "support_thinking": true}'::JSONB,    -- specs
    '{"tags": ["shared", "test"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    '6f8d453a-b081-4a34-8d01-0637abca1333'::UUID,                    -- id
    'Claude-3-Haiku-Org1',                        -- name
    'LLM',                        -- type
    'CHAT',                       -- usage
    'EN',                    -- language
    3,                    -- creator_id
    false,          -- builtin
    false,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890'::UUID,  -- organization_id
    NULL,  -- project_id
    3,                      -- owner_id
    3,                      -- owner_type (3=ORGANIZATION)
    '["anthropic", "transformers"]'::JSONB,  -- frameworks
    '组织1共享的Claude-3-Haiku模型，用于快速文本理解和生成',                 -- description
    E'# Claude-3-Haiku-Org1

组织1共享的Claude-3-Haiku模型，用于快速文本理解和生成',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-19T03:10:06.622337+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622337+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,  -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'anthropic/claude-3-haiku',             -- source_model_id
    '{"max_context_length": 200000, "model_family": "Claude", "support_thinking": true}'::JSONB,    -- specs
    '{"tags": ["shared", "test"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    '17c5eef4-a701-4313-9d3c-c9a0a786e14d'::UUID,                    -- id
    'ResNet-50-Org2',                        -- name
    'MLLM',                        -- type
    'CHAT',                       -- usage
    'OTHERS',                    -- language
    4,                    -- creator_id
    false,          -- builtin
    false,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6'::UUID,  -- organization_id
    NULL,  -- project_id
    4,                      -- owner_id
    3,                      -- owner_type (3=ORGANIZATION)
    '["pytorch", "torchvision"]'::JSONB,  -- frameworks
    '组织2共享的ResNet-50模型，用于图像分类任务',                 -- description
    E'# ResNet-50-Org2

组织2共享的ResNet-50模型，用于图像分类任务',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-19T03:10:06.622351+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622351+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,  -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'microsoft/resnet-50',             -- source_model_id
    '{"max_context_length": 224, "model_family": "ResNet", "support_thinking": false}'::JSONB,    -- specs
    '{"tags": ["shared", "test"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    'ef890377-8e9a-40b5-bb9c-d4dd102f45cb'::UUID,                    -- id
    'BERT-Base-Org2',                        -- name
    'EMBEDDING',                        -- type
    'EMBEDDING',                       -- usage
    'EN',                    -- language
    4,                    -- creator_id
    false,          -- builtin
    false,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6'::UUID,  -- organization_id
    NULL,  -- project_id
    4,                      -- owner_id
    3,                      -- owner_type (3=ORGANIZATION)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    '组织2共享的BERT-Base模型，用于文本嵌入和语义理解',                 -- description
    E'# BERT-Base-Org2

组织2共享的BERT-Base模型，用于文本嵌入和语义理解',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-19T03:10:06.622362+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622362+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,  -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'bert-base-uncased',             -- source_model_id
    '{"embedding_dimensions": 768, "embedding_tokens": 512}'::JSONB,    -- specs
    '{"tags": ["shared", "test"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    '6d2d6b08-e7f0-4592-ab1d-82b53497b14f'::UUID,                    -- id
    'Llama-3-8B-ProjA-Org1',                        -- name
    'LLM',                        -- type
    'CHAT',                       -- usage
    'EN',                    -- language
    7,                    -- creator_id
    false,          -- builtin
    false,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890'::UUID,  -- organization_id
    'b2c3d4e5-f6a7-4891-bcde-f23456789012'::UUID,  -- project_id
    7,                      -- owner_id
    1,                      -- owner_type (1=USER)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    '组织1项目A专用的Llama-3-8B模型，用于项目内对话和文本生成',                 -- description
    E'# Llama-3-8B-ProjA-Org1

组织1项目A专用的Llama-3-8B模型，用于项目内对话和文本生成',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-19T03:10:06.622374+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622374+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,  -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'meta-llama/Llama-3-8b',             -- source_model_id
    '{"max_context_length": 8192, "model_family": "Llama", "support_thinking": true}'::JSONB,    -- specs
    '{"tags": ["shared", "test"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    'cff481b5-2738-48f5-84bf-c575e33aa788'::UUID,                    -- id
    'VIT-Base-ProjB-Org1',                        -- name
    'MLLM',                        -- type
    'CHAT',                       -- usage
    'OTHERS',                    -- language
    8,                    -- creator_id
    false,          -- builtin
    false,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890'::UUID,  -- organization_id
    'f6a7b8c9-d0e1-4f23-abcd-ef1234567890'::UUID,  -- project_id
    8,                      -- owner_id
    1,                      -- owner_type (1=USER)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    '组织1项目B专用的ViT-Base模型，用于图像理解和分析',                 -- description
    E'# VIT-Base-ProjB-Org1

组织1项目B专用的ViT-Base模型，用于图像理解和分析',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-19T03:10:06.622385+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622385+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,  -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'google/vit-base-patch16-224',             -- source_model_id
    '{"max_context_length": 8192, "model_family": "ViT", "support_thinking": true}'::JSONB,    -- specs
    '{"tags": ["shared", "test"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    '441e87ae-a3e1-45f0-9e20-b5e92f8090c4'::UUID,                    -- id
    'T5-Small-ProjA-Org2',                        -- name
    'LLM',                        -- type
    'CHAT',                       -- usage
    'EN',                    -- language
    9,                    -- creator_id
    false,          -- builtin
    false,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6'::UUID,  -- organization_id
    '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7'::UUID,  -- project_id
    9,                      -- owner_id
    1,                      -- owner_type (1=USER)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    '组织2项目A专用的T5-Small模型，用于文本转换和摘要任务',                 -- description
    E'# T5-Small-ProjA-Org2

组织2项目A专用的T5-Small模型，用于文本转换和摘要任务',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-19T03:10:06.622395+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622395+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,  -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    't5-small',             -- source_model_id
    '{"max_context_length": 512, "model_family": "T5", "support_thinking": true}'::JSONB,    -- specs
    '{"tags": ["shared", "test"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
),

(
    'e95bc8dc-625b-4476-83e0-f405cbd76599'::UUID,                    -- id
    'DistilBERT-ProjB-Org2',                        -- name
    'EMBEDDING',                        -- type
    'EMBEDDING',                       -- usage
    'EN',                    -- language
    10,                    -- creator_id
    false,          -- builtin
    false,      -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,            -- cluster_id
    'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6'::UUID,  -- organization_id
    'a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7'::UUID,  -- project_id
    10,                      -- owner_id
    1,                      -- owner_type (1=USER)
    '["pytorch", "transformers"]'::JSONB,  -- frameworks
    '组织2项目B专用的DistilBERT模型，轻量级文本嵌入模型',                 -- description
    E'# DistilBERT-ProjB-Org2

组织2项目B专用的DistilBERT模型，轻量级文本嵌入模型',  -- readme
    'AVAILABLE',                       -- state
    '2025-09-19T03:10:06.622409+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622409+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,  -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'distilbert-base-uncased',             -- source_model_id
    '{"embedding_dimensions": 768, "embedding_tokens": 512}'::JSONB,    -- specs
    '{"tags": ["shared", "test"], "version": "v1.0.0", "author": "Platform Team", "created_date": "2024-01-01"}'::JSONB  -- extra_info
)
ON CONFLICT (id) DO NOTHING;

-- 插入模型版本源数据
-- 插入模型版本源数据
INSERT INTO model_revision_sources (
    id, source_website, source_model_id, source_version,
    created_at, updated_at, deleted_at, status, file_storage_path
) VALUES
(
    '01836148-807e-4122-8716-d859fa22f6f1'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'chatglm3-6b',             -- source_model_id
    'v1.0.0',        -- source_version
    '2025-09-19T03:10:06.622149+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622149+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                      -- status
    'pvc://model-storage:/models/chatglm3_6b_org1/v1.0.0'           -- file_storage_path
),

(
    '85aff7d7-b0e8-4688-b628-d78e8f668d7b'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'bge-large-zh-v1.5',             -- source_model_id
    'v1.0.0',        -- source_version
    '2025-09-19T03:10:06.622249+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622249+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                      -- status
    'pvc://model-storage:/models/bge_large_zh_v1.5_org1/v1.0.0'           -- file_storage_path
),

(
    '5b951388-a0a9-4610-8afd-e2a5e904dbff'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'qwen2.5-7b-instruct',             -- source_model_id
    'v1.0.0',        -- source_version
    '2025-09-19T03:10:06.622349+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622349+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                      -- status
    'pvc://model-storage:/models/qwen2.5_7b_instruct_org2/v1.0.0'           -- file_storage_path
),

(
    'd6c82754-8eab-4c5b-a805-4039c14082cc'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'bge-large-zh-v1.5',             -- source_model_id
    'v1.0.0',        -- source_version
    '2025-09-19T03:10:06.622449+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622449+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                      -- status
    'pvc://model-storage:/models/bge_large_zh_v1.5_org2/v1.0.0'           -- file_storage_path
),

(
    '06f1fe3a-2393-4006-a8d8-0bf92b710f40'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'chatglm3-6b',             -- source_model_id
    'v1.0.0',        -- source_version
    '2025-09-19T03:10:06.622549+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622549+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                      -- status
    'pvc://model-storage:/models/chatglm3_6b_proja_org1/v1.0.0'           -- file_storage_path
),

(
    '57f2acfe-b4ce-4099-b6f1-e31dfe227b06'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'bge-large-zh-v1.5',             -- source_model_id
    'v1.0.0',        -- source_version
    '2025-09-19T03:10:06.622649+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622649+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                      -- status
    'pvc://model-storage:/models/bge_large_zh_v1.5_projb_org1/v1.0.0'           -- file_storage_path
),

(
    'cfeda258-1bf2-4481-b741-ea35143c94c0'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'qwen2.5-7b-instruct',             -- source_model_id
    'v1.0.0',        -- source_version
    '2025-09-19T03:10:06.622749+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622749+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                      -- status
    'pvc://model-storage:/models/qwen2.5_7b_instruct_proja_org2/v1.0.0'           -- file_storage_path
),

(
    '705a49f3-c7be-46bf-bb83-19d0ca9c2e7d'::UUID,                    -- id
    'HUGGINGFACE_MIRROR',              -- source_website
    'distilbert-base-uncased',             -- source_model_id
    'v1.0.0',        -- source_version
    '2025-09-19T03:10:06.622849+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622849+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'Available',                      -- status
    'pvc://model-storage:/models/distilbert_projb_org2/v1.0.0'           -- file_storage_path
)
ON CONFLICT (id) DO NOTHING;

-- 插入模型版本数据
INSERT INTO model_revisions (
    id, name, model_id, description, created_at, available_at, updated_at, deleted_at,
    state, import_method, source_id, file_mount_path, saveas_storage_path, readme, files, total_size, extra_info
) VALUES
(
    '67aa1262-6d1b-4c6f-b416-51f2b75fb924'::UUID,                    -- id
    'GPT-4o-Mini-Org1-v1.0.0',                        -- name
    '57eabe3c-df7f-4cc1-ba49-18eb75357dca'::UUID,              -- model_id
    'GPT-4o-Mini-Org1的初始版本',                 -- description
    '2025-09-19T03:10:06.622149+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622149+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-19T03:10:06.622149+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                       -- state
    'DOWNLOAD',                       -- import_method
    '01836148-807e-4122-8716-d859fa22f6f1'::UUID,             -- source_id
    'pvc://model-storage:/models/gpt_4o_mini_org1/v1.0.0',              -- file_mount_path
    'pvc://model-storage:/models/gpt_4o_mini_org1/v1.0.0',            -- saveas_storage_path
    '# GPT-4o-Mini-Org1

## 模型描述
GPT-4o-Mini-Org1的初始版本

## 版本信息
- 版本: v1.0.0
- 创建时间: 2025-09-19 03:10:06
- 状态: AVAILABLE

## 使用说明
这是一个用于测试的共享模型版本。

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.safetensors", "size": 1572864000, "path": "pvc://model-storage:/models/57eabe3c-df7f-4cc1-ba49-18eb75357dca/v1.0.0/model.safetensors", "checksum": "sha256:abcd1234..."}, {"name": "config.json", "size": 1024, "path": "pvc://model-storage:/models/57eabe3c-df7f-4cc1-ba49-18eb75357dca/v1.0.0/config.json", "checksum": "sha256:efgh5678..."}]'::JSONB,      -- files
    1572865024,  -- total_size (1572864000 + 1024)
    '{"download_size": "1.5GB", "format": "safetensors"}'::JSONB  -- extra_info
),

(
    '4e7b0efc-60c7-4f05-966e-eeb4e890b504'::UUID,                    -- id
    'Claude-3-Haiku-Org1-v1.0.0',                        -- name
    '6f8d453a-b081-4a34-8d01-0637abca1333'::UUID,              -- model_id
    'Claude-3-Haiku-Org1的初始版本',                 -- description
    '2025-09-19T03:10:06.622249+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622249+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-19T03:10:06.622249+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                       -- state
    'DOWNLOAD',                       -- import_method
    '85aff7d7-b0e8-4688-b628-d78e8f668d7b'::UUID,             -- source_id
    'pvc://model-storage:/models/claude_3_haiku_org1/v1.0.0',              -- file_mount_path
    'pvc://model-storage:/models/claude_3_haiku_org1/v1.0.0',            -- saveas_storage_path
    '# Claude-3-Haiku-Org1

## 模型描述
Claude-3-Haiku-Org1的初始版本

## 版本信息
- 版本: v1.0.0
- 创建时间: 2025-09-19 03:10:06
- 状态: AVAILABLE

## 使用说明
这是一个用于测试的共享模型版本。

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.safetensors", "size": 1572864000, "path": "pvc://model-storage:/models/6f8d453a-b081-4a34-8d01-0637abca1333/v1.0.0/model.safetensors", "checksum": "sha256:abcd1234..."}, {"name": "config.json", "size": 1024, "path": "pvc://model-storage:/models/6f8d453a-b081-4a34-8d01-0637abca1333/v1.0.0/config.json", "checksum": "sha256:efgh5678..."}]'::JSONB,      -- files
    1572865024,  -- total_size (1572864000 + 1024)
    '{"download_size": "1.5GB", "format": "safetensors"}'::JSONB  -- extra_info
),

(
    '7b416598-7567-45b9-ab21-6f70aac70338'::UUID,                    -- id
    'ResNet-50-Org2-v1.0.0',                        -- name
    '17c5eef4-a701-4313-9d3c-c9a0a786e14d'::UUID,              -- model_id
    'ResNet-50-Org2的初始版本',                 -- description
    '2025-09-19T03:10:06.622349+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622349+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-19T03:10:06.622349+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                       -- state
    'DOWNLOAD',                       -- import_method
    '5b951388-a0a9-4610-8afd-e2a5e904dbff'::UUID,             -- source_id
    'pvc://model-storage:/models/resnet_50_org2/v1.0.0',              -- file_mount_path
    'pvc://model-storage:/models/resnet_50_org2/v1.0.0',            -- saveas_storage_path
    '# ResNet-50-Org2

## 模型描述
ResNet-50-Org2的初始版本

## 版本信息
- 版本: v1.0.0
- 创建时间: 2025-09-19 03:10:06
- 状态: AVAILABLE

## 使用说明
这是一个用于测试的共享模型版本。

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.safetensors", "size": 1572864000, "path": "pvc://model-storage:/models/17c5eef4-a701-4313-9d3c-c9a0a786e14d/v1.0.0/model.safetensors", "checksum": "sha256:abcd1234..."}, {"name": "config.json", "size": 1024, "path": "pvc://model-storage:/models/17c5eef4-a701-4313-9d3c-c9a0a786e14d/v1.0.0/config.json", "checksum": "sha256:efgh5678..."}]'::JSONB,      -- files
    1572865024,  -- total_size (1572864000 + 1024)
    '{"download_size": "1.5GB", "format": "safetensors"}'::JSONB  -- extra_info
),

(
    '53933280-a358-47ec-9c03-dc991ae3fb44'::UUID,                    -- id
    'BERT-Base-Org2-v1.0.0',                        -- name
    'ef890377-8e9a-40b5-bb9c-d4dd102f45cb'::UUID,              -- model_id
    'BERT-Base-Org2的初始版本',                 -- description
    '2025-09-19T03:10:06.622449+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622449+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-19T03:10:06.622449+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                       -- state
    'DOWNLOAD',                       -- import_method
    'd6c82754-8eab-4c5b-a805-4039c14082cc'::UUID,             -- source_id
    'pvc://model-storage:/models/bert_base_org2/v1.0.0',              -- file_mount_path
    'pvc://model-storage:/models/bert_base_org2/v1.0.0',            -- saveas_storage_path
    '# BERT-Base-Org2

## 模型描述
BERT-Base-Org2的初始版本

## 版本信息
- 版本: v1.0.0
- 创建时间: 2025-09-19 03:10:06
- 状态: AVAILABLE

## 使用说明
这是一个用于测试的共享模型版本。

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.safetensors", "size": 1572864000, "path": "pvc://model-storage:/models/ef890377-8e9a-40b5-bb9c-d4dd102f45cb/v1.0.0/model.safetensors", "checksum": "sha256:abcd1234..."}, {"name": "config.json", "size": 1024, "path": "pvc://model-storage:/models/ef890377-8e9a-40b5-bb9c-d4dd102f45cb/v1.0.0/config.json", "checksum": "sha256:efgh5678..."}]'::JSONB,      -- files
    1572865024,  -- total_size (1572864000 + 1024)
    '{"download_size": "1.5GB", "format": "safetensors"}'::JSONB  -- extra_info
),

(
    '54da4fa9-6861-4992-9db2-791532df438a'::UUID,                    -- id
    'Llama-3-8B-ProjA-Org1-v1.0.0',                        -- name
    '6d2d6b08-e7f0-4592-ab1d-82b53497b14f'::UUID,              -- model_id
    'Llama-3-8B-ProjA-Org1的初始版本',                 -- description
    '2025-09-19T03:10:06.622549+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622549+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-19T03:10:06.622549+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                       -- state
    'DOWNLOAD',                       -- import_method
    '06f1fe3a-2393-4006-a8d8-0bf92b710f40'::UUID,             -- source_id
    'pvc://model-storage:/models/llama_3_8b_proja_org1/v1.0.0',              -- file_mount_path
    'pvc://model-storage:/models/llama_3_8b_proja_org1/v1.0.0',            -- saveas_storage_path
    '# Llama-3-8B-ProjA-Org1

## 模型描述
Llama-3-8B-ProjA-Org1的初始版本

## 版本信息
- 版本: v1.0.0
- 创建时间: 2025-09-19 03:10:06
- 状态: AVAILABLE

## 使用说明
这是一个用于测试的共享模型版本。

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.safetensors", "size": 1572864000, "path": "pvc://model-storage:/models/6d2d6b08-e7f0-4592-ab1d-82b53497b14f/v1.0.0/model.safetensors", "checksum": "sha256:abcd1234..."}, {"name": "config.json", "size": 1024, "path": "pvc://model-storage:/models/6d2d6b08-e7f0-4592-ab1d-82b53497b14f/v1.0.0/config.json", "checksum": "sha256:efgh5678..."}]'::JSONB,      -- files
    1572865024,  -- total_size (1572864000 + 1024)
    '{"download_size": "1.5GB", "format": "safetensors"}'::JSONB  -- extra_info
),

(
    '6c2353cc-7b83-4ed7-9260-52578288b0e4'::UUID,                    -- id
    'VIT-Base-ProjB-Org1-v1.0.0',                        -- name
    'cff481b5-2738-48f5-84bf-c575e33aa788'::UUID,              -- model_id
    'VIT-Base-ProjB-Org1的初始版本',                 -- description
    '2025-09-19T03:10:06.622649+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622649+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-19T03:10:06.622649+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                       -- state
    'DOWNLOAD',                       -- import_method
    '57f2acfe-b4ce-4099-b6f1-e31dfe227b06'::UUID,             -- source_id
    'pvc://model-storage:/models/vit_base_projb_org1/v1.0.0',              -- file_mount_path
    'pvc://model-storage:/models/vit_base_projb_org1/v1.0.0',            -- saveas_storage_path
    '# VIT-Base-ProjB-Org1

## 模型描述
VIT-Base-ProjB-Org1的初始版本

## 版本信息
- 版本: v1.0.0
- 创建时间: 2025-09-19 03:10:06
- 状态: AVAILABLE

## 使用说明
这是一个用于测试的共享模型版本。

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.safetensors", "size": 1572864000, "path": "pvc://model-storage:/models/cff481b5-2738-48f5-84bf-c575e33aa788/v1.0.0/model.safetensors", "checksum": "sha256:abcd1234..."}, {"name": "config.json", "size": 1024, "path": "pvc://model-storage:/models/cff481b5-2738-48f5-84bf-c575e33aa788/v1.0.0/config.json", "checksum": "sha256:efgh5678..."}]'::JSONB,      -- files
    1572865024,  -- total_size (1572864000 + 1024)
    '{"download_size": "1.5GB", "format": "safetensors"}'::JSONB  -- extra_info
),

(
    '71f9b715-b3ec-4192-a4a9-0e14021bb1d5'::UUID,                    -- id
    'T5-Small-ProjA-Org2-v1.0.0',                        -- name
    '441e87ae-a3e1-45f0-9e20-b5e92f8090c4'::UUID,              -- model_id
    'T5-Small-ProjA-Org2的初始版本',                 -- description
    '2025-09-19T03:10:06.622749+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622749+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-19T03:10:06.622749+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                       -- state
    'DOWNLOAD',                       -- import_method
    'cfeda258-1bf2-4481-b741-ea35143c94c0'::UUID,             -- source_id
    'pvc://model-storage:/models/t5_small_proja_org2/v1.0.0',              -- file_mount_path
    'pvc://model-storage:/models/t5_small_proja_org2/v1.0.0',            -- saveas_storage_path
    '# T5-Small-ProjA-Org2

## 模型描述
T5-Small-ProjA-Org2的初始版本

## 版本信息
- 版本: v1.0.0
- 创建时间: 2025-09-19 03:10:06
- 状态: AVAILABLE

## 使用说明
这是一个用于测试的共享模型版本。

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.safetensors", "size": 1572864000, "path": "pvc://model-storage:/models/441e87ae-a3e1-45f0-9e20-b5e92f8090c4/v1.0.0/model.safetensors", "checksum": "sha256:abcd1234..."}, {"name": "config.json", "size": 1024, "path": "pvc://model-storage:/models/441e87ae-a3e1-45f0-9e20-b5e92f8090c4/v1.0.0/config.json", "checksum": "sha256:efgh5678..."}]'::JSONB,      -- files
    1572865024,  -- total_size (1572864000 + 1024)
    '{"download_size": "1.5GB", "format": "safetensors"}'::JSONB  -- extra_info
),

(
    '33a1afa6-955e-44f2-bdfd-bd0cacb3be31'::UUID,                    -- id
    'DistilBERT-ProjB-Org2-v1.0.0',                        -- name
    'e95bc8dc-625b-4476-83e0-f405cbd76599'::UUID,              -- model_id
    'DistilBERT-ProjB-Org2的初始版本',                 -- description
    '2025-09-19T03:10:06.622849+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622849+00:00'::TIMESTAMP WITH TIME ZONE,  -- available_at
    '2025-09-19T03:10:06.622849+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'AVAILABLE',                       -- state
    'DOWNLOAD',                       -- import_method
    '705a49f3-c7be-46bf-bb83-19d0ca9c2e7d'::UUID,             -- source_id
    'pvc://model-storage:/models/distilbert_projb_org2/v1.0.0',              -- file_mount_path
    'pvc://model-storage:/models/distilbert_projb_org2/v1.0.0',            -- saveas_storage_path
    '# DistilBERT-ProjB-Org2

## 模型描述
DistilBERT-ProjB-Org2的初始版本

## 版本信息
- 版本: v1.0.0
- 创建时间: 2025-09-19 03:10:06
- 状态: AVAILABLE

## 使用说明
这是一个用于测试的共享模型版本。

## 许可证
Apache-2.0
',  -- readme
    '[{"name": "model.safetensors", "size": 1572864000, "path": "pvc://model-storage:/models/e95bc8dc-625b-4476-83e0-f405cbd76599/v1.0.0/model.safetensors", "checksum": "sha256:abcd1234..."}, {"name": "config.json", "size": 1024, "path": "pvc://model-storage:/models/e95bc8dc-625b-4476-83e0-f405cbd76599/v1.0.0/config.json", "checksum": "sha256:efgh5678..."}]'::JSONB,      -- files
    1572865024,  -- total_size (1572864000 + 1024)
    '{"download_size": "1.5GB", "format": "safetensors"}'::JSONB  -- extra_info
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO model_revision_jobs (
    id, pid, status, source_id,
    file_storage_path, job_type, source_website,
    source_model_id, saveas_storage_path,
    created_at, updated_at, deleted_at
) VALUES
(
    'e9d198e9-8be8-410c-ae49-0d1a0a29ad01'::UUID,                    -- id
    1000,                    -- pid
    'COMPLETED',                  -- status
    '01836148-807e-4122-8716-d859fa22f6f1'::UUID,             -- source_id
    'pvc://model-storage:/models/chatglm3_6b_org1/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                    -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'chatglm3',                -- source_model_id
    'pvc://model-storage:/models/chatglm3_6b_org1/v1.0.0',            -- saveas_storage_path
    '2025-09-19T03:10:06.622149+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622149+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    'b41254a2-03c6-4e26-8d74-156416a56613'::UUID,                    -- id
    1001,                    -- pid
    'COMPLETED',                  -- status
    '85aff7d7-b0e8-4688-b628-d78e8f668d7b'::UUID,             -- source_id
    'pvc://model-storage:/models/bge_large_zh_v1.5_org1/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                    -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'bge',                -- source_model_id
    'pvc://model-storage:/models/bge_large_zh_v1.5_org1/v1.0.0',            -- saveas_storage_path
    '2025-09-19T03:10:06.622249+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622249+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    '52197539-e4fb-40b6-b408-e83ec09ca5a2'::UUID,                    -- id
    1002,                    -- pid
    'COMPLETED',                  -- status
    '5b951388-a0a9-4610-8afd-e2a5e904dbff'::UUID,             -- source_id
    'pvc://model-storage:/models/qwen2.5_7b_instruct_org2/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                    -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'qwen2.5',                -- source_model_id
    'pvc://model-storage:/models/qwen2.5_7b_instruct_org2/v1.0.0',            -- saveas_storage_path
    '2025-09-19T03:10:06.622349+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622349+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    '4cd1b4e8-9b88-474d-9946-a2930d4c1163'::UUID,                    -- id
    1003,                    -- pid
    'COMPLETED',                  -- status
    'd6c82754-8eab-4c5b-a805-4039c14082cc'::UUID,             -- source_id
    'pvc://model-storage:/models/bge_large_zh_v1.5_org2/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                    -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'bge',                -- source_model_id
    'pvc://model-storage:/models/bge_large_zh_v1.5_org2/v1.0.0',            -- saveas_storage_path
    '2025-09-19T03:10:06.622449+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622449+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    'ff87eace-4773-4860-949f-0fdfa7f78698'::UUID,                    -- id
    1004,                    -- pid
    'COMPLETED',                  -- status
    '06f1fe3a-2393-4006-a8d8-0bf92b710f40'::UUID,             -- source_id
    'pvc://model-storage:/models/chatglm3_6b_proja_org1/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                    -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'chatglm3',                -- source_model_id
    'pvc://model-storage:/models/chatglm3_6b_proja_org1/v1.0.0',            -- saveas_storage_path
    '2025-09-19T03:10:06.622549+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622549+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    '4c1a0aed-31da-4b29-ae54-3e474109d2b8'::UUID,                    -- id
    1005,                    -- pid
    'COMPLETED',                  -- status
    '57f2acfe-b4ce-4099-b6f1-e31dfe227b06'::UUID,             -- source_id
    'pvc://model-storage:/models/bge_large_zh_v1.5_projb_org1/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                    -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'bge',                -- source_model_id
    'pvc://model-storage:/models/bge_large_zh_v1.5_projb_org1/v1.0.0',            -- saveas_storage_path
    '2025-09-19T03:10:06.622649+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622649+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    '4a21d53d-f2b4-40f1-9357-e36c4c1e4d9d'::UUID,                    -- id
    1006,                    -- pid
    'COMPLETED',                  -- status
    'cfeda258-1bf2-4481-b741-ea35143c94c0'::UUID,             -- source_id
    'pvc://model-storage:/models/qwen2.5_7b_instruct_proja_org2/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                    -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'qwen2.5',                -- source_model_id
    'pvc://model-storage:/models/qwen2.5_7b_instruct_proja_org2/v1.0.0',            -- saveas_storage_path
    '2025-09-19T03:10:06.622749+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622749+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
),

(
    '3ad93d72-c642-4131-b578-49ec0db33709'::UUID,                    -- id
    1007,                    -- pid
    'COMPLETED',                  -- status
    '705a49f3-c7be-46bf-bb83-19d0ca9c2e7d'::UUID,             -- source_id
    'pvc://model-storage:/models/distilbert_projb_org2/v1.0.0',              -- file_storage_path
    'DOWNLOAD',                    -- job_type
    'HUGGINGFACE_MIRROR',                 -- source_website
    'distilbert',                -- source_model_id
    'pvc://model-storage:/models/distilbert_projb_org2/v1.0.0',            -- saveas_storage_path
    '2025-09-19T03:10:06.622849+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-09-19T03:10:06.622849+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL                                       -- deleted_at
)
ON CONFLICT (id) DO NOTHING;

-- 添加新的测试数据用于redownload测试
-- 新增一个模型和对应的UNAVAILABLE状态的revision

-- 新增模型：Test Model for Redownload
INSERT INTO models (
    id, name, type, usage, language, creator_id,
    builtin, recommended, cluster_id, organization_id, project_id, owner_id, owner_type,
    frameworks, description, readme, state,
    created_at, updated_at, deleted_at,
    source_website, source_model_id,
    specs, extra_info
) VALUES (
    '550e8400-e29b-41d4-a716-446655440010'::UUID,                    -- id
    'Test Model for Redownload',                        -- name
    'LLM',                             -- type
    '["inference", "training"]',       -- usage
    'CN_EN',                           -- language
    1,                                 -- creator_id
    false,                             -- builtin
    false,                             -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,              -- cluster_id
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890'::UUID,              -- organization_id
    'b2c3d4e5-f6a7-4891-bcde-f23456789012'::UUID,              -- project_id
    1,                                 -- owner_id
    1,                                 -- owner_type (1=USER)
    '["pytorch", "transformers"]',     -- frameworks
    'Test model for redownload functionality testing',  -- description
    '# Test Model for Redownload

## 模型描述
这是一个专门用于测试redownload功能的模型。

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("test-model")
tokenizer = AutoTokenizer.from_pretrained("test-model")

# 使用示例
input_text = "Hello, world!"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
MIT
',  -- readme
    'UNAVAILABLE',                     -- state (专门用于redownload测试)
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'test-model-for-redownload',             -- source_model_id
    '{"model_size": "1B", "quantization": "none"}'::JSONB,  -- specs
    '{"license": "MIT", "download_url": "https://huggingface.co/test/model"}'::JSONB  -- extra_info
)
ON CONFLICT (id) DO NOTHING;

-- 新增模型版本源
INSERT INTO model_revision_sources (
    id, source_version, file_storage_path, status,
    created_at, updated_at, deleted_at,
    source_website, source_model_id
) VALUES (
    '550e8400-e29b-41d4-a716-446655440003'::UUID,                    -- id
    'main',                        -- source_version
    'pvc://model-storage:/models/test-model-for-redownload/v1.0.0',           -- file_storage_path
    'Deleting',                  -- status (删除状态，用于测试redownload)
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'test-model-for-redownload'             -- source_model_id
)
ON CONFLICT (id) DO NOTHING;

-- 新增模型版本（状态为UNAVAILABLE，用于redownload测试）
INSERT INTO model_revisions (
    id, name, model_id, description, created_at, available_at, updated_at, deleted_at,
    state, import_method, source_id, file_mount_path, saveas_storage_path, readme, files, total_size, extra_info
) VALUES (
    '550e8400-e29b-41d4-a716-446655440002'::UUID,                    -- id
    'v1.0.0',                        -- name
    '550e8400-e29b-41d4-a716-446655440010'::UUID,              -- model_id
    'Test model revision for redownload testing',                 -- description
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    NULL,  -- available_at (UNAVAILABLE状态没有可用时间)
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'UNAVAILABLE',                     -- state (专门用于redownload测试)
    'DOWNLOAD',             -- import_method
    '550e8400-e29b-41d4-a716-446655440003'::UUID,           -- source_id
    'pvc://model-storage:/models/test-model-for-redownload/v1.0.0',           -- file_mount_path
    NULL,       -- saveas_storage_path (为空)
    E'# Test Model Revision v1.0.0

## 版本描述
这是专门用于测试redownload功能的模型版本。

## 状态说明
此版本状态为UNAVAILABLE，用于测试redownload功能。

## 使用方法
```python
# 测试redownload功能
# 此版本应该能够成功进行redownload操作
```

## 许可证
MIT
',  -- readme
    '{}'::JSONB,  -- files (空文件列表)
    0,  -- total_size (0字节，因为下载失败)
    '{"test_purpose": "redownload_testing", "expected_state": "UNAVAILABLE"}'::JSONB  -- extra_info
)
ON CONFLICT (id) DO NOTHING;

-- 添加PROJECT类型的测试数据
INSERT INTO models (
    id, name, type, usage, language, creator_id,
    builtin, recommended, cluster_id, organization_id, project_id, owner_id, owner_type,
    frameworks, description, readme, state,
    created_at, updated_at, deleted_at,
    source_website, source_model_id,
    specs, extra_info
) VALUES (
    '550e8400-e29b-41d4-a716-446655440011'::UUID,                    -- id
    'Project Shared Model A',                        -- name
    'MLLM',                             -- type
    '["inference", "training"]',       -- usage
    'CN_EN',                           -- language
    1,                                 -- creator_id
    false,                             -- builtin
    false,                             -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,              -- cluster_id
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890'::UUID,              -- organization_id
    'b2c3d4e5-f6a7-4891-bcde-f23456789012'::UUID,              -- project_id
    1,                                 -- owner_id
    2,                                 -- owner_type (2=PROJECT)
    '["pytorch", "transformers"]',     -- frameworks
    'Project level shared model for testing ownertype filtering',  -- description
    '# Project Shared Model A

## 模型描述
这是一个项目级别的共享模型，用于测试ownertype筛选功能。

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("project-shared-model-a")
tokenizer = AutoTokenizer.from_pretrained("project-shared-model-a")

# 使用示例
input_text = "Hello, world!"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
MIT
',  -- readme
    'AVAILABLE',                     -- state
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'project-shared-model-a',             -- source_model_id
    '{"model_size": "1B", "quantization": "none"}'::JSONB,  -- specs
    '{"license": "MIT", "download_url": "https://huggingface.co/project/model"}'::JSONB  -- extra_info
)
ON CONFLICT (id) DO NOTHING;

-- 添加另一个PROJECT类型的测试数据
INSERT INTO models (
    id, name, type, usage, language, creator_id,
    builtin, recommended, cluster_id, organization_id, project_id, owner_id, owner_type,
    frameworks, description, readme, state,
    created_at, updated_at, deleted_at,
    source_website, source_model_id,
    specs, extra_info
) VALUES (
    '550e8400-e29b-41d4-a716-446655440012'::UUID,                    -- id
    'Project Shared Model B',                        -- name
    'MLLM',                             -- type
    '["inference", "training"]',       -- usage
    'CN_EN',                           -- language
    1,                                 -- creator_id
    false,                             -- builtin
    false,                             -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,              -- cluster_id
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890'::UUID,              -- organization_id
    'f6a7b8c9-d0e1-4f23-abcd-ef1234567890'::UUID,              -- project_id
    1,                                 -- owner_id
    2,                                 -- owner_type (2=PROJECT)
    '["pytorch", "transformers"]',     -- frameworks
    'Another project level shared model for testing ownertype filtering',  -- description
    '# Project Shared Model B

## 模型描述
这是另一个项目级别的共享模型，用于测试ownertype筛选功能。

## 使用方法
```python
from transformers import AutoModel, AutoTokenizer

model = AutoModel.from_pretrained("project-shared-model-b")
tokenizer = AutoTokenizer.from_pretrained("project-shared-model-b")

# 使用示例
input_text = "Hello, world!"
output = model.generate(tokenizer.encode(input_text))
```

## 许可证
MIT
',  -- readme
    'AVAILABLE',                     -- state
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'project-shared-model-b',             -- source_model_id
    '{"model_size": "1B", "quantization": "none"}'::JSONB,  -- specs
    '{"license": "MIT", "download_url": "https://huggingface.co/project/model-b"}'::JSONB  -- extra_info
)
ON CONFLICT (id) DO NOTHING;

-- 新增测试数据：用于批量删除测试的模型（只有模型，没有revision）
-- 模型1：testuser-3拥有的模型，用于批量删除测试
INSERT INTO models (
    id, name, type, usage, language, creator_id,
    builtin, recommended, cluster_id, organization_id, project_id, owner_id, owner_type,
    frameworks, description, readme, state,
    created_at, updated_at, deleted_at,
    source_website, source_model_id,
    specs, extra_info
) VALUES (
    '660e8400-e29b-41d4-a716-446655440001'::UUID,                    -- id
    'Test Model for Batch Delete 1',                        -- name
    'LLM',                             -- type
    '["inference", "training"]',       -- usage
    'CN_EN',                           -- language
    5,                                 -- creator_id (testuser-3)
    false,                             -- builtin
    false,                             -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,              -- cluster_id
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890'::UUID,              -- organization_id
    'b2c3d4e5-f6a7-4891-bcde-f23456789012'::UUID,              -- project_id
    5,                                 -- owner_id (testuser-3)
    1,                                 -- owner_type (1=USER)
    '["pytorch", "transformers"]',     -- frameworks
    'Test model for batch delete functionality testing - Model 1',  -- description
    '# Test Model for Batch Delete 1

## 模型描述
这是一个专门用于测试批量删除功能的模型。

## 使用方法
```python
from transformers import AutoModel

model = AutoModel.from_pretrained("test-model-1")
```

## 许可证
MIT
',  -- readme
    'AVAILABLE',                     -- state
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'test-model-1',             -- source_model_id
    '{"model_size": "1B", "quantization": "none"}'::JSONB,  -- specs
    '{"license": "MIT", "download_url": "https://huggingface.co/test/model-1"}'::JSONB  -- extra_info
)
ON CONFLICT (id) DO NOTHING;

-- 模型2：testuser-3拥有的模型，用于批量删除测试
INSERT INTO models (
    id, name, type, usage, language, creator_id,
    builtin, recommended, cluster_id, organization_id, project_id, owner_id, owner_type,
    frameworks, description, readme, state,
    created_at, updated_at, deleted_at,
    source_website, source_model_id,
    specs, extra_info
) VALUES (
    '660e8400-e29b-41d4-a716-446655440002'::UUID,                    -- id
    'Test Model for Batch Delete 2',                        -- name
    'EMBEDDING',                             -- type
    '["embedding"]',       -- usage
    'EN',                           -- language
    5,                                 -- creator_id (testuser-3)
    false,                             -- builtin
    false,                             -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,              -- cluster_id
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890'::UUID,              -- organization_id
    'b2c3d4e5-f6a7-4891-bcde-f23456789012'::UUID,              -- project_id
    5,                                 -- owner_id (testuser-3)
    1,                                 -- owner_type (1=USER)
    '["pytorch", "transformers"]',     -- frameworks
    'Test model for batch delete functionality testing - Model 2',  -- description
    '# Test Model for Batch Delete 2

## 模型描述
这是另一个专门用于测试批量删除功能的模型。

## 使用方法
```python
from transformers import AutoModel

model = AutoModel.from_pretrained("test-model-2")
```

## 许可证
MIT
',  -- readme
    'AVAILABLE',                     -- state
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'test-model-2',             -- source_model_id
    '{"model_size": "500M", "quantization": "none"}'::JSONB,  -- specs
    '{"license": "MIT", "download_url": "https://huggingface.co/test/model-2"}'::JSONB  -- extra_info
)
ON CONFLICT (id) DO NOTHING;

-- 新增测试数据：用于重新下载测试的模型和版本
-- 模型3：testuser-3拥有的模型，用于重新下载测试
INSERT INTO models (
    id, name, type, usage, language, creator_id,
    builtin, recommended, cluster_id, organization_id, project_id, owner_id, owner_type,
    frameworks, description, readme, state,
    created_at, updated_at, deleted_at,
    source_website, source_model_id,
    specs, extra_info
) VALUES (
    '660e8400-e29b-41d4-a716-446655440003'::UUID,                    -- id
    'Test Model for Redownload',                        -- name
    'LLM',                             -- type
    '["inference", "training"]',       -- usage
    'CN_EN',                           -- language
    5,                                 -- creator_id (testuser-3)
    false,                             -- builtin
    false,                             -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,              -- cluster_id
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890'::UUID,              -- organization_id
    'b2c3d4e5-f6a7-4891-bcde-f23456789012'::UUID,              -- project_id
    5,                                 -- owner_id (testuser-3)
    1,                                 -- owner_type (1=USER)
    '["pytorch", "transformers"]',     -- frameworks
    'Test model for redownload functionality testing',  -- description
    '# Test Model for Redownload

## 模型描述
这是一个专门用于测试重新下载功能的模型。

## 使用方法
```python
from transformers import AutoModel

model = AutoModel.from_pretrained("test-model-redownload")
```

## 许可证
MIT
',  -- readme
    'AVAILABLE',                     -- state
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'test-model-redownload',             -- source_model_id
    '{"model_size": "2B", "quantization": "none"}'::JSONB,  -- specs
    '{"license": "MIT", "download_url": "https://huggingface.co/test/model-redownload"}'::JSONB  -- extra_info
)
ON CONFLICT (id) DO NOTHING;

-- 为重新下载测试模型添加对应的source记录
INSERT INTO model_revision_sources (
    id, source_version, file_storage_path, status,
    created_at, updated_at, deleted_at,
    source_website, source_model_id
) VALUES (
    '660e8400-e29b-41d4-a716-446655440005'::UUID,                    -- id
    'v1.0.0',                        -- source_version
    'pvc://model-storage:/models/test-model-redownload/v1.0.0',           -- file_storage_path
    'Deleting',                  -- status (删除状态，用于测试redownload)
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'HUGGINGFACE_MIRROR',              -- source_website
    'test-model-redownload'             -- source_model_id
)
ON CONFLICT (id) DO NOTHING;

-- 为重新下载测试模型添加UNAVAILABLE状态的版本
INSERT INTO model_revisions (
    id, name, model_id, description, created_at, available_at, updated_at, deleted_at,
    state, import_method, source_id, file_mount_path, saveas_storage_path, readme, files, total_size, extra_info
) VALUES (
    '660e8400-e29b-41d4-a716-446655440004'::UUID,                    -- id
    'v1.0.0',                        -- name
    '660e8400-e29b-41d4-a716-446655440003'::UUID,              -- model_id
    'Test model revision for redownload testing',                 -- description
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- created_at
    NULL,  -- available_at (UNAVAILABLE状态没有可用时间)
    '2025-01-20T10:00:00.000000+00:00'::TIMESTAMP WITH TIME ZONE,  -- updated_at
    NULL,                                     -- deleted_at
    'UNAVAILABLE',                     -- state (专门用于redownload测试)
    'DOWNLOAD',             -- import_method
    '660e8400-e29b-41d4-a716-446655440005'::UUID,           -- source_id
    'pvc://model-storage:/models/test-model-redownload/v1.0.0',           -- file_mount_path
    NULL,       -- saveas_storage_path (为空)
    '# Test Model Revision for Redownload

## 版本描述
这是专门用于测试重新下载功能的模型版本。

## 文件信息
- model.bin: 主要模型文件
- config.json: 配置文件
- tokenizer.json: 分词器文件

## 许可证
MIT
',  -- readme
    '[{"name": "model.bin", "size": 2000000000}, {"name": "config.json", "size": 1024}, {"name": "tokenizer.json", "size": 512000}]'::JSONB,  -- files
    2001002624,  -- total_size (2000000000 + 1024 + 512000)
    '{"checksum": "test-checksum-redownload", "download_url": "https://huggingface.co/test/model-redownload", "license": "MIT"}'::JSONB  -- extra_info
)
ON CONFLICT (id) DO NOTHING;
