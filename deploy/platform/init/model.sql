-- ========================================
-- Built-in Model Initialization Script v2
-- Purpose: Initialize system built-in models (adapted for new database structure)
-- ========================================

-- Insert built-in model data into models table
INSERT INTO models (
    id, name, type, usage, language, creator_id,
    builtin, recommended, cluster_id, organization_id, project_id, owner_id, owner_type,
    frameworks, description, readme, state,
    source_website, source_model_id, 
    specs, extra_info, tags
) VALUES 

-- LLM Models
(
    '550e8400-e29b-41d4-a716-446655440001'::UUID,        -- id
    'DeepSeek R1 Distill Qwen 32B',                      -- name
    'LLM',                                               -- type
    'CHAT',                                              -- usage
    'CN_EN',                                             -- language
    1,                                                   -- creator_id
    
    true,                                                -- builtin
    true,                                                -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,        -- cluster_id
    NULL,                                                -- organization_id
    NULL,                                                -- project_id
    NULL,                                                -- owner_id
    4,                                                   -- owner_type (PLATFORM)
    
    '["pytorch", "transformers"]'::JSONB,                -- frameworks
    'DeepSeek基于Qwen-32B蒸馏的高性能开源大语言模型',         -- description
    E'---\nlicense: mit\nlibrary_name: transformers\n---\n# DeepSeek-R1\n<!-- markdownlint-disable first-line-h1 -->\n<!-- markdownlint-disable html -->\n<!-- markdownlint-disable no-duplicate-header -->\n\n<div align="center">\n  <img src="https://github.com/deepseek-ai/DeepSeek-V2/blob/main/figures/logo.svg?raw=true" width="60%" alt="DeepSeek-V3" />\n</div>\n<hr>\n<div align="center" style="line-height: 1;">\n  <a href="https://www.deepseek.com/" target="_blank" style="margin: 2px;">\n    <img alt="Homepage" src="https://github.com/deepseek-ai/DeepSeek-V2/blob/main/figures/badge.svg?raw=true" style="display: inline-block; vertical-align: middle;"/>\n  </a>\n  <a href="https://chat.deepseek.com/" target="_blank" style="margin: 2px;">\n    <img alt="Chat" src="https://img.shields.io/badge/🤖%20Chat-DeepSeek%20R1-536af5?color=536af5&logoColor=white" style="display: inline-block; vertical-align: middle;"/>\n  </a>\n  <a href="https://huggingface.co/deepseek-ai" target="_blank" style="margin: 2px;">\n    <img alt="Hugging Face" src="https://img.shields.io/badge/%F0%9F%A4%97%20Hugging%20Face-DeepSeek%20AI-ffc107?color=ffc107&logoColor=white" style="display: inline-block; vertical-align: middle;"/>\n  </a>\n</div>\n\n## 1. Introduction\n\nWe introduce our first-generation reasoning models, DeepSeek-R1-Zero and DeepSeek-R1. \nDeepSeek-R1-Zero, a model trained via large-scale reinforcement learning (RL) without supervised fine-tuning (SFT) as a preliminary step, demonstrated remarkable performance on reasoning.\nWith RL, DeepSeek-R1-Zero naturally emerged with numerous powerful and interesting reasoning behaviors.\nHowever, DeepSeek-R1-Zero encounters challenges such as endless repetition, poor readability, and language mixing. To address these issues and further enhance reasoning performance,\nwe introduce DeepSeek-R1, which incorporates cold-start data before RL.\nDeepSeek-R1 achieves performance comparable to OpenAI-o1 across math, code, and reasoning tasks. \nTo support the research community, we have open-sourced DeepSeek-R1-Zero, DeepSeek-R1, and six dense models distilled from DeepSeek-R1 based on Llama and Qwen. DeepSeek-R1-Distill-Qwen-32B outperforms OpenAI-o1-mini across various benchmarks, achieving new state-of-the-art results for dense models.',  -- readme
    'UNAVAILABLE',                                       -- state
    
    'MODELSCOPE',                                        -- source_website
    'deepseek-ai/DeepSeek-R1-Distill-Qwen-32B',          -- source_model_id
    
    '{"model_family": "deepseek-ai", "support_thinking": true, "max_context_length": 131072}'::JSONB,  -- specs (DeepSeek-R1 推理模型蒸馏版本)
    '{
        "input_example": [
            {
                "role": "user",
                "content": "请帮我写一个Python函数，实现两个列表的交集计算"
            }
        ]
    }'::JSONB,                                           -- extra_info
    '[]'::JSONB                                          -- tags
),

