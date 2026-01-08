package cache

import (
	"os"
	"testing"

	"go.uber.org/zap"
)

func TestNewCache(t *testing.T) {
	c, err := NewStore()
	if err != nil {
		t.Fatal(err)
	}

	if c.authCache == nil {
		t.Fatal("NewCache failed, empty auth cache")
	}
}

func TestMain(m *testing.M) {
	logger, _ := zap.NewDevelopment(
		zap.AddCaller(),
		zap.AddCallerSkip(1),
	)
	zap.ReplaceGlobals(logger)

	code := m.Run()

	_ = logger.Sync()
	os.Exit(code)
}
