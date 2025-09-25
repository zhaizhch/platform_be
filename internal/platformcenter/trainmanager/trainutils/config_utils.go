// Package trainutils provides utility functions for the train manager service.
// This package contains various helper functions that are used across the train manager service
// to support common operations such as configuration retrieval, string manipulation, and other
// utility operations that don't fit into specific business logic categories.
package trainutils

import (
	"gitlab.bjuci.io/platform-be/internal/common/config"
)

// GetTrainConfig 获取训练服务相关配置
func GetTrainConfig() *config.TrainConfig {
	return &config.GetConfig().Train
}
