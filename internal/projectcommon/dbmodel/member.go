package dbmodel

import (
	"fmt"
	"time"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/api"

	"gorm.io/gorm"
)

func getAggStr(db *gorm.DB, colName string) string {
	aggStr := fmt.Sprintf("STRING_AGG(%s::text, ',')", colName)
	if db.Dialector.Name() == "sqlite" {
		aggStr = fmt.Sprintf("GROUP_CONCAT(%s, ',')", colName)
	}
	return aggStr
}

// common query param
type queryConfig struct {
	tableStruct interface{}
	tableName   string
	peerType    string
	parentField string
}

// queryUserLocatedEntities common query function used for querying user located organizations / projects / queues
// return values:
// - baseTx: the gorm.DB built with the query
// - total: total numbers
func (dbm *pmDBModel) queryUserLocatedEntities(
	userID int64,
	queryParam *api.UserInOrgUnitQuery,
	returnRoles bool,
	config queryConfig,
) (baseTx *gorm.DB, total int64, err error) {
	baseTx = dbm.db.Model(config.tableStruct)

	// when need do the query with roles or return roles, need to query with the relation and role tables
	if returnRoles || len(queryParam.UserAsRoles) > 0 {
		baseTx = baseTx.Joins("INNER JOIN user_peer_relations up ON up.peer_type=? AND up.peer_id = "+config.tableName+
			".id AND up.user_id = ? AND up.deleted_at IS NULL",
			config.peerType, userID)
		if !queryParam.OrgUnitID.IsEmpty() {
			baseTx = baseTx.Where("up.peer_id = ?", queryParam.OrgUnitID)
		}

		baseTx = baseTx.
			Joins(`INNER JOIN user_relation_roles ur ON ur.user_peer_relation_id = up.id AND ur.deleted_at IS NULL`)
		if len(queryParam.UserAsRoles) > 0 {
			baseTx = baseTx.Where("ur.role_id IN (?)", queryParam.UserAsRoles)
		}
	} else {
		baseTx = baseTx.Joins("INNER JOIN user_peer_relations up ON up.peer_id = "+config.tableName+
			".id AND up.user_id = ? AND up.peer_type = ? AND up.deleted_at IS NULL",
			userID, config.peerType)
		if !queryParam.OrgUnitID.IsEmpty() {
			baseTx = baseTx.Where("up.peer_id = ?", queryParam.OrgUnitID)
		}
	}

	if len(queryParam.Parents) > 0 {
		baseTx = baseTx.Where(fmt.Sprintf("%s IN (?)", config.parentField), queryParam.Parents)
	}

	countTx := baseTx
	if !returnRoles {
		countTx = countTx.Distinct(config.tableName + ".id")
	}

	err = countTx.Count(&total).Error
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return baseTx, 0, nil
	}

	return baseTx, total, nil
}

func scanAndConvertEntities[Raw any, Target any](
	db *gorm.DB,
	tx *gorm.DB,
	returnRoles bool,
	tableName string,
	convertFunc func(*Raw) *Target,
) ([]*Target, error) {
	var rawResults []*Raw
	var err error

	if returnRoles {
		aggStr := getAggStr(db, "ur.role_id")
		err = tx.Select(tableName + ".*, " + aggStr + " AS role_ids_str").
			Group(tableName + ".id").
			Scan(&rawResults).Error
	} else {
		// when not return roles, only need return one record for one located org-unit
		err = tx.Select(tableName + ".*").
			Group(tableName + ".id").
			Scan(&rawResults).Error
	}

	if err != nil {
		return nil, err
	}

	results := make([]*Target, len(rawResults))
	for i, raw := range rawResults {
		results[i] = convertFunc(raw)
	}

	return results, nil
}

type userOrganizationRaw struct {
	api.Organization
	RoleIDsStr string `gorm:"column:role_ids_str"`
}

// GetUserLocatedOrganizations query user located organizations
//   - userAsRoles filter the organizations that the user has any of the specified roles in it
func (dbm *pmDBModel) GetUserLocatedOrganizations(
	userID int64,
	queryParam *api.UserInOrgUnitQuery,
	returnRoles bool,
) ([]*api.UserOrganization, int64, error) {
	config := queryConfig{
		tableStruct: &api.Organization{},
		tableName:   "organizations",
		peerType:    "organization",
	}

	tx, total, err := dbm.queryUserLocatedEntities(userID, queryParam, returnRoles, config)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}

	paging := queryParam.Paging
	if paging.PageSize >= 0 && paging.Page >= 0 {
		tx = tx.Offset(paging.Offset()).Limit(paging.LimitOrDefault(20))
	}
	tx = tx.Order("organizations." + getOrderSort(paging))

	// query and convert to api.UserOrganization
	userOrganizations, err := scanAndConvertEntities(
		dbm.db,
		tx,
		returnRoles,
		"organizations",
		func(raw *userOrganizationRaw) *api.UserOrganization {
			return &api.UserOrganization{
				Organization: raw.Organization,
				RoleIDs:      util.ConvertIntStringToSlice(raw.RoleIDsStr),
			}
		},
	)
	if err != nil {
		return nil, 0, err
	}

	return userOrganizations, total, nil
}

