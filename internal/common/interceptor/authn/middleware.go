package authn

import (
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/proto/platform/v1/common"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

// Middleware of authentication for gin
func Middleware(entry *logrus.Entry, authFunc AuthFunc) gin.HandlerFunc {
	if authFunc == nil {
		return func(context *gin.Context) {}
	}
	return func(c *gin.Context) {
		tokenKey := types.HeaderPlatformToken
		token := c.GetHeader(tokenKey)
		if len(token) == 0 {
			fail(c, codes.Unauthenticated, "header %q is required", tokenKey)
			return
		}
		xForwardedFor := types.HeaderXForwardedFor
		checkInfo := types.CheckTokenInfo{
			XForwardedFor: c.GetHeader(xForwardedFor),
			Token:         token,
		}
		user, err := authFunc(checkInfo)
		if err != nil {
			entry.WithError(err).Errorf("failed to authenticate: %v", err)
			fail(c, codes.Unauthenticated, "unauthenticated: %v", err)
			return
		}
		// set user to context
		c.Set(gin.AuthUserKey, &common.User{Id: user.ID, Alias: user.Alias})
		entry.Infof("succeeded to authenticate: %+v", user)

		// process
		c.Next()

		// set new token to response header
		c.Header(tokenKey, user.NewToken)
	}
}

func fail(c *gin.Context, code codes.ErrorCode, format string, a ...interface{}) {
	c.AbortWithStatusJSON(codes.Factory.GetHTTPCode(code.Code), errors.NewRPCErrorf(code, format, a...))
}
