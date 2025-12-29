package manager

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"go.uber.org/zap"
)

const (
	// JobsDeleted jobs deleted flag
	JobsDeleted = 0x1
	// DatasetsDeleted datasets deleted flag
	DatasetsDeleted = 0x2
	// ModelsDeleted models deleted flag
	ModelsDeleted = 0x4
	// ImagesDeleted images deleted flag
	ImagesDeleted = 0x8
	// InferSvcDeleted infer-service deleted flag
	InferSvcDeleted = 0x10
	// QuotaDeleted quota deleted flag
	QuotaDeleted = 0x20
)

var allAssetsDeletedFlag = DatasetsDeleted | ModelsDeleted | ImagesDeleted | InferSvcDeleted

type deleteOperation struct {
	operation  string
	flag       int
	deleteFunc func(manager *PMCManager, request *common.DeleteWithScopeRequest) error
}

var deleteAssetsAPIs = []deleteOperation{
	{
		operation:  "delete datasets",
		flag:       DatasetsDeleted,
		deleteFunc: DelScopedDatasetsInOrgUnit,
	},
	{
		operation:  "delete images",
		flag:       ImagesDeleted,
		deleteFunc: DelScopedImagesInOrgUnit,
	},
	{
		operation:  "delete models",
		flag:       ModelsDeleted,
		deleteFunc: DelScopedModelsInOrgUnit,
	},
	{
		operation:  "delete infer services",
		flag:       InferSvcDeleted,
		deleteFunc: DelScopedInfSvcInOrgUnit,
	},
}

// scopedDelWithRetry struct for under deleting item, including under deleting org-unit items and
// under deleting member items
type scopedDelWithRetry struct {
	orgUnitType string
	orgUnitID   types.UUID
	userID      int64
	keepStorage bool

	config       *retryhandler.Config
	deletedFlags int
	// requestSent mark if the request has been successfully sent to other modules
	requestSent bool
	// retryStoped mark if the request has been deleted from the retry handler to stop retry
	retryStoped bool
}

// SafeDeletingHandler handler for org-units deleting and members remove
type SafeDeletingHandler struct {
	manager            *PMCManager
	mu                 sync.RWMutex
	orgUnitsInDeleting map[types.UUID]*scopedDelWithRetry
	// the membersInDeleting stores the members under-deleting
	// the map's key is in "uuid_userid" format
	membersInDeleting map[string]*scopedDelWithRetry

	fakeClients bool
}

// NewSafeDeletingHandler new a handler
func NewSafeDeletingHandler(manager *PMCManager) *SafeDeletingHandler {
	return &SafeDeletingHandler{
		manager:            manager,
		orgUnitsInDeleting: make(map[types.UUID]*scopedDelWithRetry),
		membersInDeleting:  make(map[string]*scopedDelWithRetry),
	}
}

func (s *SafeDeletingHandler) setFakeClients() {
	s.fakeClients = true
}