(
    '550e8400-e29b-41d4-a716-446655440002'::UUID,        -- id
    'DeepSeek-V3.1-Terminus',                            -- name
    'LLM',                                               -- type
    'CHAT',                                              -- usage
    'CN_EN',                                             -- language
    1,                                                   -- creator_id
    
    true,                                                -- builtin
    true,                                                -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,        -- cluster_id
    NULL,                                                -- organization_id
    NULL,                                                -- project_id
    NULL,                                                -- owner_id
    4,                                                   -- owner_type (PLATFORM)
    
    '["pytorch", "transformers"]'::JSONB,                -- frameworks
    'DeepSeek团队发布的稳定版本高性能开源大语言模型，具备强大的推理能力和多语言支持',  -- description
    E'# DeepSeek-V3.1-Terminus\n\nDeepSeek-V3.1-Terminus is a stable and mature large language model released by DeepSeek team. It demonstrates exceptional performance across various tasks including reasoning, coding, and multilingual understanding.\n\n## Key Features\n\n- **Stable Performance**: Mature and well-tested model suitable for production use\n- **Advanced Reasoning**: Superior reasoning capabilities for complex problem-solving\n- **Multilingual Support**: Excellent support for Chinese, English, and other languages\n- **Long Context**: Supports extended context windows for comprehensive understanding\n- **High Performance**: State-of-the-art performance across multiple benchmarks\n\n## Model Specifications\n\n- **Context Length**: 128K tokens (131072)\n- **Languages**: Chinese, English, and more\n- **Architecture**: Transformer-based\n- **Model Family**: DeepSeek\n- **Stability**: Production-ready stable version\n\n## Use Cases\n\n- Complex reasoning tasks\n- Code generation and understanding\n- Multilingual conversation\n- Long-context understanding\n- General-purpose AI applications\n- Production environments requiring stability\n\n## Performance\n\nDeepSeek-V3.1-Terminus has been extensively tested and validated, making it suitable for production deployments where stability and reliability are paramount.\n\nFor more details, visit: https://www.modelscope.cn/models/deepseek-ai/DeepSeek-V3.1-Terminus',  -- readme
    'UNAVAILABLE',                                       -- state
    
    'MODELSCOPE',                                        -- source_website
    'deepseek-ai/DeepSeek-V3.1-Terminus',                -- source_model_id
    
    '{"model_family": "deepseek-ai", "support_thinking": true, "max_context_length": 131072}'::JSONB,  -- specs (具备强大的推理能力)
    '{
        "input_example": [
            {
                "role": "user",
                "content": "请解释一下深度学习和机器学习的区别"
            }
        ]
    }'::JSONB,                                           -- extra_info
    '[]'::JSONB                                          -- tags
),

(
    '550e8400-e29b-41d4-a716-446655440003'::UUID,        -- id
    'QwQ 32B',                                           -- name
    'LLM',                                               -- type
    'CHAT',                                              -- usage
    'CN_EN',                                             -- language
    1,                                                   -- creator_id
    
    true,                                                -- builtin
    true,                                                -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,        -- cluster_id
    NULL,                                                -- organization_id
    NULL,                                                -- project_id
    NULL,                                                -- owner_id
    4,                                                   -- owner_type (PLATFORM)
    
    '["pytorch", "transformers"]'::JSONB,                -- frameworks
    'Qwen团队开发的高性能开源大语言模型',                     -- description
    E'---\nlicense: apache-2.0\nlicense_link: https://huggingface.co/Qwen/QWQ-32B/blob/main/LICENSE\nlanguage:\n- en\npipeline_tag: text-generation\nbase_model: Qwen/Qwen2.5-32B\ntags:\n- chat\nlibrary_name: transformers\n---\n\n# QwQ-32B\n\n<a href="https://chat.qwenlm.ai/" target="_blank" style="margin: 2px;">\n    <img alt="Chat" src="https://img.shields.io/badge/%F0%9F%92%9C%EF%B8%8F%20Qwen%20Chat%20-536af5" style="display: inline-block; vertical-align: middle;"/>\n</a>\n\n## Introduction\n\nQwQ is the reasoning model of the Qwen series. Compared with conventional instruction-tuned models, QwQ, which is capable of thinking and reasoning, can achieve significantly enhanced performance in downstream tasks, especially hard problems. QwQ-32B is the medium-sized reasoning model, which is capable of achieving competitive performance against state-of-the-art reasoning models, e.g., DeepSeek-R1, o1-mini.\n\n**This repo contains the QwQ 32B model**, which has the following features:\n- Type: Causal Language Models\n- Training Stage: Pretraining & Post-training (Supervised Finetuning and Reinforcement Learning)\n- Architecture: transformers with RoPE, SwiGLU, RMSNorm, and Attention QKV bias\n- Number of Parameters: 32.5B\n- Number of Paramaters (Non-Embedding): 31.0B\n- Number of Layers: 64\n- Number of Attention Heads (GQA): 40 for Q and 8 for KV\n- Context Length: Full 131,072 tokens',  -- readme
    'UNAVAILABLE',                                       -- state
    
    'MODELSCOPE',                                        -- source_website
    'Qwen/QwQ-32B',                                      -- source_model_id
    
    '{"model_family": "Qwen", "support_thinking": true, "max_context_length": 131072}'::JSONB,  -- specs
    '{
        "input_example": [
            {
                "role": "user",
                "content": "帮我分析一下最近的人工智能发展趋势"
            }
        ]
    }'::JSONB,                                           -- extra_info
    '[]'::JSONB                                          -- tags
),

(
    '550e8400-e29b-41d4-a716-446655440006'::UUID,        -- id
    'Qwen3-32B',                                         -- name
    'LLM',                                               -- type
    'CHAT',                                              -- usage
    'CN_EN',                                             -- language
    1,                                                   -- creator_id
    
    true,                                                -- builtin
    true,                                                -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,        -- cluster_id
    NULL,                                                -- organization_id
    NULL,                                                -- project_id
    NULL,                                                -- owner_id
    4,                                                   -- owner_type (PLATFORM)
    
    '["pytorch", "transformers"]'::JSONB,                -- frameworks
    'Qwen团队发布的32B参数规模的大语言模型，支持多语言，具备强大的推理能力',  -- description
    E'# Qwen3-32B\n\nQwen3-32B is a large language model developed by Qwen team with 32 billion parameters. It supports multiple languages and demonstrates strong reasoning capabilities.\n\n## Key Features\n\n- **Large Scale**: 32 billion parameters for powerful performance\n- **Multilingual Support**: Excellent support for Chinese and English\n- **Strong Reasoning**: Advanced reasoning capabilities for complex tasks\n- **Long Context**: Supports extended context windows\n\n## Model Specifications\n\n- **Parameters**: 32B\n- **Context Length**: 128K tokens\n- **Languages**: Chinese, English, and more\n- **Architecture**: Transformer-based\n\n## Use Cases\n\n- Text generation and completion\n- Conversational AI\n- Complex reasoning tasks\n- Multilingual applications\n\nFor more details, visit: https://www.modelscope.cn/models/Qwen/Qwen3-32B',  -- readme
    'UNAVAILABLE',                                       -- state
    
    'MODELSCOPE',                                        -- source_website
    'Qwen/Qwen3-32B',                                    -- source_model_id
    
    '{"model_family": "Qwen", "support_thinking": true, "max_context_length": 131072}'::JSONB,  -- specs
    '{
        "input_example": [
            {
                "role": "user",
                "content": "请介绍一下人工智能的发展历史"
            }
        ]
    }'::JSONB,                                           -- extra_info
    '["infer_offline"]'::JSONB                           -- tags (支持低代码微调)
),

