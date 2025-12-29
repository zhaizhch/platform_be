// Package manager provides business logic for user management.
package manager

import (
	"context"
	"errors"
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/authmanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	errorsrpc "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pcdb "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/dbmodel"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"
	pbpmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/projectmanager"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// AuthManager handles business logic for user management.
type AuthManager struct {
	DB          *gorm.DB
	AuthDBModel dbmodel.AuthDBModel
	IAMDB       pcdb.IAMDB
	PmcClient   pbpmc.PMCServiceClient
}

// NewAuthManager creates a new AuthManager with the given database connection.
func NewAuthManager(db *gorm.DB, pmcClient pbpmc.PMCServiceClient) *AuthManager {
	return &AuthManager{
		DB:          db,
		AuthDBModel: dbmodel.NewAuthDBModel(),
		IAMDB:       pcdb.NewIAMDB(),
		PmcClient:   pmcClient,
	}
}

// CreateUser create user in DB
func (s *AuthManager) CreateUser(req *pb.CreateUserRequest) (*pb.UserBasicInfo, error) {
	user := &api.User{
		Username:    req.UserName,
		DisplayName: req.DisplayName,
		Password:    req.Password,
		Email:       req.Email,
	}
	if req.Phone != nil {
		user.Phone = *req.Phone
	}
	globalRoleIDs := req.GlobalRoleIdList
	err := s.AuthDBModel.CreateUser(s.DB, user, globalRoleIDs)
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, errorsrpc.NewRPCError(
				codes.UserAlreadyExist,
				fmt.Sprintf("duplicate username or email, err:%v", err.Error()),
			)
		}
		if errorsrpc.IsError(err, codes.FailedHashPassword) {
			zap.S().Errorf("Password hash failed")
			return nil, err
		}

		return nil, errorsrpc.NewRPCError(
			codes.FailOnDBOperations,
			fmt.Sprintf("the DB operation fails for create user %v with error : %s",
				user.ID, err.Error()),
		)
	}
	// fetch global roles and status info of created user
	resp, err := s.IAMDB.GetUserGlobalRolesAndStatus(s.DB, []*api.User{user})
	if err != nil {
		return nil, errorsrpc.NewRPCError(
			codes.FailOnDBOperations,
			fmt.Sprintf("the DB operation fails with error: %s", err.Error()),
		)
	}

	return resp[0], nil
}

// UpdateUserGlobalRole updates the global role of a user.
func (s *AuthManager) UpdateUserGlobalRole(req *pb.UpdateUserRolesRequest) error {
	err := s.AuthDBModel.UpdateUserGlobalRole(s.DB, req.UserId, req.RoleIdList)
	if err != nil {
		return errorsrpc.NewRPCError(
			codes.FailOnDBOperations,
			fmt.Sprintf("the DB operation fails with error: %s", err.Error()),
		)
	}

	return nil
}

// UpdateUser updates basic user information.
func (s *AuthManager) UpdateUser(req *pb.UpdateUserRequest) error {
	var colNames []dbmodel.UserColumn
	var colValues []interface{}

	if req.UserName != "" {
		colNames = append(colNames, dbmodel.Username)
		colValues = append(colValues, req.UserName)
	}
	if req.DisplayName != "" {
		colNames = append(colNames, dbmodel.DisplayName)
		colValues = append(colValues, req.DisplayName)
	}
	if req.Password != "" {
		raw, err := util.DecodeIncomingPassword(req.Password)
		if err != nil {
			zap.S().Errorf("failed to decode updated password for user %v: %v", req.UserId, err)
			return errorsrpc.NewRPCError(codes.FailedHashPassword,
				"failed to decode password for user")
		}
		hashed, err := util.BcryptHash(raw)
		if err != nil {
			zap.S().Errorf("failed to hash updated password for user %v: %v", req.UserId, err)
			return errorsrpc.NewRPCError(codes.FailedHashPassword,
				"failed to hash password for user")
		}
		colNames = append(colNames, dbmodel.Password)
		colValues = append(colValues, hashed)
	}

	// the phone is allowed to be empty; when not specified or specified to empty string, it means to clean up it
	colNames = append(colNames, dbmodel.Phone)
	colValues = append(colValues, req.Phone)

	if req.Email != "" {
		colNames = append(colNames, dbmodel.Email)
		colValues = append(colValues, req.Email)
	}

	err := s.AuthDBModel.UpdateUser(s.DB, req.UserId, colNames, colValues)
	if err != nil {
		zap.S().Errorf("update user %v failed, error: %s", req.UserId, err.Error())
		return errorsrpc.NewRPCError(
			codes.FailOnDBOperations,
			fmt.Sprintf("the DB operation fails with error: %s", err.Error()),
		)
	}

	return nil
}

