package models

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

func TestOperationConstants(t *testing.T) {
	if ImageTarget != 1 {
		t.Fatalf("unexpected ImageTarget value: %d", ImageTarget)
	}
	if ImportOp != 1 {
		t.Fatalf("unexpected ImportOp value: %d", ImportOp)
	}
	if Initialized != 0 {
		t.Fatalf("unexpected Initialized value: %d", Initialized)
	}
}

func TestImageOperation_ZeroAndAssign(t *testing.T) {
	var op ImageOperation
	// zero values
	if op.Status != Initialized {
		t.Fatalf("expected zero status to be Initialized, got %v", op.Status)
	}
	if op.StartedAt != nil || op.UpdatedAt != nil || op.DeletedAt != nil || op.CompletedAt != nil {
		t.Fatalf("expected nil time pointers on new operation")
	}

	// assign values
	now := time.Now()
	id := types.MustParseUUID("00000000-0000-0000-0000-000000000010")
	op = ImageOperation{
		ID:            id,
		TargetID:      id,
		TargetType:    ImageTarget,
		OperationType: ImportOp,
		Status:        Running,
		Message:       "ok",
		Progress:      42,
		CreatorID:     100,
		CreatedAt:     now,
		StartedAt:     &now,
		UpdatedAt:     &now,
		DeletedAt:     &now,
		CompletedAt:   &now,
	}

	if op.Progress != 42 || op.Message != "ok" || op.CreatorID != 100 {
		t.Fatalf("unexpected assigned fields: %+v", op)
	}
}

func TestImageOperation_JSONRoundtrip(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	id := types.MustParseUUID("00000000-0000-0000-0000-000000000020")
	op := ImageOperation{
		ID:            id,
		TargetID:      id,
		TargetType:    ProjectTarget,
		OperationType: BuildOp,
		Status:        Success,
		Message:       "done",
		Progress:      100,
		CreatorID:     200,
		CreatedAt:     now,
		StartedAt:     &now,
		UpdatedAt:     &now,
		CompletedAt:   &now,
	}

	data, err := json.Marshal(op)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	var out ImageOperation
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	// use reflect.DeepEqual because types.UUID uses underlying bytes
	if !reflect.DeepEqual(op.ID, out.ID) || !reflect.DeepEqual(op.TargetID, out.TargetID) {
		t.Fatalf("id mismatch after json roundtrip: %v vs %v", op.ID, out.ID)
	}
	if out.Progress != 100 || out.Message != "done" || out.CreatorID != 200 {
		t.Fatalf("field mismatch after json roundtrip: %+v", out)
	}
}
