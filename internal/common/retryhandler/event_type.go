package retryhandler

// RetryType define
type RetryType = int32

const (
	// Undefined the default value
	Undefined RetryType = 0
	// TestRetryType for test
	TestRetryType = 1
	// StorageRetryType for storage
	StorageRetryType = 2
	// VolcanoQueueCreateRetryType for volcano queue
	VolcanoQueueCreateRetryType = 3
	// VolcanoQueueUpdateRetryType for volcano queue update
	VolcanoQueueUpdateRetryType = 4
	// DeleteComputingQuotaRetryType = 5
	DeleteComputingQuotaRetryType RetryType = 5
	// DeleteStorageQuotaRetryType = 6
	DeleteStorageQuotaRetryType RetryType = 6

	// PMDeleteOrgUnit = 10
	PMDeleteOrgUnit = 10
	// PMDeleteMemberInOrgUnit = 11
	PMDeleteMemberInOrgUnit = 11
	// ImageMQRetryType for image-related MQ notifications
	ImageMQRetryType = 12
)
