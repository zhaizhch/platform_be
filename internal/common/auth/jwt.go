// Package auth provides the JWT authentication and authorization functions.
package auth

import (
	"fmt"
	"os"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	jwt "github.com/golang-jwt/jwt/v4"
	"go.uber.org/zap"
)

type userClaims struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	// Email    string `json:"email"`
	jwt.RegisteredClaims
}

// TokenValidTimePeriod JWT token valid time period
var TokenValidTimePeriod time.Duration

// SignKey JWT sign secret
var SignKey string

// defaultExpireSeconds default JWT token valid time period
const defaultExpireSeconds = 8 * 60 * 60 // 8 hours

// JWTInit initialize the JWT
func JWTInit() error {
	TokenValidTimePeriod = time.Second * defaultExpireSeconds
	configInstance := config.GetConfig()

	if configInstance.Token.JWTDefaultExpire > 0 {
		// use config value if defined
		TokenValidTimePeriod = time.Second * time.Duration(configInstance.Token.JWTDefaultExpire)
	}

	if SignKey = GetSignKey(&configInstance.Token); SignKey == "" {
		err := fmt.Errorf("failed to get JWT sign key")
		zap.S().Errorf(err.Error())
		return err
	}

	if valid := isValidHS256Key(SignKey); !valid {
		err := fmt.Errorf("the JWT sign key does not satisfy requirement")
		zap.S().Errorf(err.Error())
		return err
	}

	zap.S().Infof("JWT default valid seconds: %v", TokenValidTimePeriod.Seconds())
	return nil
}

// GetSignKey get the JWT sign key
// If the sign key is defined in env, use the value in env; otherwise, use the value from conf
func GetSignKey(conf *config.AuthConf) string {
	keyInEnv := os.Getenv("JWT_SIGN_KEY")
	if keyInEnv != "" {
		conf.JWTSignKey = keyInEnv
		zap.S().Info("JWT sign key has been updated from environment variable")
	}
	return conf.JWTSignKey
}

// GetJWT Generate the JWT with the provided user claims
// validSeconds: the caller specified expire time; when <= 0, use the default valid time
// return values:
// - string: the JWT
// - int64: the expire time in unix time seconds
func GetJWT(userID int64, username string, validSeconds int) (string, int64, error) {
	expire := time.Now().Add(TokenValidTimePeriod)
	if validSeconds > 0 {
		// get expire time
		expire = time.Now().Add(time.Second * time.Duration(validSeconds))
	}

	// the user claims to be included in JWT
	c := userClaims{
		UserID:   userID,
		Username: username,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expire),
			Issuer:    "core-service",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, c)

	// Sign with Key and get the singed token
	tokenSigned, err := token.SignedString([]byte(SignKey))
	if err != nil {
		return "", 0, err
	}
	return tokenSigned, expire.Unix(), nil
}

// ParseJWT parse the provided JWT token and return the contained user info
func ParseJWT(jwtToken string) (*types.TokenUser, error) {
	// validate the signature and parse the claims in token
	token, err := jwt.ParseWithClaims(jwtToken, &userClaims{}, func(token *jwt.Token) (interface{}, error) {
		_ = token
		return []byte(SignKey), nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to validate the JWT token, detail: %w", err)
	}
	// check the token valid or not
	if claims, ok := token.Claims.(*userClaims); ok && token.Valid {
		return &types.TokenUser{
			ID:       claims.UserID,
			Username: claims.Username,
			AuthInfo: types.AuthInfo{
				AuthType:  types.JWTToken,
				ExpiredAt: claims.ExpiresAt.Unix(),
			},
		}, nil
	}
	return nil, fmt.Errorf("failed to validate the JWT token")
}

// isValidHS256Key check the provided key to satisfy required format
func isValidHS256Key(secret string) bool {
	// 32 bytes - 64 bytes to match the SHA-256 algorithm strength
	if len([]byte(secret)) < 32 || len([]byte(secret)) > 64 {
		zap.S().Errorf("the key's length must be among 32 bytes to 64 bytes")
		return false
	}

	// require to be ASCII printable characters from 33-126, do not allow space
	for _, c := range secret {
		if c <= 32 || c > 126 {
			zap.S().Errorf("the key's characters must be in the ASCII range of 33 to 126")
			return false
		}
	}

	return true
}
