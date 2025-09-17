// Package common defines common data types and structures used across the train manager service.
// This package contains shared types such as query parameters and other common data structures
// that are used by multiple components within the train manager service.package common
package common

// RetryMaxAttempts 最大重试次数
const RetryMaxAttempts = 3

// RetryInterval 重试时间间隔(毫秒)
const RetryInterval = 4000