// AddOrgUnitDelItem add one org-unit item to do async deleting
func (s *SafeDeletingHandler) AddOrgUnitDelItem(
	orgUnitType string,
	orgUnitID types.UUID,
	keepStorage bool,
) {
	orgUnitItem := &scopedDelWithRetry{
		orgUnitType: orgUnitType,
		orgUnitID:   orgUnitID,
		keepStorage: keepStorage,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.orgUnitsInDeleting[orgUnitID] = orgUnitItem
}

// addDelItemWithoutLock only used during the recovery stage, add one item to do async deleting once the handler is up
func (s *SafeDeletingHandler) addDelItemWithoutLock(
	orgUnitType string,
	orgUnitID types.UUID,
	keepStorage bool,
	userID int64,
) {
	deleteItem := &scopedDelWithRetry{
		orgUnitType: orgUnitType,
		orgUnitID:   orgUnitID,
		keepStorage: keepStorage,
	}

	if userID > 0 {
		deleteItem.userID = userID
		s.membersInDeleting[orgUnitID.String()+"_"+strconv.FormatInt(userID, 10)] = deleteItem
	} else {
		s.orgUnitsInDeleting[orgUnitID] = deleteItem
	}
}

// RemoveOrgUnitDelItem remove the item from the under deleting org-units list
func (s *SafeDeletingHandler) RemoveOrgUnitDelItem(orgUnitIDs []types.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range orgUnitIDs {
		delete(s.orgUnitsInDeleting, id)
	}
}

// AddOrgMemberDelItem add one member item to do async deleting
func (s *SafeDeletingHandler) AddOrgMemberDelItem(
	orgUnitType string,
	orgUnitID types.UUID,
	userID int64,
	keepStorage bool,
) {
	memberDeletingItem := &scopedDelWithRetry{
		orgUnitType: orgUnitType,
		orgUnitID:   orgUnitID,
		userID:      userID,
		keepStorage: keepStorage,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.membersInDeleting[orgUnitID.String()+"_"+strconv.FormatInt(userID, 10)] = memberDeletingItem
}

// RemoveMemberDelItem remove the item from the under deleting members list
func (s *SafeDeletingHandler) RemoveMemberDelItem(keys []string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// remove the member item from the list
	for _, key := range keys {
		delete(s.membersInDeleting, key)
	}
}

// deleteSingleOrgUnit delete a single org-unit which will call the different modules to delete the assets,
// jobs and quota, via the retry handler
func (s *SafeDeletingHandler) deleteSingleOrgUnit(orgUnitID types.UUID) {
	orgUnitDeleting := s.orgUnitsInDeleting[orgUnitID]

	// check if the org-unit still exists, it may have been deleted together when its ancestor is deleted
	orgUnit := getOrgUnit(orgUnitDeleting)
	if !s.isOrgExist(orgUnit) {
		return
	}

	traceInfo := &trace.TraceInfo{
		ID: "deleteSingleOrgUnit-" + orgUnit.Type + "-" + orgUnitID.String() + "-" + time.Now().String(),
	}
	logger := zap.S().With(zap.String("trace_id", traceInfo.ID))
	logger.Debugf("start to delete orgunit %s %v", orgUnit.Type, orgUnit.ID)

	if s.fakeClients {
		if orgUnitDeleting.orgUnitType == types.QueueLevel {
			orgUnitDeleting.deletedFlags = JobsDeleted | QuotaDeleted
		} else {
			orgUnitDeleting.deletedFlags = allAssetsDeletedFlag | JobsDeleted | QuotaDeleted
		}
		orgUnitDeleting.requestSent = true
		orgUnitDeleting.retryStoped = true
		return
	}

	deleteReq := &common.DeleteWithScopeRequest{
		Header:    s.manager.buildHeaderWithServiceToken(traceInfo),
		ScopeType: GetPbScopeType(types.GetScopeTypeFromString(orgUnit.Type)),
		ScopeId:   orgUnit.ID.String(),
	}
	c := retryhandler.Apply(func() error {
		allSucceed := true
		if orgUnitDeleting.deletedFlags&JobsDeleted == 0 {
			// delete job requests are not handled by JM successfully yet
			err := s.manager.DelScopedJobs(deleteReq)
			if err != nil {
				logger.Errorf("failed to delete jobs of %s %v: %s",
					orgUnit.Type,
					orgUnit.ID,
					err.Error())
				allSucceed = false
			} else {
				// set the job deleted flag
				orgUnitDeleting.deletedFlags |= JobsDeleted
			}
		}

		if orgUnitDeleting.deletedFlags&QuotaDeleted == 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			err := s.manager.DelScopedQuotaOrgUnit(ctx, deleteReq, orgUnitDeleting.keepStorage == false, true)
			if err != nil {
				logger.Errorf("failed to delete quotas of %s %v: %s",
					orgUnit.Type,
					orgUnit.ID,
					err.Error())
				allSucceed = false
			} else {
				// set the quota deleted flag
				orgUnitDeleting.deletedFlags |= QuotaDeleted
			}
			cancel()
		}

		if orgUnit.Type != types.QueueLevel {
			allAssetDelSucceed := s.deleteScopedAssets(deleteReq, orgUnitDeleting, logger)
			if !allAssetDelSucceed {
				allSucceed = false
			}
		}
		if !allSucceed {
			return fmt.Errorf("failed to delete some or all jobs, quotas and assets of %s %v",
				orgUnit.Type, orgUnit.ID)
		}
		return nil
	},
		retryhandler.Key(orgUnit.ID.String()),
		retryhandler.Type(retryhandler.PMDeleteOrgUnit),
		retryhandler.Attempts(0),
	)
	retryhandler.AddReq(c)

	orgUnitDeleting.config = c
	orgUnitDeleting.requestSent = true
}

func (s *SafeDeletingHandler) deleteScopedAssets(
	deleteReq *common.DeleteWithScopeRequest,
	orgUnitDeleting *scopedDelWithRetry,
	logger *zap.SugaredLogger,
) bool {
	allSucceed := true
	deleteFlags := 0
	for _, deleteAPI := range deleteAssetsAPIs {
		logger.Debugf("deleteScopedAssets: start to delete %v", deleteAPI)
		if orgUnitDeleting.deletedFlags&deleteAPI.flag != 0 {
			// this kind of dataset has been handled successfully, do not need delete anymore
			continue
		}
		err := deleteAPI.deleteFunc(s.manager, deleteReq)
		if err != nil {
			logger.Errorf("failed to %s with orgUnit[%s: %v] IsRemoveMember %v, UserID %v: %s",
				deleteAPI.operation,
				deleteReq.GetScopeType(),
				deleteReq.GetScopeId(),
				deleteReq.IsRemoveMember,
				deleteReq.UserId,
				err.Error())
			allSucceed = false
		} else {
			deleteFlags |= deleteAPI.flag
			logger.Debugf("deleteScopedAssets: set deleteFlags to %v", deleteFlags)
		}
	}

	s.mu.Lock()
	orgUnitDeleting.deletedFlags |= deleteFlags
	s.mu.Unlock()
	logger.Debugf("delete item flags updated: %v", orgUnitDeleting)

	return allSucceed
}

// deleteSingleMember delete a single member from an org-unit which includes call the different modules to
// delete the assets and jobs of the user in this org-unit
func (s *SafeDeletingHandler) deleteSingleMember(id string) {
	memberDeletingItem := s.membersInDeleting[id]
	orgUnit := &internalapi.OrgUnit{
		Type: memberDeletingItem.orgUnitType,
		ID:   memberDeletingItem.orgUnitID,
	}
	userID := memberDeletingItem.userID

	// check if the user still exists in the org-unit, it may have been deleted together when its ancestor is deleted
	if !s.isUserExistInOrgUnit(orgUnit, userID) {
		return
	}

	traceInfo := &trace.TraceInfo{
		ID: "deleteSingleMember-" + orgUnit.Type + "-" + orgUnit.ID.String() + "-" + time.Now().String(),
	}
	logger := zap.S().With(zap.String("trace_id", traceInfo.ID))
	logger.Debugf("start to delete user %d from orgunit %s %v", userID, orgUnit.Type, orgUnit.ID)

	if s.fakeClients {
		if memberDeletingItem.orgUnitType == types.QueueLevel {
			memberDeletingItem.deletedFlags = JobsDeleted
		} else {
			memberDeletingItem.deletedFlags = allAssetsDeletedFlag | JobsDeleted | QuotaDeleted
		}

		memberDeletingItem.requestSent = true
		memberDeletingItem.retryStoped = true
		return
	}

	deleteMemReq := &common.DeleteWithScopeRequest{
		Header:         s.manager.buildHeaderWithServiceToken(traceInfo),
		ScopeType:      GetPbScopeType(types.GetScopeTypeFromString(orgUnit.Type)),
		ScopeId:        orgUnit.ID.String(),
		IsRemoveMember: true,
		UserId:         userID,
	}

	c := retryhandler.Apply(func() error {
		allSucceed := true
		if memberDeletingItem.deletedFlags&JobsDeleted == 0 {
			// delete job requests are not sent to JM successfully yet
			err := s.manager.DelScopedJobs(deleteMemReq)
			if err != nil {
				logger.Errorf("failed to delete jobs of user %d in %s %v: %s",
					userID,
					orgUnit.Type,
					orgUnit.ID,
					err.Error())
				allSucceed = false
			} else {
				memberDeletingItem.deletedFlags |= JobsDeleted
			}
		}

		if memberDeletingItem.orgUnitType == types.QueueLevel {
			if !allSucceed {
				return fmt.Errorf("failed to delete some or all jobs and assets of user %d in %s %v",
					userID, orgUnit.Type, orgUnit.ID)
			}
			return nil
		}

		allAssetDelSucceed := s.deleteScopedAssets(deleteMemReq, memberDeletingItem, logger)
		if !allAssetDelSucceed {
			allSucceed = false
		}

		if memberDeletingItem.deletedFlags&QuotaDeleted == 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			err := s.manager.DelScopedQuotaOrgUnit(ctx, deleteMemReq, memberDeletingItem.keepStorage == false, false)
			if err != nil {
				logger.Errorf("failed to delete storage quotas of user %d in %s %v: %s",
					userID,
					orgUnit.Type,
					orgUnit.ID,
					err.Error())
				allSucceed = false
			} else {
				// set the quota deleted flag
				memberDeletingItem.deletedFlags |= QuotaDeleted
			}
			cancel()
		}
		if !allSucceed {
			return fmt.Errorf("failed to delete some or all jobs and assets of user %d in %s %v",
				userID, orgUnit.Type, orgUnit.ID)
		}
		return nil
	},
		retryhandler.Key(orgUnit.ID.String()),
		retryhandler.Type(retryhandler.PMDeleteMemberInOrgUnit),
		retryhandler.Attempts(0),
	)
	retryhandler.AddReq(c)

	memberDeletingItem.config = c
	memberDeletingItem.requestSent = true
}

