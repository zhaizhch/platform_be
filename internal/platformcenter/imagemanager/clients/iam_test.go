package clients

import (
	"errors"
	"testing"

	api "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	projectapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func resetIAMStubs() func() {
	origIsGlobalAdmin := isGlobalAdminFn
	origVerifyPermissions := verifyPermissionsFn
	origGetUserRoles := getUserRolesInOrgUnitFn
	origGetOrgUnitsPerm := getOrgUnitsHasPermFn
	origGetUsersInfo := getUsersSimplifiedInfoFn
	origNewAdminScope := newAdminScopeInfoFn
	origGetParentOrgUnit := getParentOrgUnitFn
	origGetOrgUnitsWithIDs := getOrgUnitsWithIDsFn
	origCollectUnique := collectUniqueOrgUnitsFn

	return func() {
		isGlobalAdminFn = origIsGlobalAdmin
		verifyPermissionsFn = origVerifyPermissions
		getUserRolesInOrgUnitFn = origGetUserRoles
		getOrgUnitsHasPermFn = origGetOrgUnitsPerm
		getUsersSimplifiedInfoFn = origGetUsersInfo
		newAdminScopeInfoFn = origNewAdminScope
		getParentOrgUnitFn = origGetParentOrgUnit
		getOrgUnitsWithIDsFn = origGetOrgUnitsWithIDs
		collectUniqueOrgUnitsFn = origCollectUnique
	}
}

func TestNewIAMClient(t *testing.T) {
	db := &gorm.DB{}
	client := NewIAMClient(db)
	require.NotNil(t, client)
	require.Equal(t, db, client.db)
}

func TestIAMClient_IsGlobalAdmin(t *testing.T) {
	client := &IAMClient{db: &gorm.DB{}}

	t.Run("invalid inputs", func(t *testing.T) {
		require.False(t, (*IAMClient)(nil).IsGlobalAdmin(1))
		require.False(t, (&IAMClient{}).IsGlobalAdmin(1))
		require.False(t, client.IsGlobalAdmin(0))
	})

	t.Run("delegates to iam service", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		called := false
		isGlobalAdminFn = func(db *gorm.DB, userID int64) bool {
			called = true
			require.NotNil(t, db)
			require.Equal(t, int64(42), userID)
			return true
		}

		require.True(t, client.IsGlobalAdmin(42))
		require.True(t, called)
	})
}

type stubAdminScope struct{}

func (stubAdminScope) HasProject(types.UUID) bool      { return true }
func (stubAdminScope) HasOrganization(types.UUID) bool { return true }
func (stubAdminScope) ProjectsForOrg(types.UUID) []types.UUID {
	return []types.UUID{types.MustParseUUID("11111111-1111-1111-1111-111111111111")}
}

func (stubAdminScope) ProjectIDs() []types.UUID {
	return []types.UUID{types.MustParseUUID("22222222-2222-2222-2222-222222222222")}
}

func (stubAdminScope) OrganizationIDs() []types.UUID {
	return []types.UUID{types.MustParseUUID("33333333-3333-3333-3333-333333333333")}
}

func (stubAdminScope) OrganizationNames() map[types.UUID]string {
	id := types.MustParseUUID("33333333-3333-3333-3333-333333333333")
	return map[types.UUID]string{id: "org"}
}

func (stubAdminScope) ProjectNames() map[types.UUID]string {
	id := types.MustParseUUID("22222222-2222-2222-2222-222222222222")
	return map[types.UUID]string{id: "proj"}
}

func TestIAMClient_ResolveAdminScope(t *testing.T) {
	client := &IAMClient{db: &gorm.DB{}}

	t.Run("invalid input", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		calls := 0
		newAdminScopeInfoFn = func(db *gorm.DB, userID int64) (projectapi.AdminScope, error) {
			calls++
			require.Nil(t, db)
			require.Equal(t, int64(0), userID)
			return stubAdminScope{}, nil
		}

		scope, err := client.ResolveAdminScope(0)
		require.NoError(t, err)
		require.NotNil(t, scope)
		require.Equal(t, 1, calls)
	})

	t.Run("success", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		expected := stubAdminScope{}
		newAdminScopeInfoFn = func(db *gorm.DB, userID int64) (projectapi.AdminScope, error) {
			require.Equal(t, int64(77), userID)
			require.NotNil(t, db)
			return expected, nil
		}

		scope, err := client.ResolveAdminScope(77)
		require.NoError(t, err)
		require.Equal(t, expected, scope)
	})

	t.Run("error", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		newAdminScopeInfoFn = func(*gorm.DB, int64) (projectapi.AdminScope, error) {
			return nil, errors.New("boom")
		}

		scope, err := client.ResolveAdminScope(99)
		require.Error(t, err)
		require.Nil(t, scope)
	})
}

