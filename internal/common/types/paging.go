package types

import (
	"strings"

	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/iancoleman/strcase"
)

const (
	// SortOrderAsc represents ascending sort order
	SortOrderAsc = "ASC"
	// SortOrderDesc represents descending sort order
	SortOrderDesc = "DESC"
	// DefaultPageSize represents the default page size when not specified
	DefaultPageSize = 20
	// DefaultSortField represents the default sort field when not specified
	DefaultSortField = "created_at"
)

// APISortKey defines API-level sort keys distinct from database column names
type APISortKey string

const (
	// APISortKeyCreatedAt represents API-level sort key for created_at
	APISortKeyCreatedAt APISortKey = "created_at"
	// APISortKeyUpdatedAt represents API-level sort key for updated_at
	APISortKeyUpdatedAt APISortKey = "updated_at"
	// DefaultAPISortKey represents the default API-level sort key
	DefaultAPISortKey APISortKey = APISortKeyCreatedAt
)

// Paging inner type for pb.Paging
type Paging struct {
	Page     int32
	PageSize int32
	Sort     string
	Order    string
}

// NewPagingFromRequest create Paging from proto request message
// 设置默认值，然后根据请求参数覆盖相应字段
func NewPagingFromRequest(request *pbcommon.PagingRequest) Paging {
	// 初始化默认分页参数
	paging := Paging{
		Page:     1,
		PageSize: DefaultPageSize,
		Sort:     DefaultSortField, // 默认按创建时间排序
		Order:    SortOrderDesc,    // 默认降序
	}

	// 如果请求为空，直接返回默认值
	if request == nil {
		return paging
	}

	// 根据请求参数覆盖默认值
	if request.Page > 1 {
		paging.Page = request.Page
	}

	if request.PageSize > 0 {
		paging.PageSize = request.PageSize
	}

	// Only override Sort and Order if they're not empty in the request
	if request.Sort != "" {
		paging.Sort = request.Sort
	}
	if request.Order != "" {
		paging.Order = request.Order
	}

	return paging
}

// NewNoPaging new a Paging with values -1
func NewNoPaging() Paging {
	return Paging{
		Page:     -1,
		PageSize: -1,
	}
}

// Offset returns database offset
func (p Paging) Offset() int {
	offset := p.PageSize * (p.Page - 1)
	if offset < 0 {
		offset = 0
	}
	return int(offset)
}

// Limit returns database limit
func (p Paging) Limit() int {
	limit := int(p.PageSize)
	if limit < 0 {
		limit = 0
	}
	return limit
}

// LimitOrDefault returns database limit by given pageSize or default limit
func (p Paging) LimitOrDefault(limit int) int {
	if p.PageSize > 0 {
		limit = int(p.PageSize)
	}
	return limit
}

// SortOrDefault get (default) value of sort
func (p Paging) SortOrDefault(sort string) string {
	if p.Sort != "" {
		sort = p.Sort
	}
	return strcase.ToSnake(sort)
}

// OrderOrDefault get (default) value of order
func (p Paging) OrderOrDefault(order string) string {
	if p.Order != "" {
		order = p.Order
	}
	return strings.ToUpper(order)
}