// processDeleting the process to pick items to delete
func (s *SafeDeletingHandler) processDeleting() {
	s.mu.RLock()
	orgUnitIDsToDelete, orgUnitIDsDeleteFinish := s.processDeletingOrgUnits()
	memberItemIDsToDelete, memberItemIDsDeleteFinish := s.processDeletingMembers()
	s.mu.RUnlock()

	s.RemoveOrgUnitDelItem(orgUnitIDsDeleteFinish)
	s.RemoveMemberDelItem(memberItemIDsDeleteFinish)

	for _, id := range orgUnitIDsToDelete {
		s.deleteSingleOrgUnit(id)
	}
	for _, key := range memberItemIDsToDelete {
		s.deleteSingleMember(key)
	}
}

// processDeletingOrgUnits loops the under deleting org-units and return two types of items:
// - the item IDs which haven't been sent to other modules
// - the item IDs which have been deleted from DB successfully
func (s *SafeDeletingHandler) processDeletingOrgUnits() ([]types.UUID, []types.UUID) {
	orgUnitIDsToDelete := make([]types.UUID, 0, len(s.orgUnitsInDeleting))
	orgUnitIDsDeleteFinish := make([]types.UUID, 0, len(s.orgUnitsInDeleting))

	for id, orgUnit := range s.orgUnitsInDeleting {
		if !orgUnit.requestSent {
			orgUnitIDsToDelete = append(orgUnitIDsToDelete, id)
		}

		allDeleted := false
		if orgUnit.orgUnitType == types.QueueLevel && orgUnit.deletedFlags == (JobsDeleted|QuotaDeleted) {
			allDeleted = true
		} else {
			allDeleted = orgUnit.deletedFlags == (allAssetsDeletedFlag | JobsDeleted | QuotaDeleted)
		}
		zap.S().Debugf("allDeleted %v, org %v", allDeleted, orgUnit)

		if allDeleted {
			if !orgUnit.retryStoped {
				retryhandler.RemoveReq(orgUnit.config)
				orgUnit.retryStoped = true
			}

			// update the orgUnit's status in DB
			err := s.manager.DelOrgUnitsFromDB(orgUnit.orgUnitType, orgUnit.orgUnitID)
			if err == nil {
				// remove the orgUnit from list
				orgUnitIDsDeleteFinish = append(orgUnitIDsDeleteFinish, id)
				zap.S().Debugf("orgunit with id %v is deleted from DB", id)
			}
		}
	}
	return orgUnitIDsToDelete, orgUnitIDsDeleteFinish
}

