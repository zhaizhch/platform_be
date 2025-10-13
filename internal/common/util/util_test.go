package util_test

import (
	"crypto/rand"
	"encoding/base64"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/util"

	xxaead "golang.org/x/crypto/chacha20poly1305"
)

var (
	plaintext = "I am strongger"
	aeskey, _ = base64.StdEncoding.DecodeString("XKWf6Y0hQ7ouiBUQzvwUJg==")
)

func TestEncryptAesCTR(t *testing.T) {
	actualCiphertext, err := util.EncryptAesCTR([]byte(plaintext), aeskey)
	if err != nil {
		t.Fatal(err)
	}

	plaintext2, err := util.DecryptAesCTR(actualCiphertext, aeskey)
	if err != nil {
		t.Fatal(err)
	}

	if plaintext2 != plaintext {
		t.Fatalf("Aes encrypt check fail, got [%s], expected [%s]", plaintext2, plaintext)
	}

	t.Logf("Aes encrypt check success, got [%s] cipertext [%s]", plaintext2, actualCiphertext)
}

func TestEncryptAeadCTR(t *testing.T) {
	// 生成32字节的随机密钥
	key := make([]byte, xxaead.KeySize)
	if _, err := rand.Read(key); err != nil {
		panic(err)
	}

	actualCiphertext, nonce, err := util.EncryptAeadCTR(plaintext, key)
	if err != nil {
		t.Fatal(err)
	}

	plaintext2, err := util.DecryptAeadCTR(actualCiphertext, nonce, key)
	if err != nil {
		t.Fatal(err)
	}

	if plaintext2 != plaintext {
		t.Fatalf("Aes encrypt check fail, got [%s], expected [%s]", plaintext2, plaintext)
	}

	t.Logf("Aead encrypt check success, got [%s] cipertext [%s]", plaintext2, actualCiphertext)
}
