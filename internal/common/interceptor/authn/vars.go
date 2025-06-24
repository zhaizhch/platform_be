package authn

// Header supported Authorization types
const (
	AuthzBearer   = "Bearer"
	AuthzAPIKey   = "APIKey"
	AuthzUserPass = "Basic"
)

// supported token types
const (
	JWTToken = "JWTToken"
	APIKey   = "APIKey"
)
