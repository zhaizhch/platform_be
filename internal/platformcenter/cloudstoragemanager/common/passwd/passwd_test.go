package passwd_test

import (
	"crypto/rand"
	"fmt"
	"testing"
	"unicode"

	"gitlab.bjuci.io/platform-be/internal/common/util"
	util2 "gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/common/passwd"

	"golang.org/x/crypto/chacha20poly1305"
)

func TestGenerateUserPassword(t *testing.T) {
	// 生成32字节的随机密钥
	aeadkey := make([]byte, chacha20poly1305.KeySize)
	if _, err := rand.Read(aeadkey); err != nil {
		panic(err)
	}

	encryptPasswd, once, err := util2.GenerateAndEncryptPassword(aeadkey)
	if err != nil {
		t.Fatal(err)
	}

	passwd, err := util.DecryptAeadCTR(encryptPasswd, once, aeadkey)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println(passwd)

	if len(passwd) < 32 {
		t.Fatal("passwd too short, expected 32 characters")
	}

	var hasUpper, hasLower, hasNumber bool
	for _, v := range passwd {
		switch {
		case unicode.IsUpper(v):
			hasUpper = true
		case unicode.IsLower(v):
			hasLower = true
		case unicode.IsNumber(v):
			hasNumber = true
		}
	}

	if !hasUpper {
		t.Fatal("password should contain upper case letter")
	}
	if !hasLower {
		t.Fatal("password should contain lower case letter")
	}
	if !hasNumber {
		t.Fatal("password should contain number letter")
	}
}
