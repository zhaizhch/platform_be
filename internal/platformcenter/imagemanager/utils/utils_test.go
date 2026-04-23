//revive:disable-next-line var-naming
package utils

import (
	"errors"
	"strings"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
)

// fakeMQ implements mq.PlatformMQ for tests
type fakeMQ struct {
	fail         bool
	lastExchange string
	lastRouting  string
	lastMessage  []byte
	lastHeaders  map[string]interface{}
}

func (f *fakeMQ) Publish(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	if f.fail {
		return errors.New("publish fail")
	}
	f.lastExchange = exchange
	f.lastRouting = routingKey
	f.lastMessage = message
	f.lastHeaders = headers
	return nil
}

func (f *fakeMQ) PublishConfirmed(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	return f.Publish(exchange, routingKey, message, headers)
}
func (f *fakeMQ) Consume(string, mq.MessageHandler, ...*mq.ConsumptionOptions) error { return nil }
func (f *fakeMQ) ConsumeTopic(string, string, mq.MessageHandler, ...*mq.ConsumptionOptions) error {
	return nil
}
func (f *fakeMQ) Close() error                   { return nil }
func (f *fakeMQ) Reconnect() error               { return nil }
func (f *fakeMQ) IsClosed() bool                 { return false }
func (f *fakeMQ) Cancel(string) error            { return nil }
func (f *fakeMQ) BindQueue(string, string) error { return nil }

func TestToProtoImage_Nil(t *testing.T) {
	if ToProtoImage(nil, nil) != nil {
		t.Fatalf("expected nil when image is nil")
	}
}

func TestUUIDToString(t *testing.T) {
	if UUIDToString(nil) != "" {
		t.Fatalf("expected empty string for nil UUID")
	}

	var empty types.UUID
	if UUIDToString(&empty) != "" {
		t.Fatalf("expected empty string for zero UUID")
	}

	id := types.NewUUID()
	idCopy := id
	if UUIDToString(&idCopy) != id.String() {
		t.Fatalf("expected %s, got %s", id.String(), UUIDToString(&idCopy))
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
		t.Fatalf(
			"expected optional ids to be present: %v %v %v",
			p.ClusterId,
			p.ProjectId,
			p.OrganizationId,
		)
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
	img.SourceType = models.StockSource
	if ToProtoImage(img, nil).SourceType != "stock" {
		t.Fatalf("stock mapping failed")
	}

	// owner type mapping via ToProtoImage
	img.OwnerType = types.OwnerTypeOrganization
	if ToProtoImage(img, nil).OwnerType != types.OwnerTypeStringMap[types.OwnerTypeOrganization] {
		t.Fatalf("owner type organization failed")
	}
	img.OwnerType = types.OwnerTypePlatform
	if ToProtoImage(img, nil).OwnerType != types.OwnerTypeStringMap[types.OwnerTypePlatform] {
		t.Fatalf("owner type platform failed")
	}
	img.OwnerType = types.OwnerTypeUser
	if ToProtoImage(img, nil).OwnerType != types.OwnerTypeStringMap[types.OwnerTypeUser] {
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
	if ToProtoOwnerType(types.OwnerTypeUser) != types.OwnerTypeStringMap[types.OwnerTypeUser] {
		t.Fatalf("owner user mapping failed")
	}
	if ToProtoOwnerType(types.OwnerTypeProject) != types.OwnerTypeStringMap[types.OwnerTypeProject] {
		t.Fatalf("owner project mapping failed")
	}
	if ToProtoOwnerType(types.OwnerTypeOrganization) != types.OwnerTypeStringMap[types.OwnerTypeOrganization] {
		t.Fatalf("owner organization mapping failed")
	}
	if ToProtoOwnerType(types.OwnerTypePlatform) != types.OwnerTypeStringMap[types.OwnerTypePlatform] {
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

func TestStatusConversionsAndOwnerParse(t *testing.T) {
	// ToProtoStatus
	if ToProtoStatus(models.Active) != "active" {
		t.Fatalf("ToProtoStatus active failed")
	}
	if ToProtoStatus(models.Status(9999)) != "unknown" {
		t.Fatalf("ToProtoStatus unknown failed")
	}

	// ToModelStatus
	if ToModelStatus("building") != models.Building {
		t.Fatalf("ToModelStatus building failed")
	}
	if ToModelStatus("not-present") != models.Active {
		t.Fatalf("ToModelStatus default failed")
	}

	// ParseProtoOwnerType
	ot, ok := ParseProtoOwnerType("user")
	if !ok || ot != types.OwnerTypeUser {
		t.Fatalf("ParseProtoOwnerType failed for user: %v %v", ot, ok)
	}
	_, ok = ParseProtoOwnerType("")
	if ok {
		t.Fatalf("ParseProtoOwnerType should fail for empty")
	}
}

func TestImageTypeConversionsAndFQINParseSend(t *testing.T) {
	if ToModelImageType(types.ImageTypeStock) != models.Stock {
		t.Fatalf("ToModelImageType stock failed")
	}
	if ToProtoImageType(models.Custom) != types.ImageTypeCustom {
		t.Fatalf("ToProtoImageType custom failed")
	}

	// GenerateFQIN
	cfg := &config.ImageConfig{}
	cfg.Common.Registry.Address = "reg.local"
	cfg.Common.Registry.StockProject = "stock"
	cfg.Common.Registry.Project = "proj"
	fq := GenerateFQIN(models.Stock, "repo:tag", cfg)
	if fq == "" {
		t.Fatalf("GenerateFQIN returned empty")
	}

	// ParseFQIN happy path
	r, repository, tag, err := ParseFQIN("reg.local/path/repo:mytag")
	if err != nil || r != "reg.local" || tag != "mytag" {
		t.Fatalf("ParseFQIN failed: %v %s %s", err, r, tag)
	}
	// ParseFQIN error paths
	if _, _, _, err := ParseFQIN("badfmt"); err == nil {
		t.Fatalf("ParseFQIN should fail for badfmt")
	}
	if _, _, _, err := ParseFQIN("reg/repo"); err == nil {
		t.Fatalf("ParseFQIN should fail when tag missing")
	}

	// SendMessage
	f := &fakeMQ{}
	if err := SendMessage(f, []byte("x")); err != nil {
		t.Fatalf("SendMessage failed: %v", err)
	}
	f2 := &fakeMQ{fail: true}
	if err := SendMessage(f2, []byte("x")); err == nil {
		t.Fatalf("SendMessage should return error when publish fails")
	}
	_ = repository // silence unused
}

func TestAllStatusCasesAndImageTypeDefaults(t *testing.T) {
	// exercise all ToModelStatus branches
	cases := map[string]models.Status{
		"active":     models.Active,
		"importing":  models.Importing,
		"building":   models.Building,
		"saving":     models.Saving,
		"copying":    models.Copying,
		"deleting":   models.Deleting,
		"deleted":    models.Deleted,
		"failed":     models.Failed,
		"deprecated": models.Deprecated,
		"obsolete":   models.Obsolete,
	}
	for s, expect := range cases {
		got := ToModelStatus(s)
		if got != expect {
			t.Fatalf("ToModelStatus %s expected %v got %v", s, expect, got)
		}
	}
	// default
	if ToModelStatus("nope") != models.Active {
		t.Fatalf("ToModelStatus default failed")
	}

	// ToModelImageType and default
	if ToModelImageType(types.ImageTypeStock) != models.Stock {
		t.Fatalf("ToModelImageType stock failed")
	}
	if ToModelImageType("unknown") != models.Custom {
		t.Fatalf("ToModelImageType default failed")
	}

	// ToProtoImageType branches
	if ToProtoImageType(models.Stock) != types.ImageTypeStock {
		t.Fatalf("ToProtoImageType stock failed")
	}
	if ToProtoImageType(models.Custom) != types.ImageTypeCustom {
		t.Fatalf("ToProtoImageType custom failed")
	}
	if ToProtoImageType(models.ImageType(9999)) != types.ImageTypeCustom {
		t.Fatalf("ToProtoImageType default failed")
	}

	// GenerateRepoName platform branch
	p := GenerateRepoName(types.OwnerTypePlatform, "o", "img", "t")
	if p != "img:t" {
		t.Fatalf("platform repo mismatch: %s", p)
	}
}

func TestImageTypeCustomAndFQINCustomBranch(t *testing.T) {
	// ToModelImageType custom string branch
	if ToModelImageType(types.ImageTypeCustom) != models.Custom {
		t.Fatalf("ToModelImageType custom failed")
	}

	// GenerateFQIN custom branch
	cfg := &config.ImageConfig{}
	cfg.Common.Registry.Address = "r"
	cfg.Common.Registry.StockProject = "stock"
	cfg.Common.Registry.Project = "proj"
	got := GenerateFQIN(models.Custom, "repo/name:tag", cfg)
	if got == "" || !strings.Contains(got, "proj") {
		t.Fatalf("GenerateFQIN custom branch failed: %s", got)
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
	if ToModelOwnerType(types.OwnerTypeStringMap[types.OwnerTypeUser]) != types.OwnerTypeUser {
		t.Fatalf("expected OwnerTypeUser for 'user'")
	}
	if ToModelOwnerType(types.OwnerTypeStringMap[types.OwnerTypeProject]) != types.OwnerTypeProject {
		t.Fatalf("expected OwnerTypeProject for 'project'")
	}
	if ToModelOwnerType(types.OwnerTypeStringMap[types.OwnerTypeOrganization]) != types.OwnerTypeOrganization {
		t.Fatalf("expected OwnerTypeOrganization for 'organization'")
	}
	if ToModelOwnerType(types.OwnerTypeStringMap[types.OwnerTypePlatform]) != types.OwnerTypePlatform {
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
	if ToModelSourceType("stock") != models.StockSource {
		t.Fatalf("expected StockSource for 'stock'")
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
