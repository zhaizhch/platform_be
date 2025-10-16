package metadata2pb

import (
	"fmt"
	"testing"

	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"github.com/stretchr/testify/assert"
)

func TestUpdateProtobufMessageFieldDynamiclly(t *testing.T) {
	tests := []struct {
		originValue string
		setValue    string
		expected    string
	}{
		{
			originValue: "",
			setValue:    "trace-id",
			expected:    "trace-id",
		},
		{
			originValue: "123456",
			setValue:    "trace-id",
			expected:    "trace-id",
		},
		{
			originValue: "123456",
			setValue:    "",
			expected:    "123456",
		},
		{
			originValue: "",
			setValue:    "",
			expected:    "",
		},
	}
	for i, test := range tests {
		t.Run(fmt.Sprintf("#%d", i), func(t *testing.T) {
			request := pbcenter.CreateQuotaRequest{
				Header: &pbcommon.Header{Trace: &pbcommon.Trace{}},
			}
			if len(test.originValue) > 0 {
				request.Header.Trace = &pbcommon.Trace{Id: test.originValue}
			}
			updateMessage(&request, []string{"header", "trace", "id"}, test.setValue)
			assert.NotNil(t, request.Header.Trace)
			assert.Equal(t, test.expected, request.Header.Trace.Id)
		})
	}
	request := pbcenter.CreateQuotaRequest{
		Header: &pbcommon.Header{},
	}
	updateMessage(&request, []string{"header", "context", "in_management_mode"}, "true")
	assert.NotNil(t, request.Header.Context)
	assert.Equal(t, true, request.Header.Context.InManagementMode)
}
