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
	res := toProtoUsedFor(b)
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
	if _, err := strconvParseIntSafe(""); err == nil {
		t.Fatalf("expected error for empty string")
	}
	v, err := strconvParseIntSafe("123")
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
	if toProtoOwnerType(types.OwnerTypeUser) != "user" {
		t.Fatalf("owner user mapping failed")
	}
	if toProtoOwnerType(types.OwnerTypeProject) != "project" {
		t.Fatalf("owner project mapping failed")
	}
	if toProtoOwnerType(types.OwnerTypeOrganization) != "organization" {
		t.Fatalf("owner organization mapping failed")
	}
	if toProtoOwnerType(types.OwnerTypePlatform) != "platform" {
		t.Fatalf("owner platform mapping failed")
	}
	if toProtoOwnerType(types.OwnerType(9999)) != "" {
		t.Fatalf("owner default mapping failed")
	}
}
