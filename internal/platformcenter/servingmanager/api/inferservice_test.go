package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestInferServicePO_TableName(t *testing.T) {
	var po InferServicePO
	assert.Equal(t, "infer_serving_services", po.TableName())
}
