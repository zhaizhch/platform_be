package types

import "context"

// TokenUser is the user parsed by certain token
type TokenUser struct {
	ID       int64
	Username string
	NewToken string
	AuthInfo AuthInfo
}

// CheckTokenInfo token && xff, 和上面的TokenUser一样，防止其循环引用
type CheckTokenInfo struct {
	XForwardedFor string `json:"x_forwarded_for"`
	Token         string `json:"token"`
}

// AuthType defines the type of authentication used.
type AuthType = string

const (
	// JWTToken jwt token auth type
	JWTToken AuthType = "JWTToken"
	// APIKey  api key auth type
	APIKey AuthType = "APIKey"
	// UserPass user pass auth type
	UserPass AuthType = "UserPass"
)

// AuthTypeKey is the key for the auth information in the context.
const (
	// AuthTypeKey is the key for the auth information in the context.
	AuthTypeKey contextKey = "authType"
)

// AuthInfo is the authentication information stored in the context.
type AuthInfo struct {
	AuthType  string
	KeyID     UUID
	ExpiredAt int64
}

// SetAuthInfo sets the authentication type in the context.
func SetAuthInfo(ctx context.Context, authInfo AuthInfo) context.Context {
	return context.WithValue(ctx, AuthTypeKey, authInfo)
}

// GetAuthInfo gets the authentication type from the context.
func GetAuthInfo(ctx context.Context) *AuthInfo {
	if value := ctx.Value(AuthTypeKey); value != nil {
		if authType, ok := value.(AuthInfo); ok {
			return &authType
		}
	}
	return nil
}