func TestIAMClient_VerifyPermissionCalls(t *testing.T) {
	client := &IAMClient{db: &gorm.DB{}}
	projectID := types.MustParseUUID("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	orgID := types.MustParseUUID("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")

	type testCase struct {
		name               string
		call               func(*IAMClient) (bool, error)
		expectedType       string
		expectedID         types.UUID
		expectedPermission int64
		expectErr          bool
	}

	tests := []testCase{
		{
			name: "CanCreateImageInProject",
			call: func(c *IAMClient) (bool, error) {
				return c.CanCreateImageInProject(100, projectID, true, true)
			},
			expectedType:       types.ProjectLevel,
			expectedID:         projectID,
			expectedPermission: api.PermissionIDMap[api.PermissionViewProjectMeta],
		},
		{
			name: "CanViewProjectSharedImages",
			call: func(c *IAMClient) (bool, error) {
				return c.CanViewProjectSharedImages(100, projectID, false, false)
			},
			expectedType:       types.ProjectLevel,
			expectedID:         projectID,
			expectedPermission: api.PermissionIDMap[api.PermissionViewSharedImage],
		},
		{
			name: "CanCreateImageInOrganization",
			call: func(c *IAMClient) (bool, error) {
				return c.CanCreateImageInOrganization(100, orgID, false, true)
			},
			expectedType:       types.OrganizationLevel,
			expectedID:         orgID,
			expectedPermission: api.PermissionIDMap[api.PermissionViewOrganizationMeta],
		},
		{
			name: "CanShareImage",
			call: func(c *IAMClient) (bool, error) {
				return c.CanShareImage(100, orgID, types.OrganizationLevel, true, true)
			},
			expectedType:       types.OrganizationLevel,
			expectedID:         orgID,
			expectedPermission: api.PermissionIDMap[api.PermissionCreateSharedImage],
		},
		{
			name: "CanDeleteSharedImage",
			call: func(c *IAMClient) (bool, error) {
				return c.CanDeleteSharedImage(100, orgID, types.OrganizationLevel, true, false)
			},
			expectedType:       types.OrganizationLevel,
			expectedID:         orgID,
			expectedPermission: api.PermissionIDMap[api.PermissionDeleteSharedImage],
		},
		{
			name: "CanDeleteUserImage",
			call: func(c *IAMClient) (bool, error) {
				return c.CanDeleteUserImage(100, orgID, types.OrganizationLevel, true, false)
			},
			expectedType:       types.OrganizationLevel,
			expectedID:         orgID,
			expectedPermission: api.PermissionIDMap[api.PermissionDeleteUserImage],
		},
		{
			name: "CanModifySharedImageMeta",
			call: func(c *IAMClient) (bool, error) {
				return c.CanModifySharedImageMeta(100, orgID, types.OrganizationLevel, true, false)
			},
			expectedType:       types.OrganizationLevel,
			expectedID:         orgID,
			expectedPermission: api.PermissionIDMap[api.PermissionModifySharedImageMeta],
		},
		{
			name: "CanViewUserImage",
			call: func(c *IAMClient) (bool, error) {
				return c.CanViewUserImage(100, projectID, true, false)
			},
			expectedType:       types.ProjectLevel,
			expectedID:         projectID,
			expectedPermission: api.PermissionIDMap[api.PermissionViewUserImage],
		},
		{
			name: "CanViewSharedImage",
			call: func(c *IAMClient) (bool, error) {
				return c.CanViewSharedImage(100, orgID, types.OrganizationLevel, true, false)
			},
			expectedType:       types.OrganizationLevel,
			expectedID:         orgID,
			expectedPermission: api.PermissionIDMap[api.PermissionViewSharedImage],
		},
		{
			name: "error propagation",
			call: func(c *IAMClient) (bool, error) {
				return c.CanShareImage(100, orgID, types.OrganizationLevel, true, false)
			},
			expectedType:       types.OrganizationLevel,
			expectedID:         orgID,
			expectedPermission: api.PermissionIDMap[api.PermissionCreateSharedImage],
			expectErr:          true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			restore := resetIAMStubs()
			defer restore()

			verifyPermissionsFn = func(db *gorm.DB, userID int64, permissionList []iamapi.VerifyPermissionItem, _ bool, _ bool) (bool, []*iamapi.LackedPermissionItem, error) {
				require.NotNil(t, db)
				require.Equal(t, int64(100), userID)
				require.Len(t, permissionList, 1)
				item := permissionList[0]
				require.Equal(t, tc.expectedType, item.OrgUnit.Type)
				require.Equal(t, tc.expectedID, item.OrgUnit.ID)
				require.Len(t, item.PermissionIDs, 1)
				require.Equal(t, tc.expectedPermission, item.PermissionIDs[0])
				if tc.expectErr {
					return false, nil, errors.New("verify error")
				}
				return true, nil, nil
			}

			ok, err := tc.call(client)
			if tc.expectErr {
				require.Error(t, err)
				require.False(t, ok)
				return
			}
			require.NoError(t, err)
			require.True(t, ok)
		})
	}
}

