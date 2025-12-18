INSERT INTO users (id,username, display_name, password_hash, email) VALUES (1,'admin','admin','$2a$10$OgcJRvbWRI2v/qBGcRoueuc/cj2/75JIK4hf/g/OlOng0idUlcsBW','admin@test.com') ON CONFLICT (id) DO NOTHING;
-- service-user is the bound user for service token, its password is randomly generated (cY8pZR2qKx9NfB3mD7tV) and not be used
INSERT INTO users (id,username, display_name, password_hash, email) VALUES (2,'service-user','service-user','$2a$12$a1fqSz5kHyn3dBhusCJHlOzRREIvspOoMB1KAFcK48nnVXbhUcPJq', 'service-user@test.com') ON CONFLICT (id) DO NOTHING;

-- 创建角色
INSERT INTO roles (id, name, display_name, role_type, description) VALUES (1, 'Admin', '平台管理员', 'platform','the platform admin role') ON CONFLICT (name) DO NOTHING;
INSERT INTO roles (id, name, display_name, role_type, description) VALUES (2, 'PlatformReportingAnalyst', '平台报表分析师','platform','the platform reporting analyst role') ON CONFLICT (name) DO NOTHING;
INSERT INTO roles (id, name, display_name, role_type, description) VALUES (3, 'OrganizationAdmin',  '组织管理员', 'organization','the organization admin role') ON CONFLICT (name) DO NOTHING;
INSERT INTO roles (id, name, display_name, role_type, description) VALUES (4, 'OrganizationNormalUser',  '组织普通用户', 'organization','the organization normal user role') ON CONFLICT (name) DO NOTHING;
INSERT INTO roles (id, name, display_name, role_type, description) VALUES (5, 'OrganizationReportingAnalyst',  '组织报表分析师', 'organization','the organization reporting analyst role') ON CONFLICT (name) DO NOTHING;
INSERT INTO roles (id, name, display_name, role_type, description) VALUES (6, 'ProjectAdmin',  '项目管理员', 'project','the project admin role') ON CONFLICT (name) DO NOTHING;
INSERT INTO roles (id, name, display_name, role_type, description) VALUES (7, 'ProjectNormalUser',  '项目普通用户', 'project','the project normal user role') ON CONFLICT (name) DO NOTHING;
INSERT INTO roles (id, name, display_name, role_type, description) VALUES (8, 'ProjectReportingAnalyst',  '项目报表分析师', 'project','the project reporting analyst role') ON CONFLICT (name) DO NOTHING;
INSERT INTO roles (id, name, display_name, role_type, description) VALUES (9, 'QueueUser',  '队列普通用户', 'queue','the queue normal user role') ON CONFLICT (name) DO NOTHING;
INSERT INTO roles (id, name, display_name, role_type, description) VALUES (10, 'QueuePrivilegedUser',  '队列特权用户', 'queue','the queue privileged user role') ON CONFLICT (name) DO NOTHING;
INSERT INTO roles (id, name, display_name, role_type, description) VALUES (11, 'User', '平台用户', 'platform','the platform user role') ON CONFLICT (name) DO NOTHING;

-- 创建内置权限
-- 用户管理权限
INSERT INTO permissions (id, name, display_name, description) VALUES (1, 'ViewUser', '查看用户', 'permission to list and view users') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (2, 'CreateUser', '创建用户', 'permission to create user on the platform') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (3, 'ModifyUser', '修改用户信息', 'permission to modify other users') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (4, 'DeleteUser', '删除用户', 'permission to delete users') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (5, 'ViewRole', '查看角色列表', 'permission to view roles') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (6, 'ManageUserRole', '管理用户角色', 'permission to change users'' roles on the platform') ON CONFLICT (name) DO NOTHING;

-- 平台管理权限
INSERT INTO permissions (id, name, display_name, description) VALUES (7, 'ViewPlatform', '查看平台信息', 'permission to view platform''s data like quota and physical resources') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (8, 'ModifyPlatform', '修改平台信息', 'permission to modify platform''s data like quota and physical resources') ON CONFLICT (name) DO NOTHING;

