// Package service for services.
package service

import (
	"encoding/json"
	"slices"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/db"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/i18n"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	pmapi "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	"gitlab.bjuci.io/platform-be/internal/report/model"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func authorized(header *pb.Header, scopeIDs ...int32) error {
	scopes := model.Scopes().Wherekv("id", scopeIDs).Take()
	if len(scopes) == 0 {
		msg := i18n.T(header.AcceptLanguage, i18n.ReportServiceScopeRequired.ID)
		return errors.NewRPCError(codes.PermissionDenied, msg)
	}
	for i := range scopes {
		orgUnit := scopes[i].OrgUnit()
		if orgUnit == nil {
			msg := i18n.T(header.AcceptLanguage, i18n.ReportServiceScopeUnknown.ID)
			return errors.NewRPCError(codes.PermissionDenied, msg)
		}
		if err := authorize(header, orgUnit, api.PermissionViewAnalytics); err != nil {
			return err
		}
	}
	return nil
}

func prometheusAuthorized(header *pb.Header) error {
	orgUnit := pmapi.OrgUnit{Type: types.OwnerTypePlatform.String(), ID: api.GetPlatformID()}
	return authorize(header, &orgUnit, api.PermissionViewMetrics)
}

func authorize(header *pb.Header, orgUnit *pmapi.OrgUnit, permissions ...api.PlatformPermission) error {
	userID := header.GetUser().GetId()
	ids := util.Map(permissions, func(i int) int64 { return api.PermissionIDMap[permissions[i]] })
	items := []internalapi.VerifyPermissionItem{{OrgUnit: *orgUnit, PermissionIDs: ids}}
	mode := header.GetContext().GetInManagementMode()
	ok, _, err := internalapi.VerifyPermissions(db.Primary(), userID, items, mode, false)
	if !ok {
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		return errors.NewRPCError(codes.PermissionDenied, msg)
	}
	return nil
}

func params(message proto.Message, only ...string) util.M {
	m := util.M{}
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
