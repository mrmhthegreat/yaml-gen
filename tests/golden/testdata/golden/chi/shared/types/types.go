package types

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

// PostLayout is a string enum.
type PostLayout string

const (
	PostLayoutWide   PostLayout = "wide"
	PostLayoutNarrow PostLayout = "narrow"
	PostLayoutInApp  PostLayout = "in-app"
)

func (e PostLayout) String() string { return string(e) }

// IsValid reports whether e is a declared PostLayout value.
func (e PostLayout) IsValid() bool {
	switch e {
	case PostLayoutWide, PostLayoutNarrow, PostLayoutInApp:
		return true
	}
	return false
}

// PostLayoutValues returns every declared PostLayout value.
func PostLayoutValues() []PostLayout {
	return []PostLayout{PostLayoutWide, PostLayoutNarrow, PostLayoutInApp}
}

// Priority is a string enum.
type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityNormal Priority = "normal"
	PriorityHigh   Priority = "high"
	PriorityUrgent Priority = "urgent"
)

func (e Priority) String() string { return string(e) }

// IsValid reports whether e is a declared Priority value.
func (e Priority) IsValid() bool {
	switch e {
	case PriorityLow, PriorityNormal, PriorityHigh, PriorityUrgent:
		return true
	}
	return false
}

// PriorityValues returns every declared Priority value.
func PriorityValues() []Priority {
	return []Priority{PriorityLow, PriorityNormal, PriorityHigh, PriorityUrgent}
}

// UserRole is a string enum.
type UserRole string

const (
	UserRoleUser       UserRole = "user"
	UserRoleModerator  UserRole = "moderator"
	UserRoleAdmin      UserRole = "admin"
	UserRoleSuperAdmin UserRole = "super_admin"
)

func (e UserRole) String() string { return string(e) }

// IsValid reports whether e is a declared UserRole value.
func (e UserRole) IsValid() bool {
	switch e {
	case UserRoleUser, UserRoleModerator, UserRoleAdmin, UserRoleSuperAdmin:
		return true
	}
	return false
}

// UserRoleValues returns every declared UserRole value.
func UserRoleValues() []UserRole {
	return []UserRole{UserRoleUser, UserRoleModerator, UserRoleAdmin, UserRoleSuperAdmin}
}

// Visibility is a string enum.
type Visibility string

const (
	VisibilityPublic   Visibility = "public"
	VisibilityPrivate  Visibility = "private"
	VisibilityUnlisted Visibility = "unlisted"
)

func (e Visibility) String() string { return string(e) }

// IsValid reports whether e is a declared Visibility value.
func (e Visibility) IsValid() bool {
	switch e {
	case VisibilityPublic, VisibilityPrivate, VisibilityUnlisted:
		return true
	}
	return false
}

// VisibilityValues returns every declared Visibility value.
func VisibilityValues() []Visibility {
	return []Visibility{VisibilityPublic, VisibilityPrivate, VisibilityUnlisted}
}

// Address is serialised as JSON (stored as a JSONB column).
type Address struct {
	Street  string  `json:"street"`
	City    string  `json:"city"`
	Zip     *string `json:"zip"`
	Country string  `json:"country"`
}

// Value implements driver.Valuer (stored as jsonb).
func (x Address) Value() (driver.Value, error) {
	b, err := json.Marshal(x)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements sql.Scanner.
func (x *Address) Scan(value interface{}) error {
	var b []byte
	switch v := value.(type) {
	case nil:
		*x = Address{}
		return nil
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return fmt.Errorf("Address: cannot scan %T", value)
	}
	if len(b) == 0 {
		*x = Address{}
		return nil
	}
	return json.Unmarshal(b, x)
}

// Attachment is serialised as JSON (stored as a JSONB column).
type Attachment struct {
	URL   string  `json:"url"`
	Label *string `json:"label"`
	Size  int64   `json:"size"`
}

// Value implements driver.Valuer (stored as jsonb).
func (x Attachment) Value() (driver.Value, error) {
	b, err := json.Marshal(x)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements sql.Scanner.
func (x *Attachment) Scan(value interface{}) error {
	var b []byte
	switch v := value.(type) {
	case nil:
		*x = Attachment{}
		return nil
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return fmt.Errorf("Attachment: cannot scan %T", value)
	}
	if len(b) == 0 {
		*x = Attachment{}
		return nil
	}
	return json.Unmarshal(b, x)
}

// AttachmentList is a JSONB array of Attachment.
type AttachmentList []Attachment

// Value implements driver.Valuer (stored as jsonb).
func (x AttachmentList) Value() (driver.Value, error) {
	if x == nil {
		return "[]", nil
	}
	b, err := json.Marshal(x)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements sql.Scanner.
func (x *AttachmentList) Scan(value interface{}) error {
	var b []byte
	switch v := value.(type) {
	case nil:
		*x = AttachmentList{}
		return nil
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return fmt.Errorf("AttachmentList: cannot scan %T", value)
	}
	if len(b) == 0 {
		*x = AttachmentList{}
		return nil
	}
	return json.Unmarshal(b, x)
}

// GeoPoint is serialised as JSON (stored as a JSONB column).
type GeoPoint struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// Value implements driver.Valuer (stored as jsonb).
func (x GeoPoint) Value() (driver.Value, error) {
	b, err := json.Marshal(x)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements sql.Scanner.
func (x *GeoPoint) Scan(value interface{}) error {
	var b []byte
	switch v := value.(type) {
	case nil:
		*x = GeoPoint{}
		return nil
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return fmt.Errorf("GeoPoint: cannot scan %T", value)
	}
	if len(b) == 0 {
		*x = GeoPoint{}
		return nil
	}
	return json.Unmarshal(b, x)
}

// PostConfig is serialised as JSON (stored as a JSONB column).
type PostConfig struct {
	Name          string     `json:"name"`
	AllowComments bool       `json:"allow_comments"`
	Layout        PostLayout `json:"layout"`
	Seo           SeoMeta    `json:"seo"`
	Highlights    []string   `json:"highlights"`
	Note          *string    `json:"note"`
}

// Value implements driver.Valuer (stored as jsonb).
func (x PostConfig) Value() (driver.Value, error) {
	b, err := json.Marshal(x)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements sql.Scanner.
func (x *PostConfig) Scan(value interface{}) error {
	var b []byte
	switch v := value.(type) {
	case nil:
		*x = PostConfig{}
		return nil
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return fmt.Errorf("PostConfig: cannot scan %T", value)
	}
	if len(b) == 0 {
		*x = PostConfig{}
		return nil
	}
	return json.Unmarshal(b, x)
}

// SeoMeta is serialised as JSON (stored as a JSONB column).
type SeoMeta struct {
	Title       string   `json:"title"`
	Description *string  `json:"description"`
	Keywords    []string `json:"keywords"`
}

// Value implements driver.Valuer (stored as jsonb).
func (x SeoMeta) Value() (driver.Value, error) {
	b, err := json.Marshal(x)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements sql.Scanner.
func (x *SeoMeta) Scan(value interface{}) error {
	var b []byte
	switch v := value.(type) {
	case nil:
		*x = SeoMeta{}
		return nil
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return fmt.Errorf("SeoMeta: cannot scan %T", value)
	}
	if len(b) == 0 {
		*x = SeoMeta{}
		return nil
	}
	return json.Unmarshal(b, x)
}
