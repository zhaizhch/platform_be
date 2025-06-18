package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	/* iam related */
	/* note:
	 *  due to auth is special and we want to hide some details about failure, so the "reason" part will give
	 *  more general reason like "Unauthenticated" for different cases. And the error message will give more details.
	 *  For httpstatus code, will do some distinguish.
	 *  For clearness, some errors with different name may share same reason&rpccode&httpstatuscode
	 */

	// BadValidPeriod bad valid time period specified
	BadValidPeriod = Factory.RegisterCode("070101", "BadValidPeriod", codes.InvalidArgument, http.StatusBadRequest)
	//FailGenerateJWT fail to generate JWT
	FailGenerateJWT = Factory.RegisterCode("070102", "FailGenerateJWT", codes.Internal, http.StatusInternalServerError)
	//FailOnDBOps fail on DB operations
	AuthFailOnDBOpsFail = Factory.RegisterCode("070103", "Unauthenticated", codes.Internal, http.StatusInternalServerError)
	//DBNotReady DB is not ready yet, tmporary code, remove later TODO - lxj
	AuthFailWithDBNotReady = Factory.RegisterCode("070104", "Unauthenticated", codes.Internal, http.StatusInternalServerError)
	//InvalidPassword password is invalid
	InvalidPassword = Factory.RegisterCode("070105", "Unauthenticated", codes.Unauthenticated, http.StatusUnauthorized)
	//AuthFailOnUserNotExist user not exist leaded auth fail
	AuthFailOnUserNotExist = Factory.RegisterCode("070106", "Unauthenticated", codes.Unauthenticated, http.StatusUnauthorized)
	//InvalidBasicToken the provide basic format token is not valid
	InvalidBasicToken = Factory.RegisterCode("070107", "Unauthenticated", codes.Unauthenticated, http.StatusUnauthorized)
	//InvalidJWT the provide basic JWT token is not valid
	InvalidJWT = Factory.RegisterCode("070108", "Unauthenticated", codes.Unauthenticated, http.StatusUnauthorized)
	// InvalidAuthorizationType the token is not valid or not supported
	InvalidAuthorizationType = Factory.RegisterCode("070109", "Unauthenticated", codes.InvalidArgument, http.StatusBadRequest)
)
