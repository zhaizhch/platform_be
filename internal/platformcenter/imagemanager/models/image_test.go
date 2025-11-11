package models

import (
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

func TestBit16_Scan_Bytes(t *testing.T) {
	var b Bit16
	// 0x000B == 11 -> binary 0000000000001011
	if err := b.Scan([]byte{0x00, 0x0B}); err != nil {
		t.Fatalf("unexpected error scanning bytes: %v", err)
	}
	if b.String() != "0000000000001011" {
		t.Fatalf("unexpected bit string: %s", b.String())
	}

	v, err := b.Value()
	if err != nil {
		t.Fatalf("unexpected error from Value(): %v", err)
	}
	if vs, ok := v.(string); !ok || vs != "0000000000001011" {
		t.Fatalf("unexpected Value() output: %v (ok=%v)", v, ok)
	}
}

func TestBit16_Scan_String_Formats(t *testing.T) {
	var b Bit16
	// plain binary string
	if err := b.Scan("0000000000001011"); err != nil {
		t.Fatalf("scan plain string failed: %v", err)
	}
	if b != 11 {
		t.Fatalf("expected 11, got %d", b)
	}

	// with prefix/suffix: b'...'
	if err := b.Scan("b'0000000000001011'"); err != nil {
		t.Fatalf("scan quoted string failed: %v", err)
	}
	if b != 11 {
		t.Fatalf("expected 11 after quoted, got %d", b)
	}
}

func TestBit16_Scan_Errors(t *testing.T) {
	var b Bit16
	// nil value
	if err := b.Scan(nil); err == nil {
		t.Fatalf("expected error scanning nil")
	}

	// invalid byte length
	if err := b.Scan([]byte{0x01}); err == nil {
		t.Fatalf("expected error for invalid byte length")
	}

	// invalid string length
	if err := b.Scan("101"); err == nil {
		t.Fatalf("expected error for invalid string length")
	}

	// invalid string parse
	if err := b.Scan("00000000000010AB"); err == nil {
		t.Fatalf("expected parse error for non-binary chars")
	}

	// unsupported type
	if err := b.Scan(123); err == nil {
		t.Fatalf("expected unsupported type error")
	}
}

func TestBit16_Value_Type(t *testing.T) {
	b := Bit16(3) // binary 0000000000000011
	v, err := b.Value()
	if err != nil {
		t.Fatalf("unexpected err from Value(): %v", err)
	}
	// ensure result can be represented as a string
	if _, ok := v.(string); !ok {
		t.Fatalf("expected string from Value(), got %T", v)
	}
}

func TestBit16_Scan_Int64AndString(t *testing.T) {
	var b Bit16
	if err := b.Scan(int64(7)); err != nil {
		t.Fatalf("scan int64 failed: %v", err)
	}
	if b != 7 {
		t.Fatalf("expected value 7, got %d", b)
	}

	if b.String() != "0000000000000111" {
		t.Fatalf("unexpected string output: %s", b.String())
	}
}

func TestImageClone(t *testing.T) {
	var nilImage *Image
	if clone := nilImage.Clone(); clone != nil {
		t.Fatalf("expected nil clone when receiver is nil")
	}

	delAt := time.Unix(10, 0)
	projID := types.NewUUID()
	orgID := types.NewUUID()
	clusterID := types.NewUUID()
	original := &Image{
		ID:             types.MustParseUUID("00000000-0000-0000-0000-000000000111"),
		Name:           "test",
		Tag:            "latest",
		Description:    "desc",
		Type:           Stock,
		Size:           42,
		UsedFor:        Bit16(5),
		SourceType:     Import,
		Status:         Active,
		CreatorID:      100,
		OwnerID:        "owner",
		OwnerType:      types.OwnerTypeUser,
		ProjectID:      &projID,
		OrganizationID: &orgID,
		ClusterID:      &clusterID,
		SourceFrom:     "src",
		Fqin:           "foo/bar:tag",
		CreatedAt:      time.Unix(1, 0),
		UpdatedAt:      time.Unix(2, 0),
		DeletedAt:      &delAt,
	}

	clone := original.Clone()
	if clone == nil {
		t.Fatalf("expected non-nil clone")
	}
	if clone == original {
		t.Fatalf("expected distinct pointer for clone")
	}
	if clone.ID == original.ID {
		t.Fatalf("expected clone to have new ID")
	}
	if !clone.CreatedAt.After(original.CreatedAt) {
		t.Fatalf("expected clone.CreatedAt to be refreshed")
	}
	if !clone.UpdatedAt.After(original.UpdatedAt) {
		t.Fatalf("expected clone.UpdatedAt to be refreshed")
	}
	if clone.DeletedAt != nil {
		t.Fatalf("expected clone.DeletedAt to be nil")
	}

	if clone.Name != original.Name || clone.Tag != original.Tag || clone.Description != original.Description {
		t.Fatalf("expected metadata fields to be copied: %+v", clone)
	}
}
