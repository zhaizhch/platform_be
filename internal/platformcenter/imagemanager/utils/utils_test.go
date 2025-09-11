package utils

import (
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
)

func TestToProtoImage_Nil(t *testing.T) {
	if ToProtoImage(nil, nil) != nil {
		t.Fatalf("expected nil when image is nil")
	}
}

func TestToProtoImage_FieldMappings_StatusAndType(t *testing.T) {
	id := types.MustParseUUID("00000000-0000-0000-0000-000000000101")
	now := time.Now().UTC()

	img := &models.Image{
		ID:          id,
		Name:        "name",
		Tag:         "v1",
		Description: "desc",
		Size:        123,
		CreatorID:   42,
		OwnerID:     "10",
		OwnerType:   types.OwnerTypeUser,
		SourceFrom:  "fqin",
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	// test types
	img.Type = models.Stock
	protoImg := ToProtoImage(img, nil)
	if protoImg.Type != "stock" {
		t.Fatalf("expected type stock, got %s", protoImg.Type)
	}
	img.Type = models.Custom
	protoImg = ToProtoImage(img, nil)
	if protoImg.Type != "custom" {
		t.Fatalf("expected type custom, got %s", protoImg.Type)
	}

	// test various statuses map to non-empty (and specific) strings
	statuses := map[models.Status]string{
		models.Active:     "active",
		models.Importing:  "importing",
		models.Building:   "building",
		models.Saving:     "saving",
		models.Copying:    "copying",
		models.Deleting:   "deleting",
		models.Deleted:    "deleted",
		models.Failed:     "failed",
		models.Deprecated: "deprecated",
		models.Obsolete:   "obsolete",
	}
	for st, expected := range statuses {
		img.Status = st
		p := ToProtoImage(img, nil)
		if p.Status != expected {
			t.Fatalf("status mapping failed for %v: got %s want %s", st, p.Status, expected)
		}
	}

	// unknown status
	img.Status = models.Status(9999)
	p := ToProtoImage(img, nil)
	if p.Status != "unknown" {
		t.Fatalf("expected unknown for unmapped status, got %s", p.Status)
	}
}

func TestToProtoUsedFor(t *testing.T) {
	// set bits 0 and 2 (common, training)
	b := models.Bit16((1 << 0) | (1 << 2))
	res := ToProtoUsedFor(b)
	if len(res) != 2 || res[0] != "common" || res[1] != "training" {
		t.Fatalf("unexpected usedfor: %v", res)
	}
}

func TestCheckImageOwnerPermission_UserProjectOrgPlatform(t *testing.T) {
	uuid := types.MustParseUUID("00000000-0000-0000-0000-000000000201")

	// nil image
	if err := CheckImageOwnerPermission(nil, 1, uuid, uuid); err == nil {
		t.Fatalf("expected error for nil image")
	}

	// user owner: non-numeric ownerID -> parse error -> deny
	img := &models.Image{ID: uuid, OwnerType: types.OwnerTypeUser, OwnerID: ""}
	if err := CheckImageOwnerPermission(img, 1, uuid, uuid); err == nil {
		t.Fatalf("expected permission denied for empty ownerID")
	}

	// user owner: matching
	img.OwnerID = "1"
	if err := CheckImageOwnerPermission(img, 1, uuid, uuid); err != nil {
		t.Fatalf("expected permission granted for matching user: %v", err)
	}

	// project owner: missing project id
	pid := types.MustParseUUID("00000000-0000-0000-0000-000000000202")
	img = &models.Image{ID: uuid, OwnerType: types.OwnerTypeProject}
	if err := CheckImageOwnerPermission(img, 1, uuid, pid); err == nil {
		t.Fatalf("expected permission denied when project id missing")
	}
	// project owner: mismatch
	img.ProjectID = &uuid
	if err := CheckImageOwnerPermission(img, 1, uuid, pid); err == nil {
		t.Fatalf("expected permission denied when project id mismatches")
	}
	// project owner: match
	img.ProjectID = &pid
	if err := CheckImageOwnerPermission(img, 1, uuid, pid); err != nil {
		t.Fatalf("expected permission granted for project owner: %v", err)
	}

	// organization owner
	img = &models.Image{ID: uuid, OwnerType: types.OwnerTypeOrganization}
	if err := CheckImageOwnerPermission(img, 1, uuid, pid); err == nil {
		t.Fatalf("expected permission denied when org id missing")
	}
	// set organization to pid (mismatch with organizationID param uuid)
	img.OrganizationID = &pid
	if err := CheckImageOwnerPermission(img, 1, uuid, pid); err == nil {
		t.Fatalf("expected permission denied when org id mismatches")
	}
	// set organization to match param
	img.OrganizationID = &uuid
	if err := CheckImageOwnerPermission(img, 1, uuid, pid); err != nil {
		t.Fatalf("expected permission granted for org owner: %v", err)
	}

	// platform owner should be allowed
	img = &models.Image{ID: uuid, OwnerType: types.OwnerTypePlatform}
	if err := CheckImageOwnerPermission(img, 9999, uuid, pid); err != nil {
		t.Fatalf("expected platform owner to be allowed: %v", err)
	}
}

func TestStrconvParseIntSafe(t *testing.T) {
	if _, err := StrconvParseIntSafe(""); err == nil {
		t.Fatalf("expected error for empty string")
	}
	v, err := StrconvParseIntSafe("123")
	if err != nil || v != 123 {
		t.Fatalf("unexpected parse result: %d %v", v, err)
	}
}

func TestToProtoImage_OptionalFields_Labels_Source_Owner(t *testing.T) {
	id := types.MustParseUUID("00000000-0000-0000-0000-000000000301")
	now := time.Now().UTC()
	del := now
	cluster := types.MustParseUUID("00000000-0000-0000-0000-000000000302")
	project := types.MustParseUUID("00000000-0000-0000-0000-000000000303")
	org := types.MustParseUUID("00000000-0000-0000-0000-000000000304")

	img := &models.Image{
		ID:             id,
		Name:           "n",
		Tag:            "t",
		Description:    "d",
		Size:           10,
		CreatorID:      2,
		OwnerID:        "3",
		OwnerType:      types.OwnerTypeProject,
		ClusterID:      &cluster,
		ProjectID:      &project,
		OrganizationID: &org,
		SourceFrom:     "from",
		CreatedAt:      now,
		UpdatedAt:      now,
		DeletedAt:      &del,
	}

	// test source type mappings
	img.SourceType = models.Import
	p := ToProtoImage(img, []*models.ImageLabel{nil, {Key: "k", Value: "v"}})
	if p.SourceType != "import" {
		t.Fatalf("unexpected source type import: %s", p.SourceType)
	}
	if p.ClusterId == "" || p.ProjectId == "" || p.OrganizationId == "" {
		t.Fatalf("expected optional ids to be present: %v %v %v", p.ClusterId, p.ProjectId, p.OrganizationId)
	}
	if p.DeletedAt == "" {
		t.Fatalf("expected DeletedAt to be set")
	}
	if len(p.Labels) != 1 || p.Labels[0].Key != "k" {
		t.Fatalf("labels conversion failed: %v", p.Labels)
	}

	img.SourceType = models.Build
	if ToProtoImage(img, nil).SourceType != "build" {
		t.Fatalf("build mapping failed")
	}
	img.SourceType = models.Save
	if ToProtoImage(img, nil).SourceType != "save" {
		t.Fatalf("save mapping failed")
	}
	img.SourceType = models.Copy
	if ToProtoImage(img, nil).SourceType != "copy" {
		t.Fatalf("copy mapping failed")
	}

	// owner type mapping via ToProtoImage
	img.OwnerType = types.OwnerTypeOrganization
	if ToProtoImage(img, nil).OwnerType != "organization" {
		t.Fatalf("owner type organization failed")
	}
	img.OwnerType = types.OwnerTypePlatform
	if ToProtoImage(img, nil).OwnerType != "platform" {
		t.Fatalf("owner type platform failed")
	}
	img.OwnerType = types.OwnerTypeUser
	if ToProtoImage(img, nil).OwnerType != "user" {
		t.Fatalf("owner type user failed")
	}

	// UsedFor: set all bits 0-4 and verify list length
	img.UsedFor = (1<<0 | 1<<1 | 1<<2 | 1<<3 | 1<<4)
	u := ToProtoImage(img, nil)
	if len(u.UsedFor) != 5 {
		t.Fatalf("expected 5 usedfor entries, got %d", len(u.UsedFor))
	}
}

func TestToProtoOwnerType_AllCases(t *testing.T) {
	if ToProtoOwnerType(types.OwnerTypeUser) != "user" {
		t.Fatalf("owner user mapping failed")
	}
	if ToProtoOwnerType(types.OwnerTypeProject) != "project" {
		t.Fatalf("owner project mapping failed")
	}
	if ToProtoOwnerType(types.OwnerTypeOrganization) != "organization" {
		t.Fatalf("owner organization mapping failed")
	}
	if ToProtoOwnerType(types.OwnerTypePlatform) != "platform" {
		t.Fatalf("owner platform mapping failed")
	}
	if ToProtoOwnerType(types.OwnerType(9999)) != "" {
		t.Fatalf("owner default mapping failed")
	}
}

func TestToModelUsedFor(t *testing.T) {
	// 测试空列表
	if ToModelUsedFor(nil) != 0 {
		t.Fatalf("expected 0 for nil usedFor")
	}

	// 测试单个用途
	bit := ToModelUsedFor([]string{"common"})
	if bit != 1 {
		t.Fatalf("expected 1 for common, got %d", bit)
	}

	// 测试多个用途
	bit = ToModelUsedFor([]string{"common", "training", "development"})
	expected := models.Bit16((1 << 0) | (1 << 2) | (1 << 4))
	if bit != expected {
		t.Fatalf("expected %d, got %d", expected, bit)
	}

	// 测试未知用途（应该被忽略）
	bit = ToModelUsedFor([]string{"common", "unknown"})
	if bit != 1 {
		t.Fatalf("expected 1 for common + unknown, got %d", bit)
	}
}

func TestGenerateRepoName(t *testing.T) {
	// 测试用户owner
	result := GenerateRepoName(types.OwnerTypeUser, "123", "my-image", "v1")
	expected := "user-123/my-image:v1"
	if result != expected {
		t.Fatalf("expected %s, got %s", expected, result)
	}

	// 测试项目owner
	result = GenerateRepoName(types.OwnerTypeProject, "project-456", "my-image", "v1")
	expected = "project-456/my-image:v1"
	if result != expected {
		t.Fatalf("expected %s, got %s", expected, result)
	}
}

func TestGenerateFQIN(t *testing.T) {
	result := GenerateFQIN("registry.example.com", "my-project", "my-repo")
	expected := "registry.example.com/my-project/my-repo"
	if result != expected {
		t.Fatalf("expected %s, got %s", expected, result)
	}
}

func TestGetImageConfig(t *testing.T) {
	config := GetImageConfig()
	if config == nil {
		t.Fatalf("expected non-nil config")
	}
}

func TestToModelOwnerType(t *testing.T) {
	// 测试所有有效的owner type
	if ToModelOwnerType("user") != types.OwnerTypeUser {
		t.Fatalf("expected OwnerTypeUser for 'user'")
	}
	if ToModelOwnerType("project") != types.OwnerTypeProject {
		t.Fatalf("expected OwnerTypeProject for 'project'")
	}
	if ToModelOwnerType("organization") != types.OwnerTypeOrganization {
		t.Fatalf("expected OwnerTypeOrganization for 'organization'")
	}
	if ToModelOwnerType("platform") != types.OwnerTypePlatform {
		t.Fatalf("expected OwnerTypePlatform for 'platform'")
	}
	// 测试未知类型，应该返回默认值 OwnerTypeUser
	if ToModelOwnerType("unknown") != types.OwnerTypeUser {
		t.Fatalf("expected OwnerTypeUser for unknown owner type")
	}
	if ToModelOwnerType("") != types.OwnerTypeUser {
		t.Fatalf("expected OwnerTypeUser for empty owner type")
	}
}

func TestToModelSourceType(t *testing.T) {
	// 测试所有有效的source type
	if ToModelSourceType("import") != models.Import {
		t.Fatalf("expected Import for 'import'")
	}
	if ToModelSourceType("build") != models.Build {
		t.Fatalf("expected Build for 'build'")
	}
	if ToModelSourceType("save") != models.Save {
		t.Fatalf("expected Save for 'save'")
	}
	if ToModelSourceType("copy") != models.Copy {
		t.Fatalf("expected Copy for 'copy'")
	}

	// 测试未知类型，应该返回默认值 Import
	if ToModelSourceType("unknown") != models.Import {
		t.Fatalf("expected Import for unknown source type")
	}
	if ToModelSourceType("") != models.Import {
		t.Fatalf("expected Import for empty source type")
	}
}

func TestToModelUsedFor_AdditionalCases(t *testing.T) {
	// 测试所有单独的用途
	testCases := map[string]models.Bit16{
		"inference":       1 << 1,
		"data_preprocess": 1 << 3,
	}

	for usedFor, expected := range testCases {
		result := ToModelUsedFor([]string{usedFor})
		if result != expected {
			t.Fatalf("expected %d for %s, got %d", expected, usedFor, result)
		}
	}

	// 测试重复的用途（应该没有影响）
	bit := ToModelUsedFor([]string{"common", "common", "training"})
	expected := models.Bit16((1 << 0) | (1 << 2))
	if bit != expected {
		t.Fatalf("expected %d for duplicate common, got %d", expected, bit)
	}
}
