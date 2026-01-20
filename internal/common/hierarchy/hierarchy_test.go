package hierarchy

import (
	"path/filepath"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"github.com/stretchr/testify/suite"
)

type HierarchySuite struct {
	*types.DatabaseSuite
}

func TestHierarchySuite(t *testing.T) {
	s := &HierarchySuite{
		DatabaseSuite: types.NewDatabaseSuite(),
	}
	suite.Run(t, s)
}

func (suite *HierarchySuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
}

func (suite *HierarchySuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *HierarchySuite) TestGenerateDirectoryPath() {
	orgID := types.NewUUID().String()
	projectID := types.NewUUID().String()
	userID := int64(1001)

	// 开发目录
	path := GenerateDirectoryPath(api.StorageQuotaTypeDevelopment, orgID, projectID, userID)
	expected := filepath.Join(string(filepath.Separator), orgID, projectID, "1001")
	suite.Equal(expected, path)

	// 开发共享目录
	path = GenerateDirectoryPath(api.StorageQuotaTypeDevelopmentShare, orgID, projectID, userID)
	expected = filepath.Join(string(filepath.Separator), orgID, projectID, "1001", PUBLIC)
	suite.Equal(expected, path)

	// 只传org
	path = GenerateDirectoryPath(api.StorageQuotaTypeDevelopment, orgID, "", 0)
	expected = filepath.Join(string(filepath.Separator), orgID)
	suite.Equal(expected, path)

	// 非法类型
	path = GenerateDirectoryPath(api.StorageQuotaTypeAsset, orgID, projectID, userID)
	suite.Equal("", path)
}

func (suite *HierarchySuite) TestGenerateContainerPath() {
	jobID := "test-job-id"

	// 平台共享目录
	path := GenerateContainerPath(PlatformShare, "alice", jobID)
	expected := filepath.Join(string(filepath.Separator), WORKSPACE, SHARE, types.PlatformLevel)
	suite.Equal(expected, path)

	// 组织共享目录
	path = GenerateContainerPath(OrganizationShare, "bob", jobID)
	expected = filepath.Join(string(filepath.Separator), WORKSPACE, SHARE, types.OrganizationLevel)
	suite.Equal(expected, path)

	// 项目共享目录
	path = GenerateContainerPath(ProjectShare, "carol", jobID)
	expected = filepath.Join(string(filepath.Separator), WORKSPACE, SHARE, types.ProjectLevel)
	suite.Equal(expected, path)

	// 用户目录
	path = GenerateContainerPath(User, "dave", jobID)
	expected = filepath.Join(string(filepath.Separator), WORKSPACE, jobID)
	suite.Equal(expected, path)

	// 用户结果目录
	path = GenerateContainerPath(UserResult, "eve", jobID)
	expected = filepath.Join(string(filepath.Separator), WORKSPACE, jobID, JobResultPath)
	suite.Equal(expected, path)

	// 用户共享目录
	path = GenerateContainerPath(UserShare, "frank", jobID)
	expected = filepath.Join(string(filepath.Separator), WORKSPACE, "frank")
	suite.Equal(expected, path)

	// 未知类型
	path = GenerateContainerPath("unknown", "grace", jobID)
	suite.Equal("", path)
}
