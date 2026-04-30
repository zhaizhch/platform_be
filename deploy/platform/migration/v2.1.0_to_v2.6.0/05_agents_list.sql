-- 1. agents 测试数据
INSERT INTO agents (
    id,
    name,
    status,
    health_status,
    category,
    auth_mode,
    build_type,
    publish_score,
    creator_id,
    organization_id,
    project_id,
    has_web_ui,
    web_url,
    is_recommend,
    version,
    current_cluster_id,
    tags,
    description,
    info,
    recommend_at,
    deleted_at,
    created_at,
    updated_at
) VALUES
      (
          '11111111-1111-1111-1111-111111111111',
          '轨道交通智能客服',
          1,
          1,
          1,
          1,
          1,
          1,
          10001,
          'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
          'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
          TRUE,
          'https://rail-agent.example.com',
          TRUE,
          1,
          'cccccccc-cccc-cccc-cccc-cccccccccccc',
          ARRAY['轨道交通', '客服', '知识库'],
          '面向轨道交通场景的智能客服，支持乘客问询、线路查询和常见问题解答。',
          '{
            "swagger_url": "https://rail-agent.example.com/swagger.json",
            "video_url": "https://rail-agent.example.com/assets/intro.mp4",
            "help_doc_url": "https://rail-agent.example.com/help.html",
            "logo_url": "https://rail-agent.example.com/assets/logo.png",
            "host": "rail-agent.example.com",
            "app_id": "rail-agent-app",
            "access_url": "https://rail-agent.example.com",
            "health_check_url": "http://rail-agent-svc.agent-runtime.svc.cluster.local:8080/health",
            "default_logo": false,
            "default_logo_num": 0
          }'::jsonb,
          NOW(),
          NULL,
          NOW(),
          NOW()
      ),
      (
          '22222222-2222-2222-2222-222222222222',
          '政务事项办理助手',
          1,
          1,
          2,
          1,
          1,
          2,
          10002,
          'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
          'dddddddd-dddd-dddd-dddd-dddddddddddd',
          TRUE,
          'https://gov-agent.example.com',
          FALSE,
          1,
          'eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee',
          ARRAY['政务', '办事指南', '政策问答'],
          '面向政务服务场景，提供事项办理流程、材料清单和政策问答能力。',
          '{
            "swagger_url": "https://gov-agent.example.com/swagger.json",
            "video_url": "",
            "help_doc_url": "https://gov-agent.example.com/help.html",
            "logo_url": "https://gov-agent.example.com/assets/logo.png",
            "host": "gov-agent.example.com",
            "app_id": "gov-agent-app",
            "access_url": "https://gov-agent.example.com",
            "health_check_url": "http://gov-agent-svc.agent-runtime.svc.cluster.local:8080/health",
            "default_logo": false,
            "default_logo_num": 0
          }'::jsonb,
          NULL,
          NULL,
          NOW(),
          NOW()
      ),
      (
          '33333333-3333-3333-3333-333333333333',
          '企业知识库问答助手',
          1,
          0,
          3,
          2,
          2,
          3,
          10003,
          'ffffffff-ffff-ffff-ffff-ffffffffffff',
          '99999999-9999-9999-9999-999999999999',
          FALSE,
          '',
          FALSE,
          1,
          '88888888-8888-8888-8888-888888888888',
          ARRAY['企业知识库', '问答', '内部助手'],
          '面向企业内部知识库的问答智能体，支持文档检索和多轮问答。',
          '{
            "swagger_url": "",
            "video_url": "https://kb-agent.example.com/assets/intro.mp4",
            "help_doc_url": "https://kb-agent.example.com/help.html",
            "logo_url": "",
            "host": "kb-agent.example.com",
            "app_id": "kb-agent-app",
            "access_url": "https://kb-agent.example.com",
            "health_check_url": "http://kb-agent-svc.agent-runtime.svc.cluster.local:8080/healthz",
            "default_logo": true,
            "default_logo_num": 3
          }'::jsonb,
          NULL,
          NULL,
          NOW(),
          NOW()
      );