-- MLLM Models
(
    '550e8400-e29b-41d4-a716-446655440007'::UUID,        -- id
    'SenseVoiceSmall',                                   -- name
    'MLLM',                                              -- type
    'CHAT',                                              -- usage
    'CN_EN',                                             -- language
    1,                                                   -- creator_id
    
    true,                                                -- builtin
    true,                                                -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,        -- cluster_id
    NULL,                                                -- organization_id
    NULL,                                                -- project_id
    NULL,                                                -- owner_id
    4,                                                   -- owner_type (PLATFORM)
    
    '["pytorch", "transformers"]'::JSONB,                -- frameworks
    '多语言语音理解模型，适用于语音识别和语音理解任务',          -- description
    E'# SenseVoiceSmall\n\nSenseVoiceSmall is a multilingual speech understanding model developed for speech recognition and speech understanding tasks.\n\n## Key Features\n\n- **Multilingual Support**: Supports multiple languages including Chinese and English\n- **Speech Recognition**: High-quality automatic speech recognition (ASR)\n- **Speech Understanding**: Advanced understanding of spoken language\n- **Lightweight**: Small model size for efficient deployment\n\n## Model Specifications\n\n- **Type**: Speech Recognition Model\n- **Languages**: Multilingual (Chinese, English, and more)\n- **Architecture**: Transformer-based\n\n## Use Cases\n\n- Automatic speech recognition (ASR)\n- Speech-to-text conversion\n- Voice command understanding\n- Multilingual speech processing\n\nFor more details, visit: https://www.modelscope.cn/models/iic/SenseVoiceSmall',  -- readme
    'UNAVAILABLE',                                       -- state
    
    'MODELSCOPE',                                        -- source_website
    'iic/SenseVoiceSmall',                               -- source_model_id
    
    '{"model_family": "SenseVoice", "support_thinking": false, "max_context_length": 2000}'::JSONB,  -- specs
    '{
        "input_example": [
            {
                "role": "user",
                "content": "语音识别示例"
            }
        ],
        "api_usage": "支持语音输入，返回文本识别结果；可用于语音转文字、语音理解等场景"
    }'::JSONB,                                            -- extra_info
    '["infer_offline"]'::JSONB                            -- tags (支持低代码微调)
),

(
    '550e8400-e29b-41d4-a716-446655440008'::UUID,        -- id
    'Qwen3-VL-8B-Instruct',                              -- name
    'MLLM',                                              -- type
    'CHAT',                                              -- usage
    'CN_EN',                                             -- language
    1,                                                   -- creator_id
    
    true,                                                -- builtin
    true,                                                -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,        -- cluster_id
    NULL,                                                -- organization_id
    NULL,                                                -- project_id
    NULL,                                                -- owner_id
    4,                                                   -- owner_type (PLATFORM)
    
    '["pytorch", "transformers"]'::JSONB,                -- frameworks
    'Qwen团队发布的8B参数规模的多模态模型，支持图文理解与生成任务',  -- description
    E'# Qwen3-VL-8B-Instruct\n\nQwen3-VL-8B-Instruct is a multimodal large language model developed by Qwen team with 8 billion parameters. It supports vision-language understanding and generation tasks.\n\n## Key Features\n\n- **Multimodal Capabilities**: Supports both image and text inputs\n- **Vision-Language Understanding**: Advanced understanding of images and text\n- **Instruction Following**: Optimized for instruction-following tasks\n- **Efficient**: 8B parameters for balanced performance and efficiency\n\n## Model Specifications\n\n- **Parameters**: 8B\n- **Context Length**: 256K tokens\n- **Modalities**: Image, Text\n- **Languages**: Chinese, English, and more\n- **Architecture**: Vision-Language Transformer\n\n## Use Cases\n\n- Image understanding and description\n- Visual question answering\n- Multimodal conversation\n- Image-text generation\n- Document understanding\n\nFor more details, visit: https://www.modelscope.cn/models/Qwen/Qwen3-VL-8B-Instruct',  -- readme
    'UNAVAILABLE',                                       -- state
    
    'MODELSCOPE',                                        -- source_website
    'Qwen/Qwen3-VL-8B-Instruct',                         -- source_model_id
    
    '{"model_family": "Qwen", "support_thinking": true, "max_context_length": 262144}'::JSONB,  -- specs (256K)
    '{
        "input_example": [
            {
                "role": "user",
                "content": "请描述这张图片中的内容"
            }
        ],
        "api_usage": "支持图像和文本输入，返回多模态理解结果；可用于图像理解、视觉问答等场景"
    }'::JSONB,                                           -- extra_info
    '["infer_offline"]'::JSONB                           -- tags (支持低代码微调)
),

