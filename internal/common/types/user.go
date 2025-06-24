package types

// TokenUser is the user parsed by certain token
type TokenUser struct {
	ID       int64
	Username string
	NewToken string
}

// CheckTokenInfo token && xff, 和上面的TokenUser一样，防止其循环引用
type CheckTokenInfo struct {
	XForwardedFor string `json:"x_forwarded_for"`
	Token         string `json:"token"`
}
