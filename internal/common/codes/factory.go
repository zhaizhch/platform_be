package codes

import (
	"net/http"
	"sync"

	"google.golang.org/grpc/codes"
)

// Factory 平台错误码工厂
var Factory = newFactory()

type codeFactory struct {
	lock     sync.RWMutex
	codes    map[string]ErrorCode // ErrorCode.code到ErrorCode的映射
	mappings map[string]int       // ErrorCode.code到HTTPCode的映射
}

// newFactory 创建codeFactory
func newFactory() *codeFactory {
	return &codeFactory{
		lock:     sync.RWMutex{},
		codes:    map[string]ErrorCode{},
		mappings: map[string]int{},
	}
}

// RegisterCode 注册ErrorCode
func (f *codeFactory) RegisterCode(code, reason string, rpcCode codes.Code, httpCode int) ErrorCode {
	errorCode := NewCode(code, reason, rpcCode)
	f.lock.Lock()
	defer f.lock.Unlock()
	f.codes[code] = errorCode
	f.mappings[code] = httpCode
	return errorCode
}

// GetHTTPCode 获取code对应的HTTPCode
func (f *codeFactory) GetHTTPCode(code string) int {
	f.lock.RLock()
	defer f.lock.RUnlock()
	if httpCode, ok := f.mappings[code]; ok {
		return httpCode
	}
	return http.StatusInternalServerError
}