-- Embedding Models
(
    '550e8400-e29b-41d4-a716-446655440004'::UUID,        -- id
    'BGE M3',                                            -- name
    'EMBEDDING',                                         -- type
    'EMBEDDING',                                         -- usage
    'CN_EN',                                             -- language
    1,                                                   -- creator_id
    
    true,                                                -- builtin
    true,                                                -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,        -- cluster_id
    NULL,                                                -- organization_id
    NULL,                                                -- project_id
    NULL,                                                -- owner_id
    4,                                                   -- owner_type (PLATFORM)
    
    '["pytorch", "transformers"]'::JSONB,                -- frameworks
    '多语言轻量级文本向量模型，适用于检索与相似度计算',          -- description
    E'# BGE-M3\n\nBGE-M3 is distinguished for its versatility in Multi-Functionality, Multi-Linguality, and Multi-Granularity.\n\n## Key Features\n\n- **Multi-Functionality**: Can simultaneously perform three common retrieval functionalities:\n  - Dense retrieval\n  - Multi-vector retrieval\n  - Sparse retrieval\n\n- **Multi-Linguality**: Supports more than 100 working languages\n\n- **Multi-Granularity**: Processes inputs of different granularities, from short sentences to long documents up to 8192 tokens\n\n## Model Specifications\n\n| Model | Dimension | Sequence Length | Description |\n|-------|-----------|-----------------|-------------|\n| BAAI/bge-m3 | 1024 | 8192 | Multilingual; unified fine-tuning (dense, sparse, and colbert) |\n\n## Recommended Pipeline for RAG\n\nWe recommend using: **hybrid retrieval + re-ranking**\n\n- **Hybrid retrieval**: Leverages strengths of various methods for higher accuracy and stronger generalization\n- **Re-ranking**: Cross-encoder models demonstrate higher accuracy than bi-encoder embedding models\n\n## Usage Examples\n\n### Dense Embedding\n```python\nfrom FlagEmbedding import BGEM3FlagModel\n\nmodel = BGEM3FlagModel("BAAI/bge-m3", use_fp16=True)\nsentences = ["What is BGE M3?", "BGE M3 is an embedding model"]\nembeddings = model.encode(sentences, max_length=8192)["dense_vecs"]\n```\n\n### Sparse Embedding (Lexical Weight)\n```python\noutput = model.encode(sentences, return_sparse=True)\nprint(model.convert_id_to_token(output["lexical_weights"]))\n```\n\n### Multi-Vector (ColBERT)\n```python\noutput = model.encode(sentences, return_colbert_vecs=True)\nscore = model.colbert_score(output["colbert_vecs"][0], output["colbert_vecs"][1])\n```\n\n## Performance\n\nBGE-M3 achieves top performance in multilingual embedding benchmarks, surpassing models including OpenAI embeddings across both English and other languages.\n\n## Installation\n\n```bash\npip install -U FlagEmbedding\n```\n\nFor more details, visit: https://github.com/FlagOpen/FlagEmbedding',  -- readme
    'UNAVAILABLE',                                       -- state
    
    'MODELSCOPE',                                        -- source_website
    'BAAI/bge-m3',                                       -- source_model_id
    
    '{"EmbeddingDimensions": 1024, "EmbeddingTokens": 8192}'::JSONB,  -- specs
    '{
        "supports_normalization": true,
        "input_example": ["这是一段示例文本", "This is a sample text"],
        "api_usage": "支持 encode_text(text) 接口，返回文本向量；可用于检索、相似度计算等场景"
    }'::JSONB,                                           -- extra_info
    '[]'::JSONB                                          -- tags
),

