// Package service for services.
package service

import (
	"encoding/json"
	"slices"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	pmapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/report/db"
	"gitlab.bjuci.io/platform-be/internal/report/helper"
	"gitlab.bjuci.io/platform-be/internal/report/model"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func authorized(header *pb.Header, scopeID *int32) (bool, error) {
	scope := model.Scopes().Find(scopeID)
	if scope == nil {
		return false, errors.NewRPCError(codes.PermissionDenied, "the scope ID is required")
	}
	orgUnit := scope.OrgUnit()
	if orgUnit == nil {
		return false, errors.NewRPCError(codes.PermissionDenied, "the scope is unknown")
	}
	return authorize(header, orgUnit, api.PermissionViewAnalytics)
}

func prometheusAuthorized(header *pb.Header) (bool, error) {
	orgUnit := pmapi.OrgUnit{Type: types.OwnerTypePlatform.String(), ID: api.GetPlatformID()}
	return authorize(header, &orgUnit, api.PermissionViewAnalytics)
}

func authorize(header *pb.Header, orgUnit *pmapi.OrgUnit, permissions ...api.PlatformPermission) (bool, error) {
	userID := header.GetUser().GetId()
	ids := helper.Map(permissions, func(i int) int64 { return api.PermissionIDMap[permissions[i]] })
	items := []internalapi.VerifyPermissionItem{{OrgUnit: *orgUnit, PermissionIDs: ids}}
	mode := header.GetContext().GetInManagementMode()
	ok, _, err := internalapi.VerifyPermissions(db.Primary(), userID, items, mode, false)
	if err != nil {
		return false, errors.NewRPCError(codes.PermissionDenied, err.Error())
	}
	return ok, nil
}

func params(message proto.Message, only ...string) helper.M {
	m := helper.M{}
	bytes, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(message)
	if err == nil {
		err = json.Unmarshal(bytes, &m)
		if err != nil {
			return m
		}
	}
	delete(m, "header")
	for key := range m {
		if only != nil && !slices.Contains(only, key) {
			delete(m, key)
		} else if m[key] == nil {
			delete(m, key)
		}
	}
	return m
}

func msg[T any](model any) *T {
	message := new(T)
	bytes, err := json.Marshal(model)
	if err == nil {
		_ = protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(bytes, any(message).(proto.Message))
	}
	return message
}

func msgs[T any, U any](models []U) []*T {
	messages := make([]*T, len(models))
	for i := range models {
		messages[i] = msg[T](models[i])
	}
	return messages
}

func divide[M int32 | int64 | float64, D int32 | int64](m M, d D) float64 {
	if d == 0 {
		return 0
	}
	return float64(m) / float64(d)
}
