package api

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestErrInvalidTransition_Error(t *testing.T) {
	err := &ErrInvalidTransition{
		From: "deployed",
		To:   "deploying",
	}
	assert.Equal(t, `invalid state transition from "deployed" to "deploying"`, err.Error())
}

func TestNewErrNotFound(t *testing.T) {
	err := NewErrNotFound("servingtask", "123")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "servingtask")
	assert.Contains(t, err.Error(), "123")
	assert.True(t, errors.Is(err, ErrNotFound))
}

func TestNewErrValidation(t *testing.T) {
	err := NewErrValidation("name", "cannot be empty")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "name")
	assert.Contains(t, err.Error(), "cannot be empty")
	assert.True(t, errors.Is(err, ErrValidation))
}

func TestNewErrNotDeletable(t *testing.T) {
	err := NewErrNotDeletable("servingtask", "123", "deployed")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "servingtask")
	assert.Contains(t, err.Error(), "123")
	assert.Contains(t, err.Error(), "deployed")
	assert.True(t, errors.Is(err, ErrConflict))
}

func TestNewErrNotUpdatable(t *testing.T) {
	err := NewErrNotUpdatable("servingtask", "123", "deploying")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "servingtask")
	assert.Contains(t, err.Error(), "123")
	assert.Contains(t, err.Error(), "deploying")
	assert.True(t, errors.Is(err, ErrConflict))
}

func TestNewErrEpochChanged(t *testing.T) {
	err := NewErrEpochChanged("servingtask", "123", 5)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "servingtask")
	assert.Contains(t, err.Error(), "123")
	assert.Contains(t, err.Error(), "epoch=5")
	assert.True(t, errors.Is(err, ErrConflict))
}

func TestNewErrInternal(t *testing.T) {
	originalErr := errors.New("original error")
	err := NewErrInternal(originalErr)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "original error")
	assert.True(t, errors.Is(err, ErrInternal))
}

func TestNewErrJMRejected(t *testing.T) {
	originalErr := errors.New("job rejected")
	err := NewErrJMRejected(originalErr)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "job rejected")
	assert.True(t, errors.Is(err, ErrJMRejected))
}

func TestNewErrInternalWithMessage(t *testing.T) {
	err := NewErrInternalWithMessage("internal server error")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "internal server error")
	assert.True(t, errors.Is(err, ErrInternal))
}

func TestNewErrConflict(t *testing.T) {
	err := NewErrConflict("resource conflict")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "resource conflict")
	assert.True(t, errors.Is(err, ErrConflict))
}

func TestNewErrNotScalable(t *testing.T) {
	err := NewErrNotScalable("servingtask", "123", "deploying")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "servingtask")
	assert.Contains(t, err.Error(), "123")
	assert.Contains(t, err.Error(), "deploying")
	assert.True(t, errors.Is(err, ErrConflict))
}

func TestNewErrNotCancelScalable(t *testing.T) {
	err := NewErrNotCancelScalable("servingtask", "123", "deployed")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "servingtask")
	assert.Contains(t, err.Error(), "123")
	assert.Contains(t, err.Error(), "deployed")
	assert.True(t, errors.Is(err, ErrConflict))
}
