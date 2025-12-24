-- 创建 testuser-1 到 testuser-10，密码和用户名相同，DB中的数据是经过 bcrypt 加密的结果
INSERT INTO users (id, username, display_name, password_hash, email) VALUES
(3, 'testuser-1', '测试用户1', '$2a$12$RJMnY7mV.j0vrqVcs06ooeBE5VdGHQRKDfW4DCf71xlvsZq0eps9W', 'testuser-1@test.com'),
(4, 'testuser-2', '测试用户2', '$2a$12$SbIkCp9Jmx0fpeSNerv6CeA8FSTDr2DnC1Qc2iqvgSLoeSKGQjHNS', 'testuser-2@test.com'),
(5, 'testuser-3', '测试用户3', '$2a$12$b50ro8IuWKJ.QR1L/N16C.Y2HCSJ9SZQGk7BgOljBv96peC5G9vsC', 'testuser-3@test.com'),
(6, 'testuser-4', '测试用户4', '$2a$12$xDcMh.J8CC5O9rQbQ8N9beuUaQwTyYk.GAlXuI015oFu16AiRugge', 'testuser-4@test.com'),
(7, 'testuser-5', '测试用户5', '$2a$12$NK1qk0.JVD/e.7QDw2n0vembS63d0YuF1qnHGFxnJQWteW7UMMxQ.', 'testuser-5@test.com'),
(8, 'testuser-6', '测试用户6', '$2a$12$QkEbXS3memE89r27EvrRcugE0wkBYDifbHSG5G1kkpPYZn0ZOZVsa', 'testuser-6@test.com'),
(9, 'testuser-7', '测试用户7', '$2a$12$4gZIQb6dRMqKo8OmmexXBOodrRKzisvyCaBGAs8rAYG/F/KiiqQYK', 'testuser-7@test.com'),
(10, 'testuser-8', '测试用户8', '$2a$12$Pdge3pAJT70Cw4gxfQtUl.GX81ImQ6/oWXznrkP0Orz97TRVx.yte', 'testuser-8@test.com'),
(11, 'testuser-9', '测试用户9', '$2a$12$2tw4FxGa8fx8p8ZF5NurlO0FwJ.G5nZKWpHi8Nos1GHWWaYya5cnu', 'testuser-9@test.com'),
(12, 'testuser-10', '测试用户10', '$2a$12$Gx88UsJNoGJK9NFzGPpMMuFtcQmMdOdc2fma1szcYrVRl23wH3Cne', 'testuser-10@test.com'),
(100,'guest','guest','$2a$10$ALkGG9hzKlkD869DhjVB5uqK0f0X82qy2kEH0h2T0S/ksxqjAJCBu', 'guest@test.com')
ON CONFLICT (id) DO NOTHING;

-- 用于fvt的serive token对应的APIKey
INSERT INTO tb_apikey (
    id,
    user_name,
    user_id,
    description,
    key,
    iv,
    expire_time,
    valid_period
) VALUES (
             '019b448a-2e02-7c11-8895-50d1885b5267',
             'service-user',
             2,
             'APIKey for internal services',
             'NTw1k+ZoY1RP8vMiJ/6yJBCLzYarkTNr9K2Dwnpj4nw=',
             '31r8DmRbhhVkAUDbUiaFxg==',
             2081741465,
             315360000
);

/*
创建以下组织、项目、队列结构树

｜---- 组织1 (a1b2c3d4-e5f6-4890-abcd-ef1234567890)   owner: testuser-1  other-users: testuser-3(OrganizationAdmin) testuser-4(OrganizationNormalUser) testuser-5(OrganizationNormalUser)
      ｜---- 项目A (b2c3d4e5-f6a7-4891-bcde-f23456789012)  owner: testuser-3  other-users: testuser-4(ProjectNormalUser)  testuser-5(ProjectAdmin)
            ｜---- queue111 (c3d4e5f6-a7b8-4901-cdef-345678901234) user: testuser-3(QueueUser) testuser-4(QueuePrivilegedUser)
            ｜---- queue112 (4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0) user: testuser-4(QueuePrivilegedUser)
      ｜---- 项目B (f6a7b8c9-d0e1-4f23-abcd-ef1234567890)  owner: testuser-4 other-users: testuser-5(ProjectNormalUser)  testuser-6(ProjectAdmin)
            ｜---- queue121 (5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1) user: testuser-4(QueueUser) testuser-5(QueuePrivilegedUser)
            ｜---- queue122 (6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2) user: testuser-5(QueueUser)

｜---- 组织2 (f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6) owner: testuser-2  other-users: testuser-7(OrganizationAdmin) testuser-8(OrganizationAdmin) testuser-9(OrganizationNormalUser) testuser-10(OrganizationNormalUser)
      ｜---- 项目A (1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7)  owner: testuser-7  other-users: testuser-8(ProjectAdmin) testuser-9(ProjectNormalUser)
            ｜---- queue211 (7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3) user: testuser-8(QueueUser) testuser-9(QueuePrivilegedUser)
            ｜---- queue212 (8b9c0d1e-2f3a-4456-b7c8-d9e0f1a2b3c4) user: testuser-9(QueueUser)
      ｜---- 项目B (a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7)  owner: testuser-8 other-users: testuser-9(ProjectAdmin)  testuser-10(ProjectNormalUser)
            ｜---- queue221 (9c0d1e2f-3a4b-4567-c8d9-e0f1a2b3c4d5) user: testuser-9(QueuePrivilegedUser) testuser-10(QueuePrivilegedUser)
            ｜---- queue222 (0d1e2f3a-4b5c-4678-d9e0-f1a2b3c4d5e6) user: testuser-10(QueueUser)
 */

INSERT INTO organizations (id, name, creator, owner, description, status) VALUES
(
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890',
    '组织1',
    1,      -- admin
    3,      -- testuser-1 的 id=3
    '测试组织1',
    'active'
),
(
    'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6',
    '组织2',
    1,      -- admin
    4,      -- testuser-2 的 id=4
    '测试组织2',
    'active'
),
(
    'e0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c7',
    '组织3',
    1,      -- admin
    7,      -- testuser-5 的 id=7
    '测试用于空组织查询的空组织',
    'active'
)
ON CONFLICT (id) DO NOTHING;
INSERT INTO projects (id, organization_id, name, creator, owner, description, status) VALUES
-- 组织1的项目
(
    'b2c3d4e5-f6a7-4891-bcde-f23456789012',
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890',
    '项目A',
    3, -- testuser-1
    5,  -- testuser-3
    '测试组织1中的项目A',
    'active'
),
(
    'f6a7b8c9-d0e1-4f23-abcd-ef1234567890',
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890',
    '项目B',
    3,  -- testuser-1
    6,  -- testuser-4
    '测试组织1中的项目B',
    'active'
),

-- 组织2的项目
(
    '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7',
    'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6',
    '项目A',
    4,  -- testuser-2
    9,  -- testuser-7
    '测试组织2中的项目A',
    'active'
),
(
    'a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7',
    'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6',
    '项目B',
    4,  -- testuser-2
    10,  -- testuser-8
    '测试组织2中的项目B',
    'active'
)
ON CONFLICT (id) DO NOTHING;


INSERT INTO queues (id, project_id, name, creator, description, status) VALUES
-- 组织1-项目A的队列
(
     'c3d4e5f6-a7b8-4901-cdef-345678901234',
     'b2c3d4e5-f6a7-4891-bcde-f23456789012',
     'queue111',
     5,
     '测试组织1-项目A中的队列1',
     'active'
),
(
     '4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0',
     'b2c3d4e5-f6a7-4891-bcde-f23456789012',
     'queue112', 5,
     '测试组织1-项目A中的队列2',
     'active'
),

-- 组织1-项目B的队列
(
     '5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1',
     'f6a7b8c9-d0e1-4f23-abcd-ef1234567890',
     'queue121',
     6,
     '测试组织1-项目B中的队列1',
     'active'
),
(
     '6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2',
     'f6a7b8c9-d0e1-4f23-abcd-ef1234567890',
     'queue122',
     6,
     '测试组织1-项目B中的队列2',
     'active'
),

-- 组织2-项目A的队列
(
     '7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3',
     '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7',
     'queue211',
     7,
     '测试组织2-项目A中的队列1',
     'active'
),
(
     '8b9c0d1e-2f3a-4456-b7c8-d9e0f1a2b3c4',
     '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7',
     'queue212',
     7,
     '测试组织2-项目A中的队列2',
     'active'
),

-- 组织2-项目B的队列
(
     '9c0d1e2f-3a4b-4567-c8d9-e0f1a2b3c4d5',
     'a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7',
     'queue221',
     8,
     '测试组织2-项目B中的队列1',
     'active'
),
(
     '0d1e2f3a-4b5c-4678-d9e0-f1a2b3c4d5e6',
     'a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7',
     'queue222',
     8,
     '测试组织2-项目B中的队列2',
     'active'
)
ON CONFLICT (id) DO NOTHING;


-- 组织关系
INSERT INTO user_peer_relations (id, user_id, peer_type, peer_id, status) VALUES
-- 组织1的owner(testuser-1)
('123e4567-e89b-12d3-a456-426614174000', 3, 'organization', 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'active'),
-- 添加admin用户(1)到组织1，作为组织管理员
('123e4567-e89b-12d3-a456-426614174099', 1, 'organization', 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'active'),
-- 组织1的成员 testuser-3 (组织管理员) 到 testuser-5
('223e4567-e89b-12d3-a456-426614174001', 5, 'organization', 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'active'),
('323e4567-e89b-12d3-a456-426614174002', 6, 'organization', 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'active'),
('423e4567-e89b-12d3-a456-426614174003', 7, 'organization', 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'active'),

-- 组织2的owner (testuser-2)
('523e4567-e89b-12d3-a456-426614174004', 4, 'organization', 'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6', 'active'),
-- 组织2的成员 testuser-7 testuser-8（组织管理员)  到 testuser-10
('f47ac10b-58cc-4372-a567-0e02b2c3d479', 9, 'organization', 'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6', 'active'),
('623e4567-e89b-12d3-a456-426614174005', 10, 'organization', 'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6', 'active'),
('723e4567-e89b-12d3-a456-426614174006', 11, 'organization', 'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6', 'active'),
('823e4567-e89b-12d3-a456-426614174007', 12, 'organization', 'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6', 'active'),
-- 空组织的成员 testuser-5
('a23e4567-e89b-12d3-a456-426614174010', 7, 'organization', 'e0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c7', 'active'),
-- 空组织的成员 testuser-7
('6a0394b0-c758-4c93-9c93-143af6917a01', 9, 'organization', 'e0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c7', 'active')
ON CONFLICT (id) DO NOTHING;

