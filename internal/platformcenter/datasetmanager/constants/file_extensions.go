// Package constants provides constant values used throughout the dataset manager.
package constants

// AllowedExtensions defines allowed file extensions for different dataset categories

// LLMFTExtensions are allowed file extensions for LLM fine-tuning datasets
var LLMFTExtensions = []string{"json", "csv", "jsonl", "parquet"}

// PreTrainingExtensions are allowed file extensions for pre-training datasets
var PreTrainingExtensions = []string{"txt"}

// GeneralExtensions are allowed file extensions for general/other dataset formats
var GeneralExtensions = []string{
	// Archives
	"zip", "tar", "gz", "gzip", "bz2", "xz", "7z", "rar", "tgz", "tar.gz", "tar.bz2", "tar.xz",
	// Documents
	"pdf", "docx", "doc", "pptx", "ppt", "xlsx", "xls",
	// Raster Images
	"jpg", "jpeg", "png", "gif", "bmp", "tiff", "tif", "webp", "heic", "heif",
	// Vector Images
	"svg", "eps", "ai", "psd",
}

// ModelDisallowedExtensions are disallowed file extensions for model imports (executable files)
var ModelDisallowedExtensions = []string{"exe", "bat", "sh", "py"}