// DeleteUser deletes a user from the system.
func (s *AuthManager) DeleteUser(ctx context.Context, req *pb.DeleteUserRequest) error {
	status, err := s.IAMDB.GetUserStatus(s.DB, req.UserId)
	if err != nil {
		return errorsrpc.NewRPCError(
			codes.FailOnDBOperations,
			fmt.Sprintf("the DB operation fails with error: %s", err.Error()),
		)
	}
	if status == apicommon.DELETING {
		return errorsrpc.NewRPCError(
			codes.FailOnDBOperations,
			fmt.Sprintf("the user is under deleting and cannot be deleted again."),
		)
	}

	column := []dbmodel.UserColumn{dbmodel.Status}
	colValues := []interface{}{apicommon.DELETING}
	err = s.AuthDBModel.UpdateUser(s.DB, req.UserId, column, colValues)
	if err != nil {
		return errorsrpc.NewRPCError(
			codes.FailOnDBOperations,
			fmt.Sprintf("the DB operation fails with error: %s", err.Error()),
		)
	}

	_, err = s.PmcClient.DeleteUserFromAllOrgUnits(ctx, &pbpmc.DeleteUserRequest{
		UserId: req.UserId,
	})
	if err != nil {
		return errorsrpc.NewRPCError(
			codes.FailedDeleteUser,
			fmt.Sprintf("failed to call project manager controller to delete user from all org-units with error: %s",
				err.Error()),
		)
	}

	return nil
}

// BlockUser block a user in the system.
func (s *AuthManager) BlockUser(req *pb.UpdateUserStatusRequest) error {
	// check current status
	status, err := s.AuthDBModel.CheckUserStatus(s.DB, req.UserId)
	if err != nil {
		return err
	}

	// check if the user is active
	if status != apicommon.ACTIVE {
		return errorsrpc.NewRPCError(codes.FailedPrecondition, "failed to block a non-active user")
	}

	// update user status of user peer relation to disabled
	column := []dbmodel.UserColumn{dbmodel.Status}
	colValues := []interface{}{apicommon.DISABLED}
	err = s.AuthDBModel.UpdateUser(s.DB, req.UserId, column, colValues)
	if err != nil {
		return errorsrpc.NewRPCError(
			codes.FailOnDBOperations,
			fmt.Sprintf("the DB operation fails with error: %s", err.Error()),
		)
	}

	return nil
}

// UnBlockUser unblock a user in the system.
func (s *AuthManager) UnBlockUser(req *pb.UpdateUserStatusRequest) error {
	// check current status
	status, err := s.AuthDBModel.CheckUserStatus(s.DB, req.UserId)
	if err != nil {
		return err
	}

	// check if the user is disabled
	if status != apicommon.DISABLED {
		return errorsrpc.NewRPCError(codes.FailedPrecondition, "failed to unblock a non-disabled user")
	}

	// update user status of user peer relation to active
	column := []dbmodel.UserColumn{dbmodel.Status}
	colValues := []interface{}{apicommon.ACTIVE}
	err = s.AuthDBModel.UpdateUser(s.DB, req.UserId, column, colValues)
	if err != nil {
		return errorsrpc.NewRPCError(
			codes.FailOnDBOperations,
			fmt.Sprintf("the DB operation fails with error: %s", err.Error()),
		)
	}

	return nil
}
