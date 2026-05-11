package types

import (
	"database/sql/driver"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type (
	// UUID is the primary key for database table
	UUID uuid.UUID
	// UUIDList represents a list of UUIDs
	UUIDList []UUID
)

// NewUUID creates a new random UUID or panics
func NewUUID() (id UUID) {
	uid := uuid.Must(uuid.NewV7())
	id.From(uid)
	return id
}

// NewUUIDList return UUID list
func NewUUIDList(n int) []UUID {
	if n < 0 {
		return nil
	}
	uuidList := make([]UUID, n)
	for i := 0; i < n; i++ {
		uuidList[i] = NewUUID()
	}
	return uuidList
}

// NewRandomUUID returns a Random (Version 7) UUID
func NewRandomUUID() (id UUID, err error) {
	uid, err := uuid.NewV7()
	if err != nil {
		return id, err
	}
	id.From(uid)
	return id, nil
}

// ParseUUID decodes s into a UUID or returns an error
func ParseUUID(s string) (id UUID, err error) {
	uid, err := uuid.Parse(s)
	if err != nil {
		return id, err
	}
	id.From(uid)
	return id, nil
}

// MustParseUUID is like Parse but panics if the string cannot be parsed.
func MustParseUUID(s string) (id UUID) {
	uid := uuid.MustParse(s)
	id.From(uid)
	return id
}

// MustParseUUIDList is like batch Parse but panics if the string cannot be parsed.
func MustParseUUIDList(s []string) (ids []UUID) {
	for _, str := range s {
		ids = append(ids, MustParseUUID(str))
	}
	return ids
}

// MustParseUUIDContainEmptyStr if str is "", return UUID, else MustParseUUID
func MustParseUUIDContainEmptyStr(s string) (id UUID) {
	if s == "" {
		return UUID{}
	}
	return MustParseUUID(s)
}

// UUID returns the underlying uuid.UUId
func (id UUID) UUID() uuid.UUID {
	return uuid.UUID(id)
}

// From replace current id to uid
func (id *UUID) From(uid uuid.UUID) {
	*id = UUID(uid)
}

// Scan implements sql.Scanner so UUIDs can be read from databases transparently
func (id *UUID) Scan(src interface{}) error {
	uid := id.UUID()
	if err := uid.Scan(src); err != nil {
		return err
	}
	id.From(uid)
	return nil
}

// Value implements sql.Valuer so that UUIDs can be written to databases
// transparently.
func (id UUID) Value() (driver.Value, error) {
	return id.UUID().MarshalBinary()
}

// MarshalJSON json marshal
func (id UUID) MarshalJSON() ([]byte, error) {
	str := "\"" + id.UUID().String() + "\""
	return []byte(str), nil
}

// UnmarshalJSON json unmarshal
func (id *UUID) UnmarshalJSON(content []byte) error {
	uid, err := uuid.ParseBytes(content)
	if err == nil {
		id.From(uid)
	}
	return nil
}

// IsEmpty returns if uuid is 00000000-0000-0000-0000-000000000000
func (id UUID) IsEmpty() bool {
	return id == UUID{}
}

// String stringify
func (id UUID) String() string {
	if id.IsEmpty() {
		return ""
	}
	return id.UUID().String()
}

// GormDBDataType returns database data type to gorm
func (id UUID) GormDBDataType(_ *gorm.DB, _ *schema.Field) string {
	return "binary(16)"
}

// StringList return string list
func (list UUIDList) StringList() (s []string) {
	for _, uuid := range list {
		s = append(s, uuid.String())
	}
	return s
}

// Contain checks if the UUID list contains the given UUID
func (list UUIDList) Contain(id UUID) bool {
	for _, uid := range list {
		if uid == id {
			return true
		}
	}
	return false
}

// UUIDOptionalStringPtr builds optional API/protobuf UUID string fields (*string, omitempty).
// Returns nil when id is nil. The pointed string is heap-allocated (safe to retain on return).
func UUIDOptionalStringPtr(id *UUID) *string {
	if id == nil {
		return nil
	}
	s := id.String()
	return &s
}
