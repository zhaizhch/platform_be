package types

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDatetime(t *testing.T) {
	tm := time.Date(2022, 8, 3, 10, 0, 0, 386*1e6, time.Local)

	d := NewDatetime(tm)
	assert.Equal(t, tm, d.Time())
	assert.Equal(t, "2022-08-03T10:00:00.386+08:00", d.String())
	assert.Equal(t, "2022-08-03T10:00:00", d.Readable())
	assert.Equal(t, "-", Datetime(0).Readable())
	t.Logf("readable: %v", d.Readable())
}
