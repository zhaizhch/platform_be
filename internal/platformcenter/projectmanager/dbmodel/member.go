package dbmodel

import "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

// GetUserLocatedOrgUnits query user located organizations and projects
func (dbm *pmDBModel) GetUserLocatedOrgUnits(userId int64) ([]*api.Organization, []*api.Project, error) {
	tx := dbm.db.Model(&api.Organization{})

	//query organizations where user locates
	var organizations []*api.Organization
	err := tx.Select(`id, name`).
		Where("id IN (SELECT DISTINCT peer_id FROM user_peer_relations as r WHERE r.user_id = ? AND r.peer_type = 'organization' AND r.deleted_at IS NULL)", userId).
		Scan(&organizations).Error
	if err != nil {
		return nil, nil, err
	}

	//query projects where user locates
	tx = dbm.db.Table("projects")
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
