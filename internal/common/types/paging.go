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
)

// Paging inner type for pb.Paging
type Paging struct {
	Page     int32
	PageSize int32
	Sort     string
	Order    string
}

// NewPagingFromRequest create Paging from proto request message
func NewPagingFromRequest(request *pbcommon.PagingRequest) Paging {
	paging := Paging{
		Page:     1,
		PageSize: 20,
	}
	if request != nil {
		if request.Page > 1 {
			paging.Page = request.Page
		}
		if request.PageSize > 0 {
			paging.PageSize = request.PageSize
		}
		paging.Sort = request.Sort
		paging.Order = request.Order
	}
	return paging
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
	if len(p.Sort) > 0 {
		sort = p.Sort
	}
	return strcase.ToSnake(sort)
}

// OrderOrDefault get (default) value of order
func (p Paging) OrderOrDefault(order string) string {
	if len(p.Order) > 0 {
		order = p.Order
	}
	return strings.ToUpper(order)
}