func TestIAMClient_CanViewProjectSharedImagesEmptyProject(t *testing.T) {
	client := &IAMClient{db: &gorm.DB{}}
	ok, err := client.CanViewProjectSharedImages(100, types.UUID{}, true, true)
	require.Error(t, err)
	require.False(t, ok)
}

func TestIAMClient_VerifyPermissionFalse(t *testing.T) {
	restore := resetIAMStubs()
	defer restore()

	verifyPermissionsFn = func(*gorm.DB, int64, []iamapi.VerifyPermissionItem, bool, bool) (bool, []*iamapi.LackedPermissionItem, error) {
		return false, nil, nil
	}

	client := &IAMClient{db: &gorm.DB{}}
	ok, err := client.CanShareImage(100, types.MustParseUUID("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"), types.OrganizationLevel, true, false)
	require.NoError(t, err)
	require.False(t, ok)
}

func TestIAMClient_CanManageImage(t *testing.T) {
	client := &IAMClient{db: &gorm.DB{}}

	t.Run("invalid type", func(t *testing.T) {
		ok, err := client.CanManageImage(100, types.UUID{}, "invalid")
		require.Error(t, err)
		require.False(t, ok)
	})

	t.Run("role lookup", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		called := false
		getUserRolesInOrgUnitFn = func(db *gorm.DB, userID int64, unit projectapi.OrgUnit) ([]int64, error) {
			called = true
			require.NotNil(t, db)
			require.Equal(t, int64(100), userID)
			require.Equal(t, types.OrganizationLevel, unit.Type)
			require.Equal(t, types.MustParseUUID("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"), unit.ID)
			return []int64{api.RoleIDMap[api.OrganizationRoleAdmin]}, nil
		}

		ok, err := client.CanManageImage(100, types.MustParseUUID("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"), types.OrganizationLevel)
		require.NoError(t, err)
		require.True(t, ok)
		require.True(t, called)
	})

	t.Run("platform default id", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		getUserRolesInOrgUnitFn = func(_ *gorm.DB, _ int64, unit projectapi.OrgUnit) ([]int64, error) {
			require.Equal(t, api.GetPlatformID(), unit.ID)
			return []int64{api.RoleIDMap[api.PlatformRoleAdmin]}, nil
		}

		ok, err := client.CanManageImage(100, types.UUID{}, types.PlatformLevel)
		require.NoError(t, err)
		require.True(t, ok)
	})

	t.Run("error from backend", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		getUserRolesInOrgUnitFn = func(*gorm.DB, int64, projectapi.OrgUnit) ([]int64, error) {
			return nil, errors.New("boom")
		}

		ok, err := client.CanManageImage(100, types.MustParseUUID("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"), types.OrganizationLevel)
		require.Error(t, err)
		require.False(t, ok)
	})

	t.Run("no admin role", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		getUserRolesInOrgUnitFn = func(*gorm.DB, int64, projectapi.OrgUnit) ([]int64, error) {
			return []int64{api.RoleIDMap[api.OrganizationRoleUser]}, nil
		}

		ok, err := client.CanManageImage(100, types.MustParseUUID("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"), types.OrganizationLevel)
		require.NoError(t, err)
		require.False(t, ok)
	})
}

