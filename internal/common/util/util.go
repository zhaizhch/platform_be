package util

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// FetchJobUUIDFromName func TODO: change parse method later
func FetchJobUUIDFromName(name string) (types.JobID, error) {
	length := len(name)
	index := strings.Index(name, "-")
	if index+15 >= length-1 || index == length-1 {
		return types.JobID{}, fmt.Errorf("incorrect job name<%v> format", name)
	}

	return types.ParseUUID(name[index+16 : length])
}

func EncodeMd5(source string) string {
	h := md5.New()
	h.Write([]byte(source))
	return hex.EncodeToString(h.Sum(nil))
}