// processDeletingMembers loops the under deleting members and return two types of items:
// - the member item IDs which haven't been sent to other modules
// - the member item IDs which have been deleted from DB successfully
func (s *SafeDeletingHandler) processDeletingMembers() ([]string, []string) {
	memberItemIDsToDelete := make([]string, 0, len(s.membersInDeleting))
	memberItemIDsDeleteFinish := make([]string, 0, len(s.membersInDeleting))
	for id, memberDeletingItem := range s.membersInDeleting {
		if !memberDeletingItem.requestSent {
			memberItemIDsToDelete = append(memberItemIDsToDelete, id)
		}
		allDeleted := false
		if memberDeletingItem.orgUnitType == types.QueueLevel &&
			memberDeletingItem.deletedFlags == JobsDeleted {
			allDeleted = true
		} else {
			allDeleted = memberDeletingItem.deletedFlags == (allAssetsDeletedFlag | JobsDeleted | QuotaDeleted)
		}

		if allDeleted {
			// all assets, jobs and quotas have been deleted
			if !memberDeletingItem.retryStoped {
				retryhandler.RemoveReq(memberDeletingItem.config)
				memberDeletingItem.retryStoped = true
			}

			// delete the member from DB
			err := s.manager.DelOrgUnitMemberFromDB(
				memberDeletingItem.orgUnitType, memberDeletingItem.orgUnitID, memberDeletingItem.userID)
			if err == nil {
				memberItemIDsDeleteFinish = append(memberItemIDsDeleteFinish, id)
			}
		}
	}
	return memberItemIDsToDelete, memberItemIDsDeleteFinish
}