type userProjectRaw struct {
	api.Project
	RoleIDsStr string `gorm:"column:role_ids_str"`
}

// GetUserLocatedProjects query user located projects
func (dbm *pmDBModel) GetUserLocatedProjects(
	userID int64,
	queryParam *api.UserInOrgUnitQuery,
	returnRoles bool,
) ([]*api.UserProject, error) {
	// query projects where user locates
	// filter projects that user is with specified roles
	config := queryConfig{
		tableStruct: &api.Project{},
		tableName:   "projects",
		peerType:    "project",
		parentField: "projects.organization_id",
	}
	tx, total, err := dbm.queryUserLocatedEntities(userID, queryParam, returnRoles, config)
	if err != nil {
		return nil, err
	}
	if total == 0 {
		return nil, nil
	}

	paging := queryParam.Paging
	if paging.PageSize >= 0 && paging.Page >= 0 {
		tx = tx.Offset(paging.Offset()).Limit(paging.LimitOrDefault(20))
	}
	tx = tx.Order("projects." + getOrderSort(paging))

	// query and convert to api.UserProject
	userProjects, err := scanAndConvertEntities(
		dbm.db,
		tx,
		returnRoles,
		"projects",
		func(raw *userProjectRaw) *api.UserProject {
			return &api.UserProject{
				Project: raw.Project,
				RoleIDs: util.ConvertIntStringToSlice(raw.RoleIDsStr),
			}
		},
	)
	if err != nil {
		return nil, err
	}

	return userProjects, nil
}

type userRecentJoinedProjectRow struct {
	api.Project
	JoinedAt time.Time `gorm:"column:joined_at"`
}

// GetUserRecentJoinedProjects lists projects the user is a member of, newest membership first.
// Uses only user_peer_relations INNER JOIN projects (no role table); joined_at is user_peer_relations.created_at.
func (dbm *pmDBModel) GetUserRecentJoinedProjects(
	userID int64,
	queryParam *api.UserRecentJoinedProjectsQuery,
) ([]*api.UserRecentJoinedProject, int64, error) {
	recentJoinedBase := func() *gorm.DB {
		return dbm.db.Table("user_peer_relations").
			Joins("INNER JOIN projects ON projects.id = user_peer_relations.peer_id AND projects.deleted_at IS NULL").
			Where("user_peer_relations.user_id = ?", userID).
			Where("user_peer_relations.peer_type = ?", types.ProjectLevel).
			Where("user_peer_relations.deleted_at IS NULL").
			Where("user_peer_relations.status = ?", apicommon.ACTIVE)
	}

	var total int64
	if err := recentJoinedBase().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}

	paging := queryParam.Paging
	tx := recentJoinedBase().
		Select("projects.*, user_peer_relations.created_at AS joined_at").
		Order("user_peer_relations.created_at DESC")
	if paging.PageSize >= 0 && paging.Page >= 0 {
		tx = tx.Offset(paging.Offset()).Limit(paging.LimitOrDefault(20))
	}

	var rows []*userRecentJoinedProjectRow
	if err := tx.Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		return nil, total, nil
	}

	out := make([]*api.UserRecentJoinedProject, len(rows))
	for i, r := range rows {
		out[i] = &api.UserRecentJoinedProject{
			UserProject: api.UserProject{
				Project: r.Project,
			},
			JoinedAt: r.JoinedAt,
		}
	}
	return out, total, nil
}

type userQueueRaw struct {
	api.Queue
	RoleIDsStr string `gorm:"column:role_ids_str"`
}

// GetUserLocatedQueues query user located queues
func (dbm *pmDBModel) GetUserLocatedQueues(
	userID int64,
	queryParam *api.UserInOrgUnitQuery,
	returnRoles bool,
) ([]*api.UserQueue, int64, error) {
	config := queryConfig{
		tableStruct: &api.Queue{},
		tableName:   "queues",
		peerType:    "queue",
		parentField: "queues.project_id",
	}
	tx, total, err := dbm.queryUserLocatedEntities(userID, queryParam, returnRoles, config)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}

	paging := queryParam.Paging
	if paging.PageSize >= 0 && paging.Page >= 0 {
		tx = tx.Offset(paging.Offset()).Limit(paging.LimitOrDefault(20))
	}
	tx = tx.Order("queues." + getOrderSort(paging))

	// query and convert to api.UserQueue
	userQueues, err := scanAndConvertEntities(
		dbm.db,
		tx,
		returnRoles,
		"queues",
		func(raw *userQueueRaw) *api.UserQueue {
			return &api.UserQueue{
				Queue:   raw.Queue,
				RoleIDs: util.ConvertIntStringToSlice(raw.RoleIDsStr),
			}
		},
	)
	if err != nil {
		return nil, 0, err
	}

	return userQueues, total, nil
}