-- ReRank Models
(
    '550e8400-e29b-41d4-a716-446655440005'::UUID,        -- id
    'BGE Re-Ranker v2 M3',                               -- name
    'RERANK',                                            -- type
    'RERANK',                                            -- usage
    'CN_EN',                                             -- language
    1,                                                   -- creator_id
    
    true,                                                -- builtin
    true,                                                -- recommended
    '00000000-0000-0000-0000-000000000001'::UUID,        -- cluster_id
    NULL,                                                -- organization_id
    NULL,                                                -- project_id
    NULL,                                                -- owner_id
    4,                                                   -- owner_type (PLATFORM)
    
    '["pytorch", "transformers"]'::JSONB,                -- frameworks
    '多语言轻量级文本重排序模型，适用于搜索优化与RAG场景',       -- description
    E'# BGE Re-Ranker v2 M3\n\nBGE Re-Ranker v2 M3 is a lightweight multilingual reranking model that directly outputs relevance scores between queries and documents, rather than embeddings.\n\n## Key Features\n\n- **Direct Relevance Scoring**: Takes query and document as input and directly outputs similarity scores\n- **Multilingual Support**: Strong multilingual capabilities across 100+ languages\n- **Fast Inference**: Lightweight model optimized for quick deployment and fast inference\n- **Score Mapping**: Relevance scores can be mapped to [0,1] range using sigmoid function\n\n## Model Specifications\n\n| Model | Base Model | Language | Features |\n|-------|------------|----------|----------|\n| BAAI/bge-reranker-v2-m3 | bge-m3 | Multilingual | Lightweight, strong multilingual capabilities, fast inference |\n\n## Usage Examples\n\n### Using FlagEmbedding\n\n```python\nfrom FlagEmbedding import FlagReranker\n\nreranker = FlagReranker(\'BAAI/bge-reranker-v2-m3\', use_fp16=True)\n\n# Get relevance score (higher scores indicate more relevance)\nscore = reranker.compute_score([\'query\', \'passage\'])\nprint(score)  # Raw score\n\n# Normalize score to [0,1] range using sigmoid\nscore = reranker.compute_score([\'query\', \'passage\'], normalize=True)\nprint(score)  # Normalized score between 0 and 1\n\n# Batch processing\nscores = reranker.compute_score([\n    [\'what is panda?\', \'hi\'],\n    [\'what is panda?\', \'The giant panda is a bear species endemic to China.\']\n])\nprint(scores)\n```\n\n### Using Hugging Face Transformers\n\n```python\nimport torch\nfrom transformers import AutoModelForSequenceClassification, AutoTokenizer\n\ntokenizer = AutoTokenizer.from_pretrained(\'BAAI/bge-reranker-v2-m3\')\nmodel = AutoModelForSequenceClassification.from_pretrained(\'BAAI/bge-reranker-v2-m3\')\nmodel.eval()\n\npairs = [[\'what is panda?\', \'The giant panda is a bear species endemic to China.\']]\nwith torch.no_grad():\n    inputs = tokenizer(pairs, padding=True, truncation=True, return_tensors=\'pt\', max_length=512)\n    scores = model(**inputs, return_dict=True).logits.view(-1, ).float()\n    print(scores)\n```\n\n## Performance\n\nBGE Re-Ranker v2 M3 demonstrates excellent performance across multiple benchmarks:\n\n- **BEIR**: Strong performance when reranking top 100 results\n- **MIRACL**: Excellent multilingual retrieval performance\n- **CMTEB**: Superior Chinese text evaluation results\n- **Llama-Index**: High-quality reranking capabilities\n\n## Installation\n\n```bash\npip install -U FlagEmbedding\n```\n\n## Use Cases\n\n- **Information Retrieval**: Rerank search results for better relevance\n- **RAG Systems**: Improve retrieval quality in retrieval-augmented generation\n- **Document Ranking**: Score document relevance for given queries\n- **Multilingual Search**: Handle queries and documents in different languages\n\nFor more details, visit: https://github.com/FlagOpen/FlagEmbedding',  -- readme
    'UNAVAILABLE',                                       -- state
    
    'MODELSCOPE',                                        -- source_website
    'BAAI/bge-reranker-v2-m3',                           -- source_model_id
    
    '{}'::JSONB,                                         -- specs
    '{
        "supports_normalization": true,
        "input_example": [
            ["What is AI?", "Artificial intelligence is a field..."],
            ["query1", "document1"]
        ],
        "api_usage": "支持 compute_score(query, passage) 接口，返回相关性分数；可用于RAG、搜索、问答等场景"
    }'::JSONB,                                           -- extra_info
    '[]'::JSONB                                          -- tags
)
ON CONFLICT (id) DO NOTHING;