INSERT INTO users (id,username, display_name, password_hash, email) VALUES (1,'admin','admin','$2a$10$OgcJRvbWRI2v/qBGcRoueuc/cj2/75JIK4hf/g/OlOng0idUlcsBW','admin@test.com');
-- TODO lxj remove this test data after adding user functions are ready
INSERT INTO users (id,username, display_name, password_hash, email) VALUES (2,'guest','guest','$2a$10$ALkGG9hzKlkD869DhjVB5uqK0f0X82qy2kEH0h2T0S/ksxqjAJCBu', 'guest@test.com');

-- Add roles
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