// Run the run function of handler
func (s *SafeDeletingHandler) Run(ctx context.Context) error {
	ticker := time.NewTicker(time.Millisecond * 100)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			s.processDeleting()
		}
	}
}

// buildHeaderWithServiceToken build a header with service token and trace id
func (m *PMCManager) buildHeaderWithServiceToken(traceInfo *trace.TraceInfo) *common.Header {
	header := &common.Header{}
	types.FillHeader(header)

	header.Context.InManagementMode = true
	header.Token = m.srvToken
	header.Trace.Id = traceInfo.ID

	return header
}

// GetActiveJobInOrgUnit query job manager to get the active jobs' count in the org-unit
func (m *PMCManager) GetActiveJobInOrgUnit(
	ctx context.Context,
	orgUnitType string,
	orgUnitID types.UUID,
) (int64, error) {
	var orgID *string
	var projID *string
	var queueID *string

	valueStr := orgUnitID.String()
	switch orgUnitType {
	case types.OrganizationLevel:
		orgID = &valueStr
	case types.ProjectLevel:
		projID = &valueStr
	case types.QueueLevel:
		queueID = &valueStr
	}
	traceInfo, _ := trace.GetTraceInfo(ctx)
	request := &pbjm.ListJobsRequest{
		Header: m.buildHeaderWithServiceToken(&traceInfo),
		Filters: &pbjm.JobFilters{
			ActiveOnly:     true,
			OrganizationId: orgID,
			ProjectId:      projID,
			QueueId:        queueID,
		},
		Paging: &common.PagingRequest{
			Page:     1,
			PageSize: 1,
		},
		ReturnTotal: true,
	}
	listJobResp, err := m.jmClient.ListJobs(ctx, request)
	if err != nil {
		return 0, err
	}
	return listJobResp.PagingInfo.Total, nil
}

// DelScopedJobs call job manager to delete all jobs in one org-unit
func (m *PMCManager) DelScopedJobs(
	deleteReq *common.DeleteWithScopeRequest,
) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5000*time.Millisecond)
	defer cancel()

	_, err := m.jmClient.DeleteWithScope(ctx, deleteReq)
	if err != nil {
		return err
	}
	return nil
}