-- 项目关系
INSERT INTO user_peer_relations (id, user_id, peer_type, peer_id, status) VALUES
-- 组织1-项目A的owner (testuser-5)
('923e4567-e89b-12d3-a456-426614174008', 7, 'project', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', 'active'),
-- 添加admin用户(1)到项目A，作为项目管理员
('923e4567-e89b-12d3-a456-426614174099', 1, 'project', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', 'active'),
-- 组织1-项目A的成员 testuser-3（项目管理员）到 testuser-4
('a23e4567-e89b-12d3-a456-426614174009', 5, 'project', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', 'active'),
('b23e4567-e89b-12d3-a456-426614174010', 6, 'project', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', 'active'),
('f23e4567-e89b-12d3-a456-426614174011', 8, 'project', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', 'active'),

-- 组织1-项目B的owner (testuser-6)
('c23e4567-e89b-12d3-a456-426614174011', 8, 'project', 'f6a7b8c9-d0e1-4f23-abcd-ef1234567890', 'active'),
-- admin用户(1)在项目B中
('c23e4567-e89b-12d3-a456-426614174099', 1, 'project', 'f6a7b8c9-d0e1-4f23-abcd-ef1234567890', 'active'),
-- 组织1-项目B的成员 testuser-4（项目管理员） 到 testuser-5
('d23e4567-e89b-12d3-a456-426614174012', 6, 'project', 'f6a7b8c9-d0e1-4f23-abcd-ef1234567890', 'active'),
('e23e4567-e89b-12d3-a456-426614174013', 7, 'project', 'f6a7b8c9-d0e1-4f23-abcd-ef1234567890', 'active'),

-- 组织2-项目A的owner(testuser-7)
('f23e4567-e89b-12d3-a456-426614174014', 9, 'project', '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7', 'active'),
-- 组织2-项目A的成员 testuser-8（项目管理员） 和 testuser-9
('023e4567-e89b-12d3-a456-426614174015', 10, 'project', '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7', 'active'),
('123e4567-e89b-12d3-a456-426614174016', 11, 'project', '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7', 'active'),

-- 组织2-项目B的owner(testuser-8)
('223e4567-e89b-12d3-a456-426614174017', 10, 'project', 'a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7', 'active'),
-- 组织2-项目B的成员 testuser-9（项目管理员） 到 testuser-10
('323e4567-e89b-12d3-a456-426614174018', 11, 'project', 'a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7', 'active'),
('423e4567-e89b-12d3-a456-426614174019', 12, 'project', 'a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7', 'active'),

-- 队列关系
-- 组织1-项目A-queue111 (testuser-3 普通用户, testuser-4 特权用户)
('523e4567-e89b-12d3-a456-426614174020', 5, 'queue', 'c3d4e5f6-a7b8-4901-cdef-345678901234', 'active'),
('623e4567-e89b-12d3-a456-426614174021', 6, 'queue', 'c3d4e5f6-a7b8-4901-cdef-345678901234', 'active'),
-- 组织1-项目A-queue112 (testuser-4 特权用户)
('623e4567-e89b-12d3-a456-426614174022', 6, 'queue', '4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0', 'active'),

-- 组织1-项目B-queue121 (testuser-5 普通用户, testuser-5 特权用户)
('723e4567-e89b-12d3-a456-426614174022', 6, 'queue', '5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1', 'active'),
('823e4567-e89b-12d3-a456-426614174023', 7, 'queue', '5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1', 'active'),
-- 组织1-项目B-queue122 (testuser-5 普通用户)
('823e4567-e89b-12d3-a456-426614174024', 7, 'queue', '6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2', 'active'),

-- 组织2-项目A-queue211 (testuser-8 普通用户 testuser-9 特权用户)
('923e4567-e89b-12d3-a456-426614174024', 10, 'queue', '7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3', 'active'),
('923e4567-e89b-12d3-a456-426614174025', 11, 'queue', '7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3', 'active'),
-- 组织2-项目A-queue212 (testuser-9 普通用户)
('a23e4567-e89b-12d3-a456-426614174026', 11, 'queue', '8b9c0d1e-2f3a-4456-b7c8-d9e0f1a2b3c4', 'active'),

-- 组织2-项目B-queue221 (testuser-9 特权用户 testuser-10 特权用户)
('b23e4567-e89b-12d3-a456-426614174026', 11, 'queue', '9c0d1e2f-3a4b-4567-c8d9-e0f1a2b3c4d5', 'active'),
('b23e4567-e89b-12d3-a456-426614174027', 12, 'queue', '9c0d1e2f-3a4b-4567-c8d9-e0f1a2b3c4d5', 'active'),
-- 组织2-项目B-queue222 (testuser-10 普通用户)
('c23e4567-e89b-12d3-a456-426614174028', 12, 'queue', '0d1e2f3a-4b5c-4678-d9e0-f1a2b3c4d5e6', 'active')
ON CONFLICT (id) DO NOTHING;

-- 成员角色关系
INSERT INTO user_relation_roles (id, user_peer_relation_id, role_id) VALUES
-- 组织1的owner(testuser-1) -> OrganizationAdmin (3)
('123e4567-e89b-12d3-a456-426614175000', '123e4567-e89b-12d3-a456-426614174000', 3),
-- admin用户(1)在组织1中 -> OrganizationAdmin (3)
('123e4567-e89b-12d3-a456-426614175099', '123e4567-e89b-12d3-a456-426614174099', 3),
-- 组织1的成员 testuser-3 (组织管理员) -> OrganizationAdmin (3)
('223e4567-e89b-12d3-a456-426614175001', '223e4567-e89b-12d3-a456-426614174001', 3),
-- 组织1的成员 testuser-5 -> OrganizationNormalUser (4)
('323e4567-e89b-12d3-a456-426614175002', '323e4567-e89b-12d3-a456-426614174002', 4),
-- 组织1的成员 testuser-6 -> OrganizationNormalUser (4)
('423e4567-e89b-12d3-a456-426614175003', '423e4567-e89b-12d3-a456-426614174003', 4),

-- 组织2的owner (testuser-2) -> OrganizationAdmin (3)
('523e4567-e89b-12d3-a456-426614175004', '523e4567-e89b-12d3-a456-426614174004', 3),
    -- 组织2的成员 testuser-7（组织管理员) -> OrganizationAdmin (3)
('f47ac10b-58cc-4372-a567-0e02b2c3d479', 'f47ac10b-58cc-4372-a567-0e02b2c3d479', 3),
-- 组织2的成员 testuser-8（组织管理员) -> OrganizationAdmin (3)
('623e4567-e89b-12d3-a456-426614175005', '623e4567-e89b-12d3-a456-426614174005', 3),
-- 组织2的成员 testuser-10 -> OrganizationNormalUser (4)
('723e4567-e89b-12d3-a456-426614175006', '723e4567-e89b-12d3-a456-426614174006', 4),
-- 组织2的成员 testuser-12 -> OrganizationNormalUser (4)
('823e4567-e89b-12d3-a456-426614175007', '823e4567-e89b-12d3-a456-426614174007', 4),

-- 组织1-项目A的owner (testuser-5) -> ProjectAdmin (6)
('923e4567-e89b-12d3-a456-426614175008', '923e4567-e89b-12d3-a456-426614174008', 6),
-- admin用户(1)在项目A中 -> ProjectAdmin (6)
('923e4567-e89b-12d3-a456-426614175099', '923e4567-e89b-12d3-a456-426614174099', 6),
-- 组织1-项目A的成员 testuser-3（项目管理员） -> ProjectAdmin (6)
('a23e4567-e89b-12d3-a456-426614175009', 'a23e4567-e89b-12d3-a456-426614174009', 6),
-- 组织1-项目A的成员 testuser-4 -> ProjectNormalUser (7)
('b23e4567-e89b-12d3-a456-426614175010', 'b23e4567-e89b-12d3-a456-426614174010', 7),
-- 组织1-项目A的成员 testuser-8 -> ProjectNormalUser (7)
('f23e4567-e89b-12d3-a456-426614175011', 'f23e4567-e89b-12d3-a456-426614174011', 7),

-- 组织1-项目B的owner (testuser-6) -> ProjectAdmin (6)
('c23e4567-e89b-12d3-a456-426614175011', 'c23e4567-e89b-12d3-a456-426614174011', 6),
-- 组织1-项目B的成员 testuser-4（项目管理员） -> ProjectAdmin (6)
('d23e4567-e89b-12d3-a456-426614175012', 'd23e4567-e89b-12d3-a456-426614174012', 6),
-- 组织1-项目B的成员 testuser-5 -> ProjectNormalUser (7)
('e23e4567-e89b-12d3-a456-426614175013', 'e23e4567-e89b-12d3-a456-426614174013', 7),

-- 组织2-项目A的owner(testuser-7) -> ProjectAdmin (6)
('f23e4567-e89b-12d3-a456-426614175014', 'f23e4567-e89b-12d3-a456-426614174014', 6),
-- 组织2-项目A的成员 testuser-8（项目管理员） -> ProjectAdmin (6)
('023e4567-e89b-12d3-a456-426614175015', '023e4567-e89b-12d3-a456-426614174015', 6),
-- 组织2-项目A的成员 testuser-12 -> ProjectNormalUser (7)
('123e4567-e89b-12d3-a456-426614175016', '123e4567-e89b-12d3-a456-426614174016', 7),

-- 组织2-项目B的owner(testuser-8) -> ProjectAdmin (6)
('223e4567-e89b-12d3-a456-426614175017', '223e4567-e89b-12d3-a456-426614174017', 6),
-- 组织2-项目B的成员 testuser-9（项目管理员） -> ProjectAdmin (6)
('323e4567-e89b-12d3-a456-426614175018', '323e4567-e89b-12d3-a456-426614174018', 6),
-- 组织2-项目B的成员 testuser-10 -> ProjectNormalUser (7)
('423e4567-e89b-12d3-a456-426614175019', '423e4567-e89b-12d3-a456-426614174019', 7),

-- 组织1-项目A-queue111 (testuser-3 普通用户 -> QueueUser (9), testuser-4 特权用户 -> QueuePrivilegedUser (10))
('523e4567-e89b-12d3-a456-426614175020', '523e4567-e89b-12d3-a456-426614174020', 9),
('623e4567-e89b-12d3-a456-426614175021', '623e4567-e89b-12d3-a456-426614174021', 10),
-- 组织1-项目A-queue112 (testuser-4 特权用户 -> QueuePrivilegedUser (10))
('623e4567-e89b-12d3-a456-426614175022', '623e4567-e89b-12d3-a456-426614174022', 10),

-- 组织1-项目B-queue121 (testuser-4 普通用户 -> QueueUser (9), testuser-5 特权用户 -> QueuePrivilegedUser (10))
('723e4567-e89b-12d3-a456-426614175023', '723e4567-e89b-12d3-a456-426614174022', 9),
('823e4567-e89b-12d3-a456-426614175024', '823e4567-e89b-12d3-a456-426614174023', 10),
-- 组织1-项目B-queue122 (testuser-5 普通用户 -> QueueUser (9))
('823e4567-e89b-12d3-a456-426614175025', '823e4567-e89b-12d3-a456-426614174024', 9),

-- 组织2-项目A-queue211 (testuser-8 普通用户 -> QueueUser (9), testuser-9 特权用户 -> QueuePrivilegedUser (10))
('923e4567-e89b-12d3-a456-426614175026', '923e4567-e89b-12d3-a456-426614174024', 9),
('923e4567-e89b-12d3-a456-426614175027', '923e4567-e89b-12d3-a456-426614174025', 10),
-- 组织2-项目A-queue212 (testuser-9 普通用户 -> QueueUser (9))
('a23e4567-e89b-12d3-a456-426614175028', 'a23e4567-e89b-12d3-a456-426614174026', 9),

-- 组织2-项目B-queue221 (testuser-9 特权用户 -> QueuePrivilegedUser (10), testuser-10 特权用户 -> QueuePrivilegedUser (10))
('b23e4567-e89b-12d3-a456-426614175029', 'b23e4567-e89b-12d3-a456-426614174026', 10),
('b23e4567-e89b-12d3-a456-426614175030', 'b23e4567-e89b-12d3-a456-426614174027', 10),
-- 组织2-项目B-queue222 (testuser-10 普通用户 -> QueueUser (9))
('c23e4567-e89b-12d3-a456-426614175031', 'c23e4567-e89b-12d3-a456-426614174028', 9),
-- admin用户(1)在项目B中 -> ProjectAdmin (6)
('c23e4567-e89b-12d3-a456-426614174099', 'c23e4567-e89b-12d3-a456-426614174099', 6),

-- 空组织的owner (testuser-5) -> OrganizationAdmin (3)
('d23e4567-e89b-12d3-a456-426614175032', 'a23e4567-e89b-12d3-a456-426614174010', 3),
-- 空组织的owner (testuser-7) -> OrganizationAdmin (3)
('0bd96bd5-d72a-40f1-a6ea-854a5956a98b', '6a0394b0-c758-4c93-9c93-143af6917a01', 3)

ON CONFLICT (id) DO NOTHING;