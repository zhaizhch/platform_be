// Package metadata2pb provides interceptors for converting gRPC metadata to protobuf message fields.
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

	for i, fieldName := range fields {
		currDesc := currMessage.Descriptor()
		fieldDesc := currDesc.Fields().ByTextName(fieldName)

		if fieldDesc == nil {
			zap.S().Warnf("field is not found: index=%d, fieldName=%s, request=%+v", i, fieldName, req)
			return
		}
		if i == len(fields)-1 {
			setFieldValue(currMessage, fieldDesc, fieldName, value)
		} else {
			// Ensure the nested message field is initialized before accessing it
			if !currMessage.Has(fieldDesc) {
				// Create a new message instance for this field
				newMessage := currMessage.NewField(fieldDesc)
				currMessage.Set(fieldDesc, newMessage)
			}
			currMessage = currMessage.Mutable(fieldDesc).Message()
		}
	}
}

func setFieldValue(currMessage protoreflect.Message, fieldDesc protoreflect.FieldDescriptor, fieldName, value string) {
	// Only string and int types are supported
	if fieldDesc.Kind() != protoreflect.StringKind && fieldDesc.Kind() != protoreflect.Int32Kind &&
		fieldDesc.Kind() != protoreflect.BoolKind {
		zap.S().Error("fields is NOT string, bool or int types, request was dropped")
		return
	}
	if value == "" {
		return
	}

	var reflectValue protoreflect.Value

	switch fieldDesc.Kind() {
	case protoreflect.StringKind:
		reflectValue = protoreflect.ValueOfString(value)

	case protoreflect.Int32Kind:
		// 将字符串转换为 int32
		intValue, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			zap.S().Errorf("Failed to convert value '%s' to int for field %s: %v", value, fieldName, err)
			return
		}
		reflectValue = protoreflect.ValueOfInt32(int32(intValue))
	case protoreflect.BoolKind:
		boolValue, err := strconv.ParseBool(value)
		if err != nil {
			zap.S().Errorf("Failed to convert value '%s' to bool for field %s: %v", value, fieldName, err)
			return
		}
		reflectValue = protoreflect.ValueOfBool(boolValue)
	}
	currMessage.Set(fieldDesc, reflectValue)
}

func updateRequestHeaderInterceptor(
	ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (interface{}, error) {
	if strings.HasPrefix(info.FullMethod, "/grpc.health.v1.Health/") {
		return handler(ctx, req)
	}

	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		zap.S().Warnf("No metadata found in context for method: %s", info.FullMethod)
		return nil, fmt.Errorf("get metadata failed")
	}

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
