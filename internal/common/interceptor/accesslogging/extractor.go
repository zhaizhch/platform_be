package accesslogging

import (
	"compass/proto/demo/common"
	demo "compass/proto/demo/v1"
)

// ExtractFields extract fields from request
func ExtractFields(fullMethod string, req interface{}) map[string]interface{} {
	fields := make(map[string]interface{})
	if getter, ok := req.(interface { // extractor for compass
		GetHeader() *common.Header
	}); ok {
		header := getter.GetHeader()
		if header == nil {
			return fields
		}
		if trace := header.Trace; trace != nil {
			fields["trace.id"] = trace.Id
		}
	} else if getter, ok := req.(interface { // extractor for demo
		GetTrace() *demo.Trace
	}); ok {
		trace := getter.GetTrace()
		if trace != nil {
			fields["trace.id"] = trace.Id
		}
	}
	return fields
}
