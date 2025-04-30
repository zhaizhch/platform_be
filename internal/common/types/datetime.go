package types

import "time"

// Datetime unix timestamp(in milliseconds)
type Datetime int64

// NewDatetime create Datetime from time.Time
func NewDatetime(t time.Time) Datetime {
	return Datetime(t.UnixMilli())
}

// NowDatetime returns current time
func NowDatetime() Datetime {
	return NewDatetime(time.Now())
}

// Int64 returns type int64
func (d Datetime) Int64() int64 {
	return int64(d)
}

// Time returns time.Time created by current Datetime
func (d Datetime) Time() time.Time {
	return time.UnixMilli(int64(d))
}

// String stringify
func (d Datetime) String() string {
	return d.Time().Format(time.RFC3339Nano)
}

// Readable returns readable string
func (d Datetime) Readable() string {
	if d.Int64() <= 0 {
		return "-"
	}
	layout := "2006-01-02T15:04:05"
	return d.Time().Format(layout)
}

// DataOnlyReadable return DataOnly readable string
func (d Datetime) DataOnlyReadable() string {
	if d.Int64() <= 0 {
		return "-"
	}
	DateOnly := "2006-01-02"
	return d.Time().Format(DateOnly)
}
