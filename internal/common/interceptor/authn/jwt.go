package authn

import (
	"fmt"
	"os"
	"time"

	jwt "github.com/golang-jwt/jwt/v4"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	"go.uber.org/zap"
)

type userClaims struct {
	UserId   int64  `json:"user_id"`
	Username string `json:"username"`
	// Email    string `json:"email"`
	jwt.RegisteredClaims
}

var TokenValidTimePeriod time.Duration

// JWT sign secret
var SignKey string

const defaultExpireSeconds = 8 * 60 * 60

func JWTInit() error {
	TokenValidTimePeriod = time.Second * defaultExpireSeconds
	config := config.GetConfig()

	if config.Token.JWTDefautExpire > 0 {
		//use config value if defined
		TokenValidTimePeriod = time.Second * time.Duration(config.Token.JWTDefautExpire)
	}

	if SignKey = GetSignKey(&config.Token); SignKey == "" {
		err := fmt.Errorf("failed to get JWT sign key")
		zap.S().Errorf(err.Error())
		return err
	}

	zap.S().Infof("JWT default valid seconds: %v", TokenValidTimePeriod.Seconds())
	return nil
}

// GetSignKey
// If the sign key is defined in env, use the value in env; otherwise, use the value from conf
func GetSignKey(conf *config.AuthConf) string {
	keyInEnv := os.Getenv("JWT_SIGN_KEY")
	if keyInEnv != "" {
		conf.JWTSignKey = keyInEnv
		zap.S().Info("JWT sign key has been udpated from environment variable")
	} else {
		//compatible with old env name
		keyInOldEnv := os.Getenv("SECRET_KEY")
		if keyInOldEnv != "" {
			conf.JWTSignKey = keyInOldEnv
		}
	}
	return conf.JWTSignKey
}

// Generate the JWT with the provided user claims
// validSeconds: the caller specified expire time; when <= 0, use the default valid time
// return values:
// - string: the JWT
// - int64: the expire time in unix time seconds
func GetJWT(userId int64, username string, validSeconds int) (string, int64, error) {
	expire := time.Now().Add(TokenValidTimePeriod)
	if validSeconds > 0 {
		//get expire time
		expire = time.Now().Add(time.Second * time.Duration(validSeconds))
	}

	//the user claims to be included in JWT
	c := userClaims{
		userId,
		username,
		jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expire),
			Issuer:    "core-service",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, c)

	//Sign with Key and get the singed token
	tokenSigned, err := token.SignedString([]byte(SignKey))
	if err != nil {
		return "", 0, err
	}
	return tokenSigned, expire.Unix(), nil
}

func parseJWT(jwtToken string) (*types.TokenUser, error) {
	//validate the signature and parse the claims in token
	token, err := jwt.ParseWithClaims(jwtToken, &userClaims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(SignKey), nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to validate the JWT token, detail: %v", err)
	}
	//check the token valid or not
	if claims, ok := token.Claims.(*userClaims); ok && token.Valid {
		return &types.TokenUser{
			ID:       claims.UserId,
			Username: claims.Username,
		}, nil
	}
	return nil, fmt.Errorf("failed to validate the JWT token")
}
