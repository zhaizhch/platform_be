package minio

import (
	"context"
	"crypto/rand"
	"fmt"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/common/mlock"

	"github.com/minio/madmin-go/v4"
	xxaead "golang.org/x/crypto/chacha20poly1305"
)

const (
	root     = "admin"
	passwd   = "your_secure_password"
	endpoint = "10.166.54.45:9000"
)

var client = New(endpoint, root, passwd)

func TestGetMinioCredential(t *testing.T) {
	val, err := client.GetMinioCredential(root, passwd)
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("%#v", val)
}

func TestCreateUser(t *testing.T) {
	// 生成32字节的随机密钥
	aeadkey := make([]byte, xxaead.KeySize)
	if _, err := rand.Read(aeadkey); err != nil {
		panic(err)
	}

	user := fmt.Sprintf("user-test-%d", time.Now().UnixMilli())
	userPasswd, _, err := mlock.GenerateAndEncryptPassword(aeadkey)
	if err != nil {
		t.Fatal(err)
	}

	if err = client.CreateUser(user, userPasswd); err != nil {
		t.Fatal(err)
	}

	exists, err := client.minioCli.BucketExists(context.Background(), user)
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("create user bucket fail")
	}

	quota, err := client.adminCli.GetBucketQuota(context.Background(), user)
	if err != nil {
		t.Fatalf("get bucket quota fail: %v", err)
	} else if quota.Size != DefaultQuota {
		t.Fatalf("get bucket quota fail: expected %v, got %v", DefaultQuota, quota.Size)
	}

	uInfo, err := client.adminCli.GetUserInfo(context.Background(), user)
	if err != nil {
		t.Fatalf("get user info fail: %v", err)
	}

	switch {
	case uInfo.PolicyName != user:
		t.Fatalf("invalid user policy name: expected [%v], got [%v]", user, uInfo.PolicyName)
	case uInfo.Status != madmin.AccountEnabled:
		t.Fatalf("invalid user status: expected [%v], got [%v]", madmin.AccountEnabled, uInfo.Status)
	default:
		t.Logf("user info: %#v", uInfo)
	}

	val, err := client.GetMinioCredential(user, userPasswd)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%#v", val)
}