// GetMemberList get the members of specific organization / project / queue
// input params:
//   - orgUnitType: "organization" / "project" / "queue"
func (dbm *pmDBModel) GetMemberList(orgUnitType string, orgUnitID types.UUID, queryParams *api.MemberQuery) (
	[]*api.MemberInfo,
	int64,
	error,
) {
	tx := dbm.db.Model(&api.UserPeerRelation{})

	aggFunc := "STRING_AGG(ur.role_id::text, ',')"
	if dbm.db.Dialector.Name() == "sqlite" {
		aggFunc = "GROUP_CONCAT(ur.role_id, ',')"
	}

	tx = tx.Select(`
		users.id, 
		users.username, 
		users.display_name, 
		users.email,
		user_peer_relations.status,`+
		aggFunc+` AS role_ids_str`).
		Joins(`LEFT JOIN user_relation_roles ur ON ur.user_peer_relation_id = user_peer_relations.id AND ur.deleted_at IS NULL`).
		Joins(`LEFT JOIN users on users.id = user_peer_relations.user_id AND users.deleted_at IS NULL`).
		Group("users.id, user_peer_relations.status").
		Where("user_peer_relations.peer_type = ? AND user_peer_relations.peer_id = ?", orgUnitType, orgUnitID)

	if queryParams.UserName != "" {
		likeStr := fmt.Sprintf("%%%s%%", util.EscapeLikePattern(queryParams.UserName))
		tx = tx.Where("users.username LIKE ? OR display_name LIKE ?", likeStr, likeStr)
	}

	if queryParams.UserID > 0 {
		tx = tx.Where("user_peer_relations.user_id = ?", queryParams.UserID)
	}

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}

	paging := queryParams.Paging
	if paging.PageSize >= 0 && paging.Page >= 0 {
		tx = tx.Offset(paging.Offset()).Limit(paging.LimitOrDefault(20))
	}

	tx = tx.
		Group("user_peer_relations." + paging.SortOrDefault("created_at")).
		Order("user_peer_relations." + getOrderSort(paging))

	// scan to MemberInfoRaw firstly which will store multiple role ids as string in format roleID,roleID
	var membersRaw []*api.MemberInfoRaw
	if err := tx.Scan(&membersRaw).Error; err != nil {
		return nil, 0, err
	}
	members := make([]*api.MemberInfo, len(membersRaw))
	for i, raw := range membersRaw {
		members[i] = convertMemberRaw(raw)
	}

	return members, total, nil
}

// GetMemberRelation get member relation with specific organization / project / queue
// input params:
//   - orgUnitType: "organization" / "project" / "queue"
func (dbm *pmDBModel) GetMemberRelation(orgUnitType string, orgUnitID types.UUID, userID int64) (
	[]*api.UserPeerRelation,
	error,
) {
	tx := dbm.db.Model(&api.UserPeerRelation{})

	tx = tx.Select(`*`).
		Where("user_peer_relations.peer_type = ? AND user_peer_relations.peer_id = ?", orgUnitType, orgUnitID)

	if userID > 0 {
		tx = tx.Where("user_peer_relations.user_id = ?", userID)
	}

	var userRelation []*api.UserPeerRelation
	if err := tx.Scan(&userRelation).Error; err != nil {
		return nil, err
	}

	return userRelation, nil
}

// GetMemberRelations get member relations based on the relation's status / keep storage status/ deleted or not
func (dbm *pmDBModel) GetMemberRelations(queryParams *api.QueryMemberRelationParam) (
	[]*api.UserPeerRelation,
	int64,
	error,
) {
	tx := dbm.db.Model(&api.UserPeerRelation{}).Select(`*`)

	if queryParams.Status != "" {
		tx = tx.Where("status = ?", queryParams.Status)
	}
	if queryParams.KeepStorageOnDelete {
		tx = tx.Where("keep_storage_on_delete = ?", queryParams.KeepStorageOnDelete)
	}
	if len(queryParams.UserIDs) > 0 {
		tx = tx.Where("user_id IN (?)", queryParams.UserIDs)
	}
	if len(queryParams.PeerIDs) > 0 {
		tx = tx.Where("peer_id IN (?)", queryParams.PeerIDs)
	}
	if queryParams.MemberDeleted {
		tx = tx.Unscoped().Where("deleted_at IS NOT NULL")
	}

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}

	paging := queryParams.Paging
	if paging.PageSize >= 0 && paging.Page >= 0 {
		tx = tx.Offset(paging.Offset()).Limit(paging.LimitOrDefault(20))
	}
	if queryParams.MemberDeleted {
		// when querying deleted items, sort by deleted time by default
		tx = tx.Order(paging.SortOrDefault("deleted_at") + " " + paging.OrderOrDefault("desc"))
	} else {
		tx = tx.Order(getOrderSort(paging))
	}

	var userRelation []*api.UserPeerRelation
	if err := tx.Scan(&userRelation).Error; err != nil {
		return nil, 0, err
	}

	return userRelation, total, nil
}
