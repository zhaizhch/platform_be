package metadata2pb

import (
	"fmt"
	"testing"

	pbcommon "compass/proto/demo/common"
	pb "compass/proto/demo/v1"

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
			request := pb.AddRequest{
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
}
