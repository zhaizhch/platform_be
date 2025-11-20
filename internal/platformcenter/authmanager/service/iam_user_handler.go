package service

import (
	"errors"
	"fmt"
	"slices"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	errorsrpc "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// CheckUserPass check the username and password and return the user info if they are valid
func (iams *iamService) CheckUserPass(username, password string) (*iamapi.User, *iamapi.AuthErr) {
	userInfo, err := iams.IAMDB.GetUser(iams.DB, username)
	if err != nil {
		// for user not exist case, will return different http statuscode
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, &iamapi.AuthErr{
				ErrorCode:   codes.AuthFailOnUserNotExist,
				ErrorDetail: "the user is not found",
			}
		}
		return nil, &iamapi.AuthErr{
			ErrorCode:   codes.AuthFailOnDBOpsFail,
			ErrorDetail: fmt.Sprintf("the DB operation fails with error '%v'", err.Error()),
		}
	}

	// check password
	if err := util.VerifyBcryptHashedString(userInfo.Password, password); err != nil {
		zap.S().Errorf("password of user %s is incorrect, error: %v", username, err)

		return nil, &iamapi.AuthErr{
			ErrorCode:   codes.InvalidPassword,
			ErrorDetail: "user's password is invalid",
		}
	}

	return userInfo, nil
}

func (iams *iamService) GetUserDetail(userID int64) (*iamapi.UserDetailResponse, error) {
	queryParam := &iamapi.UserQuery{
		Userids: []int64{userID},
		Paging:  &types.Paging{},
	}
	users, _, err := iams.IAMDB.GetUserList(iams.DB, queryParam)
	if err != nil {
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			fmt.Sprintf("failed on query user with ID DB operations, detail: %s", err))
	}
	if len(users) == 0 {
		return nil, errorsrpc.NewRPCError(codes.UserNotExist,
			fmt.Sprintf("user %d does not exist", userID))
	}

	roleIDs, err := iams.IAMDB.GetUserRoleListWithoutScope(iams.DB, userID)
	if err != nil {
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			fmt.Sprintf("failed on query user roles operations, detail: %s", err))
	}
	if !slices.Contains(roleIDs, api.RoleIDMap[api.PlatformRoleAdmin]) && !slices.Contains(roleIDs,
		api.RoleIDMap[api.PlatformRoleAnalyst]) {
		// return "User" role if the user has no platform roles
		roleIDs = append(roleIDs, api.RoleIDMap[api.PlatformRoleUser])
	}

	return &iamapi.UserDetailResponse{
		UserBasicInfo: *users[0],
		UserRoleIDs:   roleIDs,
	}, nil
}

func (iams *iamService) GetUserList(request *pb.GetUserListRequest) (*pb.UserBasicInfoList, error) {
	// Parse parameters
	name := request.GetUserName()

	var paging types.Paging
	if request.GetPage() != nil {
		paging = types.NewPagingFromRequest(request.GetPage())
	} else {
		paging = types.NewPagingFromRequest(nil)
	}

	// Query users by name with paging
	queryParams := &iamapi.UserQuery{
		Paging:   &paging,
		UserName: name,
	}
	users, total, err := iams.IAMDB.GetUserList(iams.DB, queryParams)
	if err != nil {
		return nil, errorsrpc.NewRPCError(
			codes.FailOnDBOperations,
			fmt.Sprintf("the DB operation fails with error: %s", err.Error()),
		)
	}

	if len(users) == 0 {
		zap.S().Info("no users found")
		return &pb.UserBasicInfoList{
			Page: &pbcommon.PagingInfo{
				Total:    total,
				PageSize: paging.PageSize,
				Page:     paging.Page,
			},
			UserInfoList: []*pb.UserBasicInfo{},
		}, nil
	}

	list, err := iams.IAMDB.GetUserGlobalRolesAndStatus(iams.DB, users)
	if err != nil {
		return nil, errorsrpc.NewRPCError(
			codes.FailOnDBOperations,
			fmt.Sprintf("the DB operation fails with error: %s", err.Error()),
		)
	}

	resp := &pb.UserBasicInfoList{
		Page: &pbcommon.PagingInfo{
			Total:    total,
			PageSize: paging.PageSize,
			Page:     paging.Page,
		},
		UserInfoList: list,
	}
	return resp, nil
}

func (iams *iamService) GetUserStatus(userID int64) (string, error) {
	status, err := iams.IAMDB.GetUserStatus(iams.DB, userID)
	if err != nil {
		return "", errorsrpc.NewRPCError(
			codes.FailOnDBOperations,
			fmt.Sprintf("the DB operation fails with error: %s", err.Error()),
		)
	}
	return status, nil
}