-- 模型管理权限
INSERT INTO permissions (id, name, display_name, description) VALUES (9, 'ViewSharedModel', '查看共享模型', 'permission to view shared models') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (10, 'CreateSharedModel', '创建共享模型', 'permission to publish a model into shared scope') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (11, 'ModifySharedModelMeta', '修改共享模型元数据', 'permission to modify shared model''s metadata') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (12, 'DeleteSharedModel', '删除共享模型', 'permission to delete a model from a shared scope') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (13, 'ViewUserModel', '查看用户模型', 'permission to view other users'' model in project scope') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (14, 'DeleteUserModel', '删除用户模型', 'permission to delete other users'' model in project scope') ON CONFLICT (name) DO NOTHING;

-- 数据集管理权限
INSERT INTO permissions (id, name, display_name, description) VALUES (15, 'ViewSharedDataset', '查看共享数据集', 'permission to view shared dataset') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (16, 'CreateSharedDataset', '创建共享数据集', 'permission to publish a dataset into shared scope') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (17, 'ModifySharedDatasetMeta', '修改共享数据集元数据', 'permission to modify shared dataset''s metadata') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (18, 'DeleteSharedDataset', '删除共享数据集', 'permission to delete a dataset from a shared scope') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (19, 'ViewUserDataset', '查看用户数据集', 'permission to view other users'' dataset in project scope') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (20, 'DeleteUserDataset', '删除用户数据集', 'permission to delete other users'' dataset in project scope') ON CONFLICT (name) DO NOTHING;

-- 镜像管理权限
INSERT INTO permissions (id, name, display_name, description) VALUES (21, 'ViewSharedImage', '查看共享镜像', 'permission to view shared image') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (22, 'CreateSharedImage', '创建共享镜像', 'permission to publish an image into shared scope') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (23, 'ModifySharedImageMeta', '修改共享镜像元数据', 'permission to modify shared image''s metadata') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (24, 'DeleteSharedImage', '删除共享镜像', 'permission to delete an image from a shared scope') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (25, 'ViewUserImage', '查看用户镜像', 'permission to view other users'' image in project scope') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (26, 'DeleteUserImage', '删除用户镜像', 'permission to delete other users'' image in project scope') ON CONFLICT (name) DO NOTHING;

-- 推理服务管理权限
INSERT INTO permissions (id, name, display_name, description) VALUES (27, 'ViewSharedInferenceService', '查看共享推理服务', 'permission to view shared inference service') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (28, 'CreateSharedInferenceService', '创建共享推理服务', 'permission to publish an inference service into shared scope') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (29, 'ModifySharedInferenceServiceMeta', '修改共享推理服务元数据', 'permission to modify shared inference service''s metadata') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (30, 'DeleteSharedInferenceService', '删除共享推理服务', 'permission to delete an inference service from a shared scope') ON CONFLICT (name) DO NOTHING;

-- 任务管理权限
INSERT INTO permissions (id, name, display_name, description) VALUES (31, 'ViewUserTask', '查看用户任务', 'permission to view other users'' tasks in project scope') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (32, 'OperateUserTask', '操作用户任务', 'permission to operate (like stop) other users'' tasks in project scope') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (33, 'DeleteUserTask', '删除用户任务', 'permission to delete other users'' tasks in project scope') ON CONFLICT (name) DO NOTHING;

-- 运行时权限
INSERT INTO permissions (id, name, display_name, description) VALUES (34, 'ManageRuntime', '管理运行时', 'permission to manage runtime on platform') ON CONFLICT (name) DO NOTHING;

-- 成员管理权限
INSERT INTO permissions (id, name, display_name, description) VALUES (35, 'ViewMember', '查看成员', 'permission to view members') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (36, 'ManageMember', '管理成员', 'permission to manage members (add/remove/modify)') ON CONFLICT (name) DO NOTHING;

