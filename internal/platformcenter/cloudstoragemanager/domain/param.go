package domain

import (
	"encoding/json"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// UserQueryParams user query struct
type UserQueryParams struct {
	types.Paging         // 分页信息
	IDs          []int64 // 用户ID
	Status       string  // 网盘账户状态
}

func (t *UserQueryParams) String() string {
	buf, _ := json.Marshal(t)
	return string(buf)
}
