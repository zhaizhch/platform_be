package metadata2pb

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/reflect/protoreflect"
)

var metadataFieldsMapping map[string][]string

func updateMessage(req interface{}, fields []string, value string) {
	protoMessage := req.(protoreflect.ProtoMessage)
	currMessage := protoMessage.ProtoReflect()

	zap.S().Infof("Processing fields %v with value '%s'", fields, value)
	for i, fieldName := range fields {
		currDesc := currMessage.Descriptor()
		fieldDesc := currDesc.Fields().ByTextName(fieldName)

		if fieldDesc == nil {
			zap.S().Warnf("field is not found: index=%d, fieldName=%s, request=%+v", i, fieldName, req)
			return
		}
		if i == len(fields)-1 {
			// Only string and int64 types are supported
			if fieldDesc.Kind() != protoreflect.StringKind && fieldDesc.Kind() != protoreflect.Int64Kind {
				zap.S().Error("fields is NOT string  and int64 types, request was dropped")
				continue
			}
			if len(value) > 0 {
				var reflectValue protoreflect.Value

				switch fieldDesc.Kind() {
				case protoreflect.StringKind:
					reflectValue = protoreflect.ValueOfString(value)
					zap.S().Infof("Successfully set string field %s to value '%s'", fieldName, value)

				case protoreflect.Int64Kind:
					// 将字符串转换为 int64
					intValue, err := strconv.ParseInt(value, 10, 64)
					if err != nil {
						zap.S().Errorf("Failed to convert value '%s' to int64 for field %s: %v", value, fieldName, err)
						continue
					}
					reflectValue = protoreflect.ValueOfInt64(intValue)
					zap.S().Infof("Successfully set int64 field %s to value %d", fieldName, intValue)
				}
				currMessage.Set(fieldDesc, reflectValue)
				zap.S().Infof("Successfully set field %s to value '%s'", fieldName, value)
			}
		} else {
			// Ensure the nested message field is initialized before accessing it
			if !currMessage.Has(fieldDesc) {
				// Create a new message instance for this field
				newMessage := currMessage.NewField(fieldDesc)
				currMessage.Set(fieldDesc, newMessage)
				zap.S().Infof("Initialized nested field: %s", fieldName)
			}
			currMessage = currMessage.Mutable(fieldDesc).Message()
		}
	}
}

func updateRequestHeaderInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	if strings.HasPrefix(info.FullMethod, "/grpc.health.v1.Health/") {
		return handler(ctx, req)
	}

	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		zap.S().Warnf("No metadata found in context for method: %s", info.FullMethod)
		return nil, fmt.Errorf("get metadata failed")
	}

	zap.S().Infof("Metadata in context for method %s: %+v", info.FullMethod, md)

	for key, fields := range metadataFieldsMapping {
		values := md.Get(key)

		var value string

		if len(values) > 1 {
			value = strings.Join(values, ",")
		} else if len(values) == 1 {
			value = values[0]
		}

		// in order to avoid "nil pointer dereference" of header in request message,
		// call this func anyway even if key/value is not provided in metadata
		updateMessage(req, fields, value)
	}

	// call the method
	return handler(ctx, req)
}

// UnaryServerInterceptor returns a grpc.UnaryServerInterceptor which extract fields
// from metadata and filled them into request proto message.
func UnaryServerInterceptor(fieldsMapping map[string][]string) grpc.UnaryServerInterceptor {
	metadataFieldsMapping = make(map[string][]string)
	for key, fields := range fieldsMapping {
		newFields := append([]string{}, fields...)
		metadataFieldsMapping[key] = newFields
	}
	return updateRequestHeaderInterceptor
}
