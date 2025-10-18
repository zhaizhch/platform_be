// Package accesslogging provides a function to extract fields from request.
package accesslogging

import (
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// ExtractFields extract fields from request
func ExtractFields(_ string, req interface{}) map[string]interface{} {
	fields := make(map[string]interface{})

	switch getter := req.(type) {
	case interface { // extractor for Header
		GetHeader() *common.Header
	}:
		header := getter.GetHeader()
		if header == nil {
			return fields
		}
		if trace := header.Trace; trace != nil {
			fields["trace.id"] = trace.Id
		}
	case interface { // extractor for Trace
		GetTrace() *common.Trace
	}:
		trace := getter.GetTrace()
		if trace != nil {
			fields["trace.id"] = trace.Id
		}
	}

	return fields
}