-- 2. agent_routings 测试数据
INSERT INTO agent_routings (
    id,
    agent_id,
    host,
    info,
    deleted_at,
    created_at,
    updated_at
) VALUES
      (
          'aaaaaaaa-1111-1111-1111-aaaaaaaaaaaa',
          '11111111-1111-1111-1111-111111111111',
          'rail-agent.example.com',
          '{
            "service": {
              "name": "rail-agent-svc",
              "namespace": "agent-runtime",
              "port": 8080
            },
            "http_route": {
              "name": "rail-agent-route",
              "namespace": "agent-runtime",
              "path": "/"
            },
            "backend_tls_policy": {
              "enabled": false
            }
          }'::jsonb,
          NULL,
          NOW(),
          NOW()
      ),
      (
          'aaaaaaaa-2222-2222-2222-aaaaaaaaaaaa',
          '22222222-2222-2222-2222-222222222222',
          'gov-agent.example.com',
          '{
            "service": {
              "name": "gov-agent-svc",
              "namespace": "agent-runtime",
              "port": 8080
            },
            "http_route": {
              "name": "gov-agent-route",
              "namespace": "agent-runtime",
              "path": "/"
            },
            "backend_tls_policy": {
              "enabled": false
            }
          }'::jsonb,
          NULL,
          NOW(),
          NOW()
      ),
      (
          'aaaaaaaa-3333-3333-3333-aaaaaaaaaaaa',
          '33333333-3333-3333-3333-333333333333',
          'kb-agent.example.com',
          '{
            "service": {
              "name": "kb-agent-svc",
              "namespace": "agent-runtime",
              "port": 8080
            },
            "http_route": {
              "name": "kb-agent-route",
              "namespace": "agent-runtime",
              "path": "/"
            },
            "backend_tls_policy": {
              "enabled": true,
              "policy_name": "kb-agent-backend-tls"
            }
          }'::jsonb,
          NULL,
          NOW(),
          NOW()
      );


-- 3. agent_health_check 测试数据
INSERT INTO agent_health_check (
    id,
    agent_id,
    build_type,
    enabled,
    timeout_seconds,
    health_status,
    last_check_at,
    next_check_at,
    consecutive_failures,
    last_error,
    lock_owner,
    lock_until,
    info,
    created_at,
    updated_at,
    deleted_at
) VALUES
      (
          'bbbbbbbb-1111-1111-1111-bbbbbbbbbbbb',
          '11111111-1111-1111-1111-111111111111',
          1,
          TRUE,
          2,
          1,
          NOW() - INTERVAL '1 minute',
          NOW() + INTERVAL '4 minutes',
          0,
          NULL,
          NULL,
          NULL,
          '{
            "app_id": "rail-agent-app",
            "check_url": "http://rail-agent-svc.agent-runtime.svc.cluster.local:8080/health"
          }'::jsonb,
          NOW(),
          NOW(),
          NULL
      ),
      (
          'bbbbbbbb-2222-2222-2222-bbbbbbbbbbbb',
          '22222222-2222-2222-2222-222222222222',
          1,
          TRUE,
          3,
          1,
          NOW() - INTERVAL '2 minutes',
          NOW() + INTERVAL '3 minutes',
          0,
          NULL,
          NULL,
          NULL,
          '{
            "app_id": "gov-agent-app",
            "check_url": "http://gov-agent-svc.agent-runtime.svc.cluster.local:8080/health"
          }'::jsonb,
          NOW(),
          NOW(),
          NULL
      ),
      (
          'bbbbbbbb-3333-3333-3333-bbbbbbbbbbbb',
          '33333333-3333-3333-3333-333333333333',
          2,
          TRUE,
          5,
          0,
          NULL,
          NOW(),
          0,
          NULL,
          NULL,
          NULL,
          '{
            "app_id": "kb-agent-app",
            "check_url": "http://kb-agent-svc.agent-runtime.svc.cluster.local:8080/healthz"
          }'::jsonb,
          NOW(),
          NOW(),
          NULL
      );