package models

import (
	"testing"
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
	if vs, ok := v.(string); !ok || vs != "B'0000000000001011'" {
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