// DelScopedModelsInOrgUnit call model manager to delete scoped models in one org-unit
func DelScopedModelsInOrgUnit(
	manager *PMCManager,
	deleteReq *common.DeleteWithScopeRequest,
) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5000*time.Millisecond)
	defer cancel()

	_, err := manager.modelClient.DeleteWithScope(ctx, deleteReq)
	if err != nil {
		return err
	}
	return nil
}

// DelScopedDatasetsInOrgUnit call dataset manager to delete all datasets in one org-unit
func DelScopedDatasetsInOrgUnit(
	manager *PMCManager,
	deleteReq *common.DeleteWithScopeRequest,
) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5000*time.Millisecond)
	defer cancel()

	_, err := manager.dataClient.DeleteScopedDataset(ctx, deleteReq)
	if err != nil {
		return err
	}
	return nil
}

// DelScopedImagesInOrgUnit call image manager to delete all images in one org-unit
func DelScopedImagesInOrgUnit(
	manager *PMCManager,
	deleteReq *common.DeleteWithScopeRequest,
) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5000*time.Millisecond)
	defer cancel()

	_, err := manager.imageClient.CleanupImages(ctx, deleteReq)
	if err != nil {
		return err
	}
	return nil
}

// DelScopedInfSvcInOrgUnit call inference server to delete all inference svc in one org-unit
func DelScopedInfSvcInOrgUnit(
	manager *PMCManager,
	deleteReq *common.DeleteWithScopeRequest,
) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := manager.inferClient.DeleteScopedInferenceService(ctx, deleteReq)
	if err != nil {
		return err
	}
	return nil
}

// DelScopedQuotaOrgUnit call QM to delete quota of org-unit or member
func (m *PMCManager) DelScopedQuotaOrgUnit(
	ctx context.Context,
	deleteReq *common.DeleteWithScopeRequest,
	delStorageQuota bool,
	delComputeQuota bool,
) error {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	var err error
	if deleteReq.IsRemoveMember {
		entityOrUserInfo := buildEntityUserInfoFromReq(deleteReq)
		_, err = m.qmcClient.DeleteQuota(ctx, &pbqm.DeleteQuotaRequest{
			Header:             deleteReq.Header,
			EntityOrUserInfo:   entityOrUserInfo,
			EntityType:         "user",
			DeleteStorageQuota: delStorageQuota == true,
		})
	} else {
		entityOrUserInfo := &pbqm.DeleteQuotaRequest_EntityId{
			EntityId: deleteReq.ScopeId,
		}
		scopeType := deleteReq.ScopeType.Number()
		convertedScopeType := types.ScopeType(scopeType)
		deleteQuotaReq := &pbqm.DeleteQuotaRequest{
			Header:               deleteReq.Header,
			EntityOrUserInfo:     entityOrUserInfo,
			EntityType:           convertedScopeType.String(),
			DeleteComputingQuota: delComputeQuota == true,
			DeleteStorageQuota:   delStorageQuota == true,
		}
		if deleteQuotaReq.EntityType == types.ProjectLevel {
			var parentOrgUnit *internalapi.OrgUnit
			parentOrgUnit, err = internalapi.GetParentOrgUnit(m.pmDBModel.GetDB(), &internalapi.OrgUnit{
				Type: types.ProjectLevel,
				ID:   types.MustParseUUID(deleteReq.ScopeId),
			}, true)
			if err != nil {
				return fmt.Errorf("failed to get parent of project %v: %w",
					deleteReq.ScopeId,
					err)
			}
			deleteQuotaReq.OrganizationId = parentOrgUnit.ID.String()
		}
		zap.S().Debugf("sent delete quota request %+v", deleteQuotaReq)
		_, err = m.qmcClient.DeleteQuota(ctx, deleteQuotaReq)
	}
	if err != nil {
		return fmt.Errorf("failed to delete quota with delete request %v: %w",
			deleteReq,
			err)
	}
	return nil
}