func TestIAMClient_GetOrgIDForProject(t *testing.T) {
	client := &IAMClient{db: &gorm.DB{}}

	t.Run("nil client", func(t *testing.T) {
		id, err := (*IAMClient)(nil).GetOrgIDForProject(types.MustParseUUID("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"))
		require.Error(t, err)
		require.Equal(t, types.UUID{}, id)
	})

	t.Run("empty project", func(t *testing.T) {
		id, err := client.GetOrgIDForProject(types.UUID{})
		require.Error(t, err)
		require.Equal(t, types.UUID{}, id)
	})

	validID := types.MustParseUUID("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")

	t.Run("backend error", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		getParentOrgUnitFn = func(*gorm.DB, *projectapi.OrgUnit) (*projectapi.OrgUnit, error) {
			return nil, errors.New("boom")
		}

		id, err := client.GetOrgIDForProject(validID)
		require.Error(t, err)
		require.Equal(t, types.UUID{}, id)
	})

	t.Run("nil parent", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		getParentOrgUnitFn = func(*gorm.DB, *projectapi.OrgUnit) (*projectapi.OrgUnit, error) {
			return nil, nil
		}

		id, err := client.GetOrgIDForProject(validID)
		require.Error(t, err)
		require.Equal(t, types.UUID{}, id)
	})

	t.Run("wrong type", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		getParentOrgUnitFn = func(*gorm.DB, *projectapi.OrgUnit) (*projectapi.OrgUnit, error) {
			return &projectapi.OrgUnit{Type: types.ProjectLevel, ID: validID}, nil
		}

		id, err := client.GetOrgIDForProject(validID)
		require.Error(t, err)
		require.Equal(t, types.UUID{}, id)
	})

	t.Run("empty id", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		getParentOrgUnitFn = func(*gorm.DB, *projectapi.OrgUnit) (*projectapi.OrgUnit, error) {
			return &projectapi.OrgUnit{Type: types.OrganizationLevel, ID: types.UUID{}}, nil
		}

		id, err := client.GetOrgIDForProject(validID)
		require.Error(t, err)
		require.Equal(t, types.UUID{}, id)
	})

	t.Run("success", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		expected := types.MustParseUUID("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
		getParentOrgUnitFn = func(*gorm.DB, *projectapi.OrgUnit) (*projectapi.OrgUnit, error) {
			return &projectapi.OrgUnit{Type: types.OrganizationLevel, ID: expected}, nil
		}

		id, err := client.GetOrgIDForProject(validID)
		require.NoError(t, err)
		require.Equal(t, expected, id)
	})
}

