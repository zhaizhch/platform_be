// Package hierarchy provides the hierarchy for the storage.
package hierarchy

import (
	"path/filepath"
	"strconv"

	api2 "gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
)

// 构建公共路径涉及的常量
const (
	// PUBLIC represents the public directory name
	PUBLIC = "public"
	// SHARE represents the share directory name
	SHARE = "share"
	// WORKSPACE represents the workspace directory name
	WORKSPACE = "workspace"
	// DEVELOPMENT represents the development directory name
	DEVELOPMENT = "development"
)

// DirectoryType represents the type of directory in the storage hierarchy
type DirectoryType string

const (
	// PlatformShare represents platform shared directory
	PlatformShare DirectoryType = "platform_share" // 平台共享目录
	// OrganizationShare represents organization shared directory
	OrganizationShare DirectoryType = "organization_share" // 组织共享目录
	// ProjectShare represents project shared directory
	ProjectShare DirectoryType = "project_share" // 项目共享目录
	// User represents user directory
	User DirectoryType = "user" // 用户目录
	// UserResult represents user result directory
	UserResult DirectoryType = "user_result" // 用户结果目录
	// UserShare represents user shared directory
	UserShare DirectoryType = "user_share"
)

// JobVolumeNameConst 任务卷名称常量
const (
	// JobDatasetsPath 训练任务数据集挂载路径 容器内
	JobDatasetsPath = "datasets"

	// JobModelPath 训练任务模型挂载路径 容器内
	JobModelPath = "model"

	// JobResultPath 训练任务结果挂载路径 容器内
	JobResultPath = "result"
)

// GenerateDirectoryPath func
/*
/
sharefs-root/             //共享存储根目录
├─ development/           //开发存储根目录
│  ├─ public/             //平台共享目录
│  ├─ organization1/      //组织1的开发存储根目录，这里是org的uuid
│  │  ├─ public/          //组织1的共享目录
│  │  ├─ project1/        //项目1的开发存储根目录。这里是project的uuid
│  │  │  ├─ public/       //项目1的共享目录
│  │  │  ├─ user1/        //项目1下user1的目录。这里是用户的userID
│  │  │  ├─ user2/        //项目1下user2的目录
│  │  ├─ project2/        //项目2的目录
│  ├─ organization2/      //组织2的目录
├─ platform-assets        //用户自定义大小的资产
│  ├─ datasets            //数据集软链存储根目录，由具体业务模块负责存储目录结构
│  ├─ dataset_storage     //数据集实际存储根目录，由具体业务模块负责存储目录结构
│  ├─ models              //模型集软链接根目录
│  ├─ model_storage       //模型实际存储根目录
├─ temp-assets            //上传文件临时存放路径，对tmp-assets目录进行大小的enforce
│  ├─datasets             //数据库临时路径
*/
func GenerateDirectoryPath(directoryType api.StorageQuotaType, organizationID, projectID string, userID int64) string {
	// 收集非空ID
	parts := []string{string(filepath.Separator)}
	if organizationID != "" {
		parts = append(parts, organizationID)
	}
	if projectID != "" {
		parts = append(parts, projectID)
	}
	if userID != 0 {
		parts = append(parts, strconv.FormatInt(userID, 10))
	}

	// 根据目录类型处理路径
	switch directoryType {
	case api.StorageQuotaTypeDevelopmentShare:
		parts = append(parts, PUBLIC) // 添加share目录
		fallthrough                   // 继续执行development的逻辑
	case api.StorageQuotaTypeDevelopment:
		return filepath.Join(parts...) // 自动处理路径分隔符
	default:
		return "" // 无效类型返回空
	}
}

/*
GenerateContainerPath generates path hierarchy in container
/
workspace/
├─ share/                //开发存储共享根目录
│  ├─ project/          //开发存储项目共享目录
│  ├─ organization/     //开发存储组织共享目录
│  ├─ platform/         //开发存储平台共享目录
├─ username/            //个人项目共享目录
├─ jobID/				//开发路径
├─ jobID/result         //结果保存路径
├─ personal             // 个人专属文件夹
├─ datasets/            //数据集目录
├─ model/               //模型目录
*/
func GenerateContainerPath(directoryType DirectoryType, userName, jobID string) string {
	sep := string(filepath.Separator)
	switch directoryType {
	case PlatformShare:
		return filepath.Join(sep, WORKSPACE, SHARE, api2.PlatformLevel)
	case OrganizationShare:
		return filepath.Join(sep, WORKSPACE, SHARE, api2.OrganizationLevel)
	case ProjectShare:
		return filepath.Join(sep, WORKSPACE, SHARE, api2.ProjectLevel)
	case User:
		return filepath.Join(sep, WORKSPACE, jobID)
	case UserResult:
		return filepath.Join(sep, WORKSPACE, jobID, JobResultPath)
	case UserShare:
		return filepath.Join(sep, WORKSPACE, userName)
	}
	return ""
}