-- 组织管理权限
INSERT INTO permissions (id, name, display_name, description) VALUES (37, 'ViewOrganizationMeta', '查看组织元数据', 'permission to view organization''s metadata (do not include quota)') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (38, 'ViewOrganization', '查看组织', 'permission to view organization''s info including quota') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (39, 'CreateOrganization', '创建组织', 'permission to create an organization') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (40, 'ModifyOrganizationMeta', '修改组织元数据', 'permission to modify an organization (do not include quota)') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (41, 'ModifyOrganizationQuota', '修改组织配额', 'permission to modify an organization''s quota') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (42, 'FreezeOrganization', '冻结组织', 'permission to freeze an organization') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (43, 'UnfreezeOrganization', '解冻组织', 'permission to unfreeze an organization') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (44, 'DeleteOrganization', '删除组织', 'permission to delete an organization') ON CONFLICT (name) DO NOTHING;

-- 项目管理权限
INSERT INTO permissions (id, name, display_name, description) VALUES (45, 'ViewProjectMeta', '查看项目元数据', 'permission to view project''s metadata (do not include quota)') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (46, 'ViewProject', '查看项目', 'permission to view project''s info including quota') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (47, 'CreateProject', '创建项目', 'permission to create a project') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (48, 'ModifyProjectMeta', '修改项目元数据', 'permission to modify a project (do not include quota)') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (49, 'FreezeProject', '冻结项目', 'permission to freeze a project') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (50, 'UnfreezeProject', '解冻项目', 'permission to unfreeze a project') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (51, 'DeleteProject', '删除项目', 'permission to delete a project') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (52, 'ModifyProjectQuota', '修改项目配额', 'permission to modify a project''s quota') ON CONFLICT (name) DO NOTHING;

-- 队列管理权限
INSERT INTO permissions (id, name, display_name, description) VALUES (53, 'ViewQueue', '查看队列', 'permission to view queue') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (54, 'CreateQueue', '创建队列', 'permission to create a queue') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (55, 'ModifyQueue', '修改队列', 'permission to modify a queue') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (56, 'FreezeQueue', '冻结队列', 'permission to freeze a queue') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (57, 'UnfreezeQueue', '解冻队列', 'permission to unfreeze a queue') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (58, 'DeleteQueue', '删除队列', 'permission to delete a queue') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (59, 'ModifyQueueQuota', '修改队列配额', 'permission to modify a queue''s quota') ON CONFLICT (name) DO NOTHING;

-- 队列使用权限
INSERT INTO permissions (id, name, display_name, description) VALUES (60, 'UseQueueQuota', '使用队列配额', 'permission to use a queue''s mid-low quota') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (61, 'UseQueueHighPriorityQuota', '使用队列高优先级配额', 'permission to use a queue''s high-priority quota') ON CONFLICT (name) DO NOTHING;

-- 报表查看、监控查看与工单权限
INSERT INTO permissions (id, name, display_name, description) VALUES (62, 'ViewAnalytics', '查看报表', 'permission to view analytics') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (63, 'ProcessTicket', '处理工单', 'permission to process tickets') ON CONFLICT (name) DO NOTHING;
INSERT INTO permissions (id, name, display_name, description) VALUES (64, 'ViewMetrics', '查看监控', 'permission to view metrics') ON CONFLICT (name) DO NOTHING;

-- 为内置角色的创建权限关联

-- 为平台管理员设置权限
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles AS r
         CROSS JOIN permissions AS p
WHERE r.name = 'Admin'
    AND (
    -- 角色和用户管理权限
        p.name LIKE '%User' OR
        p.name = 'ManageUserRole' OR
    -- 平台管理权限
        p.name LIKE '%Platform' OR
    -- 组织管理权限
        p.name LIKE '%Organization%' OR
    -- 项目管理权限
        p.name LIKE '%Project%' OR
    -- 队列管理权限
        p.name LIKE '%Queue%' OR
    -- 成员管理权限
        p.name LIKE '%Member' OR
        p.name = 'ViewRole' OR
    -- 平台级别的共享资源管理权限
        p.name LIKE '%Shared%' OR
    -- 报表、监控与工单权限
        p.name IN ('ViewAnalytics', 'ProcessTicket', 'ViewMetrics') OR
    -- 运行时权限
        p.name ='ManageRuntime'
    )
    AND (
        p.name NOT LIKE 'UseQueue%'
    )
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- 为组织管理员设置权限
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles AS r
         CROSS JOIN permissions AS p
