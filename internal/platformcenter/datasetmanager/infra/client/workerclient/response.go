package workerclient

// FileType represents kind of a file system object
type FileType string

const (
	// FileTypeFile represents a regular file
	FileTypeFile FileType = "file"
	// FileTypeDirectory represents a directory
	FileTypeDirectory FileType = "directory"
)

// CompleteUploadResponse 完成上传的响应结构
type CompleteUploadResponse struct {
	Status      string `json:"status"`
	FileCount   int64  `json:"file_count"`
	TotalSize   int64  `json:"total_size"`
	StoragePath string `json:"storage_path"` // 最终存储路径
	SoftLink    string `json:"soft_link"`    // 文件软连接
}

// UploadFilesResult 文件上传结果
type UploadFilesResult struct {
	Status       string        `json:"status"`        // 上传状态：success/partial_success/failed
	Summary      UploadSummary `json:"summary"`       // 上传统计信息
	SuccessFiles FileList      `json:"success_files"` // 上传成功的文件列表
	FailedFiles  []InvalidFile `json:"failed_files"`  // 上传失败的文件列表
	StoragePath  string        `json:"storage_path"`  // 临时存储路径
}

// UploadSummary 上传统计信息
type UploadSummary struct {
	Total     int   `json:"total"`      // 总文件数
	Success   int   `json:"success"`    // 成功文件数
	Failed    int   `json:"failed"`     // 失败文件数
	TotalSize int64 `json:"total_size"` // 总文件大小
}

// FileList 文件列表类型（JSON数组）
// @name FileList
type FileList []*FileInfo

// FileInfo 定义文件元数据
// @name FileInfo
type FileInfo struct {
	// 文件名
	Name string `json:"name"        binding:"required" example:"example.json"`
	// 文件类型（文件或目录）
	Type FileType `json:"type"        binding:"required" example:"file"`
	// 文件大小（字节）
	Size int64 `json:"size"        binding:"required" example:"1024"`
	// 文件创建时间
	CreatedAt string `json:"created_at"  binding:"required" example:"2023-07-01T12:34:56Z"`
	// 文件更新时间
	ModifiedAt string `json:"modified_at" binding:"required" example:"2023-07-01T12:34:56Z"`
}

// InvalidFile 无效文件信息
type InvalidFile struct {
	Name  string `json:"name"`  // 文件名
	Error string `json:"error"` // 错误信息
}

// DirectorySizeResponse 目录大小统计响应
type DirectorySizeResponse struct {
	Status    string `json:"status"`     // 状态：success/failed
	TotalSize int64  `json:"total_size"` // 总大小(bytes)
	FileCount int64  `json:"file_count"` // 文件数量
}

// SaveAsDataResponse 另存为数据复制响应
type SaveAsDataResponse struct {
	Status      string `json:"status"`       // 状态：success/failed
	TotalSize   int64  `json:"total_size"`   // 总大小(bytes)
	FileCount   int64  `json:"file_count"`   // 文件数量
	StoragePath string `json:"storage_path"` // 目标存储路径
}

// ListFilesResponse represents the response structure for listing files in a dataset version
type ListFilesResponse struct {
	Files     FileList `json:"files"`
	Total     int      `json:"file_count"`
	TotalSize int64    `json:"total_size"`
	Status    string   `json:"status"`
}

// DirectorySizeResult 获取指定目录大小
type DirectorySizeResult struct {
	FileCount int64    `json:"file_count"`
	TotalSize int64    `json:"total_size"`
	Files     FileList `json:"files"` // 文件列表
}

// CreateDirectoryResult 创建目录结果
type CreateDirectoryResult struct {
	StoragePath  string `json:"source_path"`
	SoftLinkPath string `json:"soft_link_path"`
}

// DeleteSummary 删除统计信息
type DeleteSummary struct {
	Total   string `json:"total"`   // 总文件数
	Success string `json:"success"` // 成功文件数
	Failed  string `json:"failed"`  // 失败文件数
}

// DeleteCurrentStats 删除当前统计
type DeleteCurrentStats struct {
	FileCount int64 `json:"file_count"` // 文件数量
	TotalSize int64 `json:"total_size"` // 总文件大小
}

// DeleteFailedFile 删除失败的文件信息
type DeleteFailedFile struct {
	Name  string `json:"name"`  // 文件名
	Error string `json:"error"` // 错误信息
}

// DeleteFilesResult 删除文件结果
type DeleteFilesResult struct {
	Status       string             `json:"status"`        // 删除状态：success/partial_success/failed
	Summary      DeleteSummary      `json:"summary"`       // 删除统计信息
	CurrentStats DeleteCurrentStats `json:"current_stats"` // 当前统计信息
	Failures     []DeleteFailedFile `json:"failures"`      // 删除失败的文件列表
}

// WorkerErrorResponse represents the error response structure from worker service
type WorkerErrorResponse struct {
	Detail struct {
		Message   string `json:"message"`
		ErrorCode string `json:"error_code"`
	} `json:"detail"`
}
