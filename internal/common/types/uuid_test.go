package types

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseUUID(t *testing.T) {
	tests := []struct {
		s     string
		empty bool
	}{
		{
			s:     "00000000-0000-0000-0000-000000000000",
			empty: true,
		},
		{
			s:     "6fd65bc3-2b07-4d3e-9510-02bef7fd4465",
			empty: false,
		},
	}
	for i, test := range tests {
		t.Run(fmt.Sprintf("case[%d]", i), func(t *testing.T) {
			id, err := ParseUUID(test.s)
			assert.Nil(t, err)
			assert.Equal(t, test.empty, id.IsEmpty())
			if test.empty {
				assert.Empty(t, id.String())
			} else {
				assert.Equal(t, test.s, id.String())
			}
		})
	}
}

func TestUUIDOptionalStringPtr(t *testing.T) {
	ast := assert.New(t)
	ast.Nil(UUIDOptionalStringPtr(nil))

	u := MustParseUUID("6fd65bc3-2b07-4d3e-9510-02bef7fd4465")
	p := UUIDOptionalStringPtr(&u)
	ast.NotNil(p)
	ast.Equal(u.String(), *p)
}

func TestNewUUIDList(t *testing.T) {
	ast := assert.New(t)

	tests := []struct {
		n      int
		expect []UUID
	}{
		{n: 1, expect: []UUID{NewUUID()}},
		{n: 5, expect: []UUID{NewUUID(), NewUUID(), NewUUID(), NewUUID(), NewUUID()}},
		{n: -10, expect: nil},
	}

	for _, tc := range tests {
		uuidList := NewUUIDList(tc.n)
		ast.EqualValues(len(tc.expect), len(uuidList))
		for _, uuid := range uuidList {
			ast.EqualValues(uuid.IsEmpty(), false)
		}
	}
}