func TestIAMClient_GetOrgUnitIDNameMap(t *testing.T) {
	client := &IAMClient{db: &gorm.DB{}}

	t.Run("backend error", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		getOrgUnitsHasPermFn = func(*gorm.DB, int64, int64, bool) ([]*projectapi.OrgUnit, error) {
			return nil, errors.New("boom")
		}

		result, err := client.GetOrgUnitIDNameMap(100, true)
		require.Error(t, err)
		require.Nil(t, result)
	})

	t.Run("no units", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		getOrgUnitsHasPermFn = func(*gorm.DB, int64, int64, bool) ([]*projectapi.OrgUnit, error) {
			return nil, nil
		}

		result, err := client.GetOrgUnitIDNameMap(100, true)
		require.NoError(t, err)
		require.Nil(t, result)
	})

	t.Run("details lookup error", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		unit := &projectapi.OrgUnit{Type: types.OrganizationLevel, ID: types.MustParseUUID("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")}
		getOrgUnitsHasPermFn = func(*gorm.DB, int64, int64, bool) ([]*projectapi.OrgUnit, error) {
			return []*projectapi.OrgUnit{unit}, nil
		}
		getOrgUnitsWithIDsFn = func(*gorm.DB, []*projectapi.OrgUnit, bool) (map[string]*projectapi.OrgUnitInTree, []types.UUID, error) {
			return nil, nil, errors.New("boom")
		}

		result, err := client.GetOrgUnitIDNameMap(100, true)
		require.Error(t, err)
		require.Nil(t, result)
	})

	t.Run("fallback to empty name", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		unit := &projectapi.OrgUnit{Type: types.OrganizationLevel, ID: types.MustParseUUID("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")}
		getOrgUnitsHasPermFn = func(*gorm.DB, int64, int64, bool) ([]*projectapi.OrgUnit, error) {
			return []*projectapi.OrgUnit{unit, nil}, nil
		}
		getOrgUnitsWithIDsFn = func(*gorm.DB, []*projectapi.OrgUnit, bool) (map[string]*projectapi.OrgUnitInTree, []types.UUID, error) {
			return map[string]*projectapi.OrgUnitInTree{}, nil, nil
		}

		result, err := client.GetOrgUnitIDNameMap(100, true)
		require.NoError(t, err)
		require.Equal(t, map[string]string{unit.ID.String(): ""}, result)
	})

	t.Run("no valid units after filtering", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		getOrgUnitsHasPermFn = func(*gorm.DB, int64, int64, bool) ([]*projectapi.OrgUnit, error) {
			return []*projectapi.OrgUnit{
				nil,
				{Type: types.QueueLevel, ID: types.MustParseUUID("dddddddd-dddd-dddd-dddd-dddddddddddd")},
			}, nil
		}

		result, err := client.GetOrgUnitIDNameMap(100, false)
		require.NoError(t, err)
		require.Nil(t, result)
	})

	t.Run("collect unique stubs invalid entries", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		collectUniqueOrgUnitsFn = func([]*projectapi.OrgUnit) []*projectapi.OrgUnit {
			return []*projectapi.OrgUnit{
				nil,
				{Type: types.OrganizationLevel, ID: types.UUID{}},
			}
		}
		getOrgUnitsHasPermFn = func(*gorm.DB, int64, int64, bool) ([]*projectapi.OrgUnit, error) {
			return []*projectapi.OrgUnit{{Type: types.OrganizationLevel, ID: types.UUID{}}}, nil
		}
		getOrgUnitsWithIDsFn = func(*gorm.DB, []*projectapi.OrgUnit, bool) (map[string]*projectapi.OrgUnitInTree, []types.UUID, error) {
			return map[string]*projectapi.OrgUnitInTree{}, nil, nil
		}

		result, err := client.GetOrgUnitIDNameMap(100, false)
		require.NoError(t, err)
		require.Nil(t, result)
	})

	t.Run("success", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		orgID := types.MustParseUUID("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
		projectID := types.MustParseUUID("cccccccc-cccc-cccc-cccc-cccccccccccc")
		units := []*projectapi.OrgUnit{
			{Type: types.OrganizationLevel, ID: orgID},
			{Type: types.ProjectLevel, ID: projectID},
			{Type: types.ProjectLevel, ID: projectID}, // duplicate should be removed
			{Type: "queue", ID: projectID},            // ignored type
		}

		getOrgUnitsHasPermFn = func(*gorm.DB, int64, int64, bool) ([]*projectapi.OrgUnit, error) {
			return units, nil
		}

		getOrgUnitsWithIDsFn = func(*gorm.DB, []*projectapi.OrgUnit, bool) (map[string]*projectapi.OrgUnitInTree, []types.UUID, error) {
			return map[string]*projectapi.OrgUnitInTree{
				orgID.String(): {
					ID:   orgID,
					Name: "OrgName",
				},
				projectID.String(): {
					ID:   projectID,
					Name: "ProjName",
				},
			}, nil, nil
		}

		result, err := client.GetOrgUnitIDNameMap(100, false)
		require.NoError(t, err)
		require.Equal(t, map[string]string{
			orgID.String():     "OrgName",
			projectID.String(): "ProjName",
		}, result)
	})
}

