// Package mlock define some common function
package mlock

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/util"
)

// GenerateAndEncryptPassword 生成密码进行aead加密
func GenerateAndEncryptPassword(aeadkey []byte) (cipher string, once string, err error) {
	plainBytes := make([]byte, 32)
	if _, err = rand.Read(plainBytes); err != nil {
		return "", "", err
	}

	plain := base64.RawURLEncoding.EncodeToString(plainBytes) // 可读、无特殊符号
	cipher, once, err = util.EncryptAeadCTR(plain, aeadkey)   // 用前面提到的 AEAD
	return cipher, once, err
}

var lockMap = sync.Map{}

// Mlock structure
type Mlock struct {
	key    string
	val    int64
	mutex  sync.Mutex
	expiry time.Duration
}

// NewLock return *Mlock
func NewLock(key string, expiry time.Duration) *Mlock {
	return &Mlock{key: key, expiry: expiry}
}

// Lock Mlock.key, and return *Mlock and locked
func (l *Mlock) Lock() (*Mlock, bool) {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	now := time.Now()
	l.val = now.Add(l.expiry).UnixNano()
	actual, loaded := lockMap.LoadOrStore(l.key, l.val)
	if !loaded {
		return l, true
	}

	oldtime, ok := actual.(int64)
	if !ok || oldtime < now.UnixNano() {
		if lockMap.CompareAndSwap(l.key, actual, l.val) {
			return l, true
		}
	}

	return l, false
}

// Unlock release *Mlock.key
func (l *Mlock) Unlock() bool {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	return lockMap.CompareAndDelete(l.key, l.val)
}
