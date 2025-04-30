package calcserver

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func calcMock(op Operator, lhs, rhs int32) (int32, error) {
	var result int32
	switch op {
	case ADD:
		result = lhs + rhs
	case SUB:
		result = lhs - rhs
	case MUL:
		result = lhs * rhs
	}

	return result, nil
}

func TestFailedIfContainsInvalidToken(t *testing.T) {
	// (3 + a) * (5 - 6)
	_, err := SplitTokens("3 a + 5 6 - *")
	assert.NotNil(t, err)
}

func checkOperator(t *testing.T, token Token, op Operator) {
	assert.Equal(t, OPERATOR, token.kind)
	assert.Equal(t, op, token.operator)
}

func checkInt(t *testing.T, token Token, val int32) {
	assert.Equal(t, INT32, token.kind)
	assert.Equal(t, val, token.int32Value)
}

func checkPlaceholder(t *testing.T, token Token, placeholder string) {
	assert.Equal(t, PLACEHOLDER, token.kind)
	assert.Equal(t, placeholder, token.placeholder)
}

func TestSplitTokens(t *testing.T) {
	// (3 + 4) * (5 - 6)
	tokens, _ := SplitTokens("3 4 + 5 x - *")
	assert.Equal(t, 7, len(tokens))

	checkInt(t, tokens[0], 3)
	checkInt(t, tokens[1], 4)
	checkOperator(t, tokens[2], ADD)
	checkInt(t, tokens[3], 5)
	checkPlaceholder(t, tokens[4], "x")
	checkOperator(t, tokens[5], SUB)
	checkOperator(t, tokens[6], MUL)
}

func TestEvalExpressionNormally(t *testing.T) {
	m := make(map[string]int32)
	m["x"] = 5

	// (3 + 4) * (x - 6)
	result, err := EvalExpression("3 4 + x 6 - *", m, calcMock)

	assert.Nil(t, err)
	assert.Equal(t, int32(-7), result)
}

func TestEvalExpressionMultiLevels(t *testing.T) {
	m := make(map[string]int32)

	// 2 * (3 - (4 + 5))
	result, err := EvalExpression("2 3 4 5 + - *", m, calcMock)

	assert.Nil(t, err)
	assert.Equal(t, int32(-12), result)
}

func TestEvalFailedIfPlaceholderMapIsNil(t *testing.T) {
	_, err := EvalExpression("2 3 4 5 + - *", nil, calcMock)
	assert.ErrorIs(t, err, InvalidArgument{})
}

func TestEvalSuccessIfExpressionIsEmptyString(t *testing.T) {
	m := make(map[string]int32)
	result, err := EvalExpression("", m, calcMock)
	assert.Nil(t, err)
	assert.Equal(t, int32(0), result)
}

func TestEvalIsOkIfPutUnnecessaryPlaceholderValues(t *testing.T) {
	m := make(map[string]int32)
	m["x"] = 5
	m["y"] = 1000

	// (3 + 4) * (x - 6)
	result, err := EvalExpression("3 4 + x 6 - *", m, calcMock)
	assert.Nil(t, err)
	assert.Equal(t, int32(-7), result)
}
