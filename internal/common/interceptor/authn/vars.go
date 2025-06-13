package authn

// Header supported Authorization types
const (
	AuthzBearer   = "Bearer"
	AuthzAPIKey   = "APIKey"
	AuthzUserPass = "Basic"
)

// supported token types
const (
	JWT_TOKEN = "JWTToken"
	API_KEY   = "APIKey"
)