// DelOrgUnitsFromDB delete the org-unit related data from DB
func (m *PMCManager) DelOrgUnitsFromDB(
	orgUnitType string,
	orgUnitID types.UUID,
) error {
	var err error

	switch orgUnitType {
	case types.OrganizationLevel:
		err = m.pmcDBModel.DeleteOrganization(orgUnitID)
	case types.ProjectLevel:
		err = m.pmcDBModel.DeleteQueues(orgUnitID)
		if err != nil {
			zap.S().Error("failed to delete queues in project %v: %s", orgUnitID, err)
			return err
		}
		err = m.pmcDBModel.DeleteProject(orgUnitID)
	case types.QueueLevel:
		err = m.pmcDBModel.DeleteQueue(orgUnitID)
	}

	if err != nil {
		zap.S().Error("failed to delete %s %v: %s", orgUnitType, orgUnitID, err)
		return err
	}

	return nil
}

// DelOrgUnitMemberFromDB delete the org-unit's member related data from DB
func (m *PMCManager) DelOrgUnitMemberFromDB(
	orgUnitType string,
	orgUnitID types.UUID,
	userID int64,
) error {
	err := m.pmcDBModel.RemoveMembersInAllSubs(orgUnitType, orgUnitID, userID)
	if err != nil {
		zap.S().Errorf("failed to delete member %d from %s %v: %s",
			userID, orgUnitType, orgUnitID, err)
		return err
	}

	if orgUnitType == types.PlatformLevel {
		// delete the user from DB
		err = m.iamDBModel.DeleteUser(m.pmDBModel.GetDB(), userID)
		if err != nil {
			zap.S().Error("failed to delete user %d: %s",
				userID, err)
			return err
		}
	}

	return nil
}

func getOrgUnit(orgUnitDeleting *scopedDelWithRetry) *internalapi.OrgUnit {
	return &internalapi.OrgUnit{
		Type: orgUnitDeleting.orgUnitType,
		ID:   orgUnitDeleting.orgUnitID,
	}
}

func (s *SafeDeletingHandler) isOrgExist(orgUnit *internalapi.OrgUnit) bool {
	// check if the org-unit still exists, it may have been deleted together when its ancestor is deleted
	_, exist := s.orgUnitsInDeleting[orgUnit.ID]
	if !exist {
		return false
	}
	_, badIDs, _ := internalapi.GetOrgUnitsWithIDs(s.manager.pmDBModel.GetDB(), []*internalapi.OrgUnit{
		{
			Type: orgUnit.Type,
			ID:   orgUnit.ID,
		},
	}, false)
	if len(badIDs) > 0 && badIDs[0] == orgUnit.ID {
		// the org-unit has been deleted and remove it from list directly
		s.RemoveOrgUnitDelItem([]types.UUID{orgUnit.ID})
		return false
	}
	return true
}

func (s *SafeDeletingHandler) isUserExistInOrgUnit(orgUnit *internalapi.OrgUnit, userID int64) bool {
	// check if the user still exists in the org-unit, it may have been deleted together when
	// the org-unit is deleted or user is deleted
	key := orgUnit.ID.String() + "_" + strconv.FormatInt(userID, 10)
	_, exist := s.membersInDeleting[key]
	if !exist {
		return false
	}

	relations, err := s.manager.pmDBModel.GetMemberRelation(orgUnit.Type, orgUnit.ID, userID)
	if err != nil && len(relations) == 0 {
		// remove the member from the list directly as it already not exists
		s.RemoveMemberDelItem([]string{key})

		return false
	}
	return true
}

func buildEntityUserInfoFromReq(
	deleteReq *common.DeleteWithScopeRequest,
) *pbqm.DeleteQuotaRequest_UserInfo {
	scopeType := deleteReq.ScopeType.Number()
	convertedScopeType := types.ScopeType(scopeType)

	entityOrUserInfo := &pbqm.DeleteQuotaRequest_UserInfo{
		UserInfo: &pbqm.DeleteUserStorageInfo{
			UserId: deleteReq.UserId,
		},
	}
	if convertedScopeType.String() == types.ProjectLevel {
		entityOrUserInfo.UserInfo.ProjectId = deleteReq.ScopeId
	} else if convertedScopeType.String() == types.OrganizationLevel {
		entityOrUserInfo.UserInfo.OrganizationId = deleteReq.ScopeId
	}
	return entityOrUserInfo
}
