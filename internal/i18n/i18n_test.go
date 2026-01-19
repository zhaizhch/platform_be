package i18n

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUtil(t *testing.T) {
	ast := assert.New(t)

	id := ReportServiceScopeRequired.ID
	msg := "the scope is required"
	ast.Equal(msg, T("en", id))
	ast.Equal(msg, T("en;q=1", id))
	ast.Equal(msg, T("en;q=1, zh", id))
	ast.Equal(msg, T("en, zh;q=0.8", id))
	ast.Equal(msg, T("en,zh;q=0.8", id))
	ast.Equal(msg, T("en-US", id))
	ast.Equal(msg, T(" en-US ", id))

	msg = "请指定有效的层级"
	ast.Equal(msg, T("zh", id))

	id = "project.status.inactive"
	msg = "failed to create queue because the project 1 (or any of its ancestors) is inactive"
	ast.Equal(msg, TWithData("en", id, map[string]any{"id": 1}))
}