func TestIAMClient_GetUserDisplayNameMap(t *testing.T) {
	client := &IAMClient{db: &gorm.DB{}}

	t.Run("empty input", func(t *testing.T) {
		result, err := client.GetUserDisplayNameMap(nil)
		require.NoError(t, err)
		require.Nil(t, result)
	})

	t.Run("backend error", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		getUsersSimplifiedInfoFn = func(*gorm.DB, []int64, bool) (map[int64]*api.SimplifiedUserInfo, error) {
			return nil, errors.New("boom")
		}

		result, err := client.GetUserDisplayNameMap([]int64{1})
		require.Error(t, err)
		require.Nil(t, result)
	})

	t.Run("filter nil and empty names", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		getUsersSimplifiedInfoFn = func(*gorm.DB, []int64, bool) (map[int64]*api.SimplifiedUserInfo, error) {
			return map[int64]*api.SimplifiedUserInfo{
				1: nil,
				2: {
					DisplayName: "",
					Username:    "user2",
				},
				3: {
					DisplayName: "display3",
					Username:    "user3",
				},
				4: {
					DisplayName: "",
					Username:    "",
				},
			}, nil
		}

		result, err := client.GetUserDisplayNameMap([]int64{1, 2, 2, 3, 4, 0})
		require.NoError(t, err)
		require.Equal(t, map[int64]string{
			2: "user2",
			3: "display3",
		}, result)
	})

	t.Run("empty result", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		getUsersSimplifiedInfoFn = func(*gorm.DB, []int64, bool) (map[int64]*api.SimplifiedUserInfo, error) {
			return map[int64]*api.SimplifiedUserInfo{}, nil
		}

		result, err := client.GetUserDisplayNameMap([]int64{1, 1})
		require.NoError(t, err)
		require.Nil(t, result)
	})

	t.Run("filtered result empty", func(t *testing.T) {
		restore := resetIAMStubs()
		defer restore()

		getUsersSimplifiedInfoFn = func(*gorm.DB, []int64, bool) (map[int64]*api.SimplifiedUserInfo, error) {
			return map[int64]*api.SimplifiedUserInfo{
				2: {DisplayName: "", Username: ""},
			}, nil
		}

		result, err := client.GetUserDisplayNameMap([]int64{2})
		require.NoError(t, err)
		require.Nil(t, result)
	})
}

func TestCollectUniqueOrgUnits(t *testing.T) {
	orgID := types.MustParseUUID("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	projID := types.MustParseUUID("cccccccc-cccc-cccc-cccc-cccccccccccc")
	queueID := types.MustParseUUID("dddddddd-dddd-dddd-dddd-dddddddddddd")

	cases := []struct {
		name string
		in   []*projectapi.OrgUnit
		out  []*projectapi.OrgUnit
	}{
		{
			name: "filters invalid",
			in: []*projectapi.OrgUnit{
				nil,
				{Type: types.QueueLevel, ID: queueID},
				{Type: types.OrganizationLevel, ID: types.UUID{}},
				{Type: types.OrganizationLevel, ID: orgID},
				{Type: types.OrganizationLevel, ID: orgID},
				{Type: types.ProjectLevel, ID: projID},
			},
			out: []*projectapi.OrgUnit{
				{Type: types.OrganizationLevel, ID: orgID},
				{Type: types.ProjectLevel, ID: projID},
			},
		},
		{
			name: "all filtered",
			in: []*projectapi.OrgUnit{
				nil,
				{Type: types.QueueLevel, ID: queueID},
			},
			out: nil,
		},
		{
			name: "empty",
			in:   nil,
			out:  nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := collectUniqueOrgUnits(tc.in)
			require.Equal(t, tc.out, result)
		})
	}
}

func TestDeduplicateInt64(t *testing.T) {
	cases := []struct {
		name string
		in   []int64
		out  []int64
	}{
		{
			name: "dedupe and skip zero",
			in:   []int64{0, 1, 2, 2, 3, 1},
			out:  []int64{1, 2, 3},
		},
		{
			name: "empty",
			in:   nil,
			out:  nil,
		},
		{
			name: "all zero",
			in:   []int64{0, 0},
			out:  nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := deduplicateInt64(tc.in)
			require.Equal(t, tc.out, result)
		})
	}
}
