package dbmodel

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

// GetUserLocatedOrgUnits query user located organizations and projects
func (dbm *pmDBModel) GetUserLocatedOrgUnits(userId int64) ([]*api.Organization, []*api.Project, error) {
	tx := dbm.db.Model(&api.Organization{})

	// query organizations where user locates
	var organizations []*api.Organization
	err := tx.Select(`id, name`).
		Where("id IN (SELECT DISTINCT peer_id FROM user_peer_relations as r WHERE r.user_id = ? AND r.peer_type = 'organization' AND r.deleted_at IS NULL)", userId).
		Scan(&organizations).Error
	if err != nil {
		return nil, nil, err
	}

	// query projects where user locates
	tx = dbm.db.Model(&api.Project{})
	var projects []*api.Project
	err = tx.Select(`
		projects.id, 
		projects.name,
		projects.organization_id
		`).
		Where("projects.id IN ( SELECT DISTINCT peer_id FROM user_peer_relations as r WHERE r.user_id = ? AND  r.peer_type = 'project' AND r.deleted_at IS NULL)", userId).
		Scan(&projects).Error
	if err != nil {
		return nil, nil, err
	}

	return organizations, projects, nil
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
		tx = tx.Where("users.username LIKE ?", fmt.Sprintf("%%%s%%", queryParams.UserName))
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

	// scan to MemberInfoRaw firstly which will store multiple role ids as string in format roleID,roleID
	var userRelation []*api.UserPeerRelation
	if err := tx.Scan(&userRelation).Error; err != nil {
		return nil, err
	}
	if tx.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return userRelation, nil
}
