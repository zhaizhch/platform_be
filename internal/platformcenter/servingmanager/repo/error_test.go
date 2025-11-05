package repo

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

func TestIsConstraintViolation(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "duplicated key error",
			err:      gorm.ErrDuplicatedKey,
			expected: true,
		},
		{
			name:     "foreign key violated error",
			err:      gorm.ErrForeignKeyViolated,
			expected: true,
		},
		{
			name:     "check constraint violated error",
			err:      gorm.ErrCheckConstraintViolated,
			expected: true,
		},
		{
			name:     "wrapped duplicated key error",
			err:      errors.New("test: " + gorm.ErrDuplicatedKey.Error()),
			expected: false, // 不是 errors.Is 匹配
		},
		{
			name:     "wrapped with fmt.Errorf duplicated key",
			err:      errors.New("wrapped: " + gorm.ErrDuplicatedKey.Error()),
			expected: false, // fmt.Errorf 不会自动包装 errors.Is
		},
		{
			name:     "generic error",
			err:      errors.New("some other error"),
			expected: false,
		},
		{
			name:     "record not found error",
			err:      gorm.ErrRecordNotFound,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsConstraintViolation(tt.err)
			assert.Equal(t, tt.expected, result)
		})
	}
}