WHERE r.name = 'OrganizationAdmin'
    AND (
    -- 组织查看权限和修改权限
        p.name IN ('ViewOrganizationMeta','ViewOrganization','ModifyOrganizationMeta') OR
    -- 项目管理权限
        p.name LIKE '%Project%' OR
    -- 队列管理权限
        p.name LIKE '%Queue%' OR
    -- 成员管理权限
        p.name LIKE '%Member' OR
        p.name IN ('ViewUser','ViewRole') OR
    -- 报表查看权限(本组织)
        p.name IN ('ViewAnalytics') OR
    -- 共享资源管理权限（组织内的共享资源）
        p.name LIKE '%Shared%'
    )
    AND (
        p.name NOT LIKE 'UseQueue%'
    )
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- 为组织用户设置权限
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles AS r
         CROSS JOIN permissions AS p
WHERE r.name = 'OrganizationNormalUser'
  AND (
    -- 组织共享资源查看权限
        p.name LIKE 'ViewShared%' OR
        p.name LIKE 'CreateShared%' OR
    -- 组织查看权限
        p.name IN ('ViewOrganizationMeta')
    )
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- 为项目管理员设置权限
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles AS r
         CROSS JOIN permissions AS p
WHERE r.name = 'ProjectAdmin'
  AND (
    -- 项目查看权限和修改权限
        p.name IN ('ViewProjectMeta','ViewProject','ModifyProjectMeta') OR
    -- 队列管理权限
        p.name LIKE '%Queue%' OR
    -- 成员管理权限
        p.name LIKE '%Member' OR
        p.name IN ('ViewUser','ViewRole') OR
    -- 报表查看权限(本项目)
        p.name IN ('ViewAnalytics') OR
    -- 共享资源管理权限（项目内的共享资源）
        p.name LIKE '%Shared%' OR
    -- 项目内其他用户的资产管理权限
        p.name LIKE '%UserModel' OR
        p.name LIKE '%UserImage' OR
        p.name LIKE '%UserDataset' OR
        p.name LIKE '%UserTask'
    )
    AND (
        p.name NOT LIKE 'UseQueue%'
    )
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- 为项目用户设置权限
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles AS r
         CROSS JOIN permissions AS p
WHERE r.name = 'ProjectNormalUser'
  AND (
    -- 项目共享资源查看权限
        p.name LIKE 'ViewShared%' OR
        p.name LIKE 'CreateShared%' OR
    -- 项目查看权限
        p.name IN ('ViewProjectMeta')
    )
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- 为队列普通用户设置权限
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles AS r
         CROSS JOIN permissions AS p
WHERE r.name = 'QueueUser'
  AND p.name IN ('ViewQueue','UseQueueQuota')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- 为队列特权用户设置权限
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles AS r
         CROSS JOIN permissions AS p
WHERE r.name = 'QueuePrivilegedUser'
  AND p.name IN ('ViewQueue','UseQueueQuota','UseQueueHighPriorityQuota')
    ON CONFLICT (role_id, permission_id) DO NOTHING;

-- 为平台/组织/项目报表查看员设置权限
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles AS r
         CROSS JOIN permissions AS p
WHERE r.name IN ('PlatformReportingAnalyst','OrganizationReportingAnalyst','ProjectReportingAnalyst')
  AND p.name = 'ViewAnalytics'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- 为build-in admin设置角色
INSERT INTO user_peer_relations (user_id, peer_type, peer_id, status) VALUES
    (1, 'platform', '00000000-0000-0000-0000-000000000001', 'active'),
    (2, 'platform', '00000000-0000-0000-0000-000000000001', 'active')
ON CONFLICT (user_id, peer_type,peer_id)  WHERE deleted_at IS NULL DO NOTHING;

INSERT INTO user_relation_roles (user_peer_relation_id, role_id)
SELECT up.id, r.id
FROM user_peer_relations as up
         CROSS JOIN roles AS r
WHERE up.user_id IN (1, 2)  AND up.peer_id = '00000000-0000-0000-0000-000000000001'
    AND r.name = 'Admin'
ON CONFLICT (user_peer_relation_id, role_id) WHERE deleted_at IS NULL DO NOTHING;

ALTER SEQUENCE users_id_seq RESTART WITH 1001;