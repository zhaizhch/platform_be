package calcserver

import (
	"fmt"
	"strconv"
	"strings"
)

// InvalidToken for invalid token
type InvalidToken struct {
	token string
}

// Error for error message
func (e InvalidToken) Error() string {
	return fmt.Sprintf("Invalid token: %s", e.token)
}

// InvalidExpr for invalid expr
type InvalidExpr struct{}

// Error for error message
func (e InvalidExpr) Error() string {
	return "Invalid expression, message"
}

// InvalidArgument for invalid argument
type InvalidArgument struct{}

// Error for error message
func (e InvalidArgument) Error() string {
	return "Invalid argument"
}

// CalcFailure for calculation error
type CalcFailure struct {
	reason string
}

// Error for error message
func (e CalcFailure) Error() string {
	return fmt.Sprintf("failed to calc, msg: %s", e.reason)
}

// Operator type define int
type Operator int

const (
	// UNK as unknown.
	UNK Operator = iota

	// ADD as addition.
	ADD
	// SUB as subtraction.
	SUB
	// MUL as multiplication.
	MUL
)

// TokenType type define int
type TokenType int

const (
	// UNKNOWN as unknown.
	UNKNOWN TokenType = iota

	// OPERATOR as operator.
	OPERATOR
	// INT32 as int.
	INT32
	// PLACEHOLDER as placeholder.
	PLACEHOLDER
)

// Token for token
type Token struct {
	kind        TokenType
	operator    Operator
	placeholder string
	int32Value  int32
}

// CalcFunc type define func
type CalcFunc func(Operator, int32, int32) (int32, error)

// SplitTokens for split token
func SplitTokens(expr string) ([]Token, error) {
	tokens := []Token{}
	fields := strings.Fields(expr)
	for _, field := range fields {
		token := Token{UNKNOWN, UNK, "", 0}

		switch field {
		case "+":
			token.kind = OPERATOR
			token.operator = ADD
		case "-":
			token.kind = OPERATOR
			token.operator = SUB
		case "*":
			token.kind = OPERATOR
			token.operator = MUL
		case "x", "y", "z":
			token.kind = PLACEHOLDER
			token.placeholder = field
		}

		if token.kind == UNKNOWN {
			val, err := strconv.Atoi(field)
			if err != nil {
				return tokens, InvalidToken{token: field}
			}
			token.kind = INT32
			token.int32Value = int32(val)
		}

		tokens = append(tokens, token)
	}

	return tokens, nil
}

// EvalExpression for evaluate expression
func EvalExpression(expr string, placeholder map[string]int32, calc CalcFunc) (int32, error) {
	if placeholder == nil {
		return 0, InvalidArgument{}
	}

	if expr == "" {
		return 0, nil
	}

	tokens, err := SplitTokens(expr)
	if err != nil {
		return 0, err
	}

	stk := []int32{}
	for _, t := range tokens {
		if t.kind == OPERATOR {
			n := len(stk)
			if n < 2 {
				return 0, InvalidExpr{}
			}

			lhs, rhs := stk[n-2], stk[n-1]
			stk = stk[0:(n - 2)]

			result, calcErr := calc(t.operator, lhs, rhs)
			if calcErr != nil {
				return 0, calcErr
			}
			stk = append(stk, result)
		} else if t.kind == PLACEHOLDER {
			value, exist := placeholder[t.placeholder]
			if !exist {
				return 0, InvalidExpr{}
			}

			stk = append(stk, value)
		} else {
			stk = append(stk, t.int32Value)
		}
	}

	if len(stk) != 1 {
		return 0, InvalidExpr{}
	}

	return stk[0], nil
}
