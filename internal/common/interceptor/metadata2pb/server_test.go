package metadata2pb

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	pb "bjuci/proto/demo/v1"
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
			var request pb.AddRequest
			if len(test.originValue) > 0 {
				request.Trace = &pb.Trace{Id: test.originValue}
			}
			updateMessage(&request, []string{"trace", "id"}, test.setValue)
			assert.NotNil(t, request.Trace)
			assert.Equal(t, test.expected, request.Trace.Id)
		})
	}
}
