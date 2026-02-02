-- 更新 PlatformReportingAnalyst 的 display_name
UPDATE roles
SET display_name = '平台报表观察员'
WHERE name = 'PlatformReportingAnalyst';

-- 更新 OrganizationReportingAnalyst 的 display_name
UPDATE roles
SET display_name = '组织报表观察员'
WHERE name = 'OrganizationReportingAnalyst';

-- 更新 ProjectReportingAnalyst 的 display_name
UPDATE roles
SET display_name = '项目报表观察员'
WHERE name = 'ProjectReportingAnalyst';