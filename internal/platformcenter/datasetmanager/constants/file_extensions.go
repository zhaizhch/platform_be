// Package constants provides constant values used throughout the dataset manager.
package constants

// AllowedExtensions defines allowed file extensions for different dataset categories

// LLMFTExtensions are allowed file extensions for LLM fine-tuning datasets
var LLMFTExtensions = []string{"json", "csv", "jsonl", "parquet"}

// PreTrainingExtensions are allowed file extensions for pre-training datasets
var PreTrainingExtensions = []string{"txt"}

// GeneralExtensions are allowed file extensions for general/other dataset formats
var GeneralExtensions = []string{
	// Json
	"json", "jsonl", "parquet",
	// Text
	"txt", "csv", "pdf", "doc", "docx", "ppt", "pptx", "xls", "xlsx",
	// Raster Images
	"jpg", "jpeg", "png", "gif", "bmp", "tiff", "webp", "heic",
	// Audio
	"mp3", "mp4", "ogg", "m4a",
	// Archives
	"zip", "tar", "gz", "gzip", "tar.gz", "bz2", "xz", "7z", "rar",
	// Vector Images
	"svg", "eps", "ai", "psd",
}

// ModelDisallowedExtensions are disallowed file extensions for model imports (executable files)
var ModelDisallowedExtensions = []string{"exe", "bat", "sh", "py"}
