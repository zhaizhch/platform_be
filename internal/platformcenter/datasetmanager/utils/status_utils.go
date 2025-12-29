// Package utils provides utility functions for checking task statuses.
//
//revive:disable:var-naming package-naming
package utils

import "gitlab.bjuci.io/platform-be/internal/common/types"

// IsSaveAsTaskInFinalState checks if SAVE_AS task is in final state
func IsSaveAsTaskInFinalState(status types.DatasetVersionState) bool {
	// Final states for SAVE_AS tasks
	finalStates := []types.DatasetVersionState{
		types.DatasetVersionStateAvailable,
		types.DatasetVersionStateCompleteFailed,
		types.DatasetVersionStateDeleting,
	}

	for _, finalState := range finalStates {
		if status == finalState {
			return true
		}
	}

	return false
}

// IsManualUploadTaskInFinalState checks if MANUAL_UPLOAD task is in final state
func IsManualUploadTaskInFinalState(status types.DatasetVersionState) bool {
	// Final states for MANUAL_UPLOAD tasks
	finalStates := []types.DatasetVersionState{
		types.DatasetVersionStateAvailable,
		types.DatasetVersionStateCompleteFailed,
		types.DatasetVersionStateEmpty,
		types.DatasetVersionStateDeleting,
	}

	for _, finalState := range finalStates {
		if status == finalState {
			return true
		}
	}

	return false
}
