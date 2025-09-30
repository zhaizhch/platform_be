package api

// SimplifiedUserInfo simplified user info
type SimplifiedUserInfo struct {
	ID          int64  `json:"id,omitempty"`
	Username    string `json:"user_name,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
	Email       string `json:"email,omitempty"`
	Deleted     bool   `json:"user_deleted,omitempty"`
}
