// Package mapinter defince MapStrInter and func
package mapinter

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// MapStrInter map[string]interface{}.
type MapStrInter map[string]interface{}

func (t MapStrInter) String() string {
	if t == nil {
		return ""
	}
	buf, _ := json.Marshal(&t)
	return string(buf)
}

// Bytes encode []byte to MapStrInter
func (t MapStrInter) Bytes() []byte {
	if t == nil {
		return nil
	}
	buf, _ := json.Marshal(&t)
	return buf
}

// Unmarshal decode []byte to MapStrInter
func (t MapStrInter) Unmarshal(bytes []byte) (MapStrInter, error) {
	if err := json.Unmarshal(bytes, &t); err != nil {
		return nil, err
	}
	return t, nil
}

// GetInt get the value of key from MapStrInter
func (t MapStrInter) GetInt(key string) (int, error) {
	v, ok := t[key]
	if !ok {
		return 0, errors.New(key + " required")
	}

	switch v := v.(type) {
	case int:
		return v, nil
	case int8:
		return int(v), nil
	case int16:
		return int(v), nil
	case int32:
		return int(v), nil
	case int64:
		return int(v), nil
	case float64:
		return int(v), nil
	case string:
		intv, err := strconv.Atoi(v)
		if err != nil {
			return 0, errors.New("invalid " + key)
		}
		return intv, nil
	default:
		intv, err := strconv.Atoi(fmt.Sprintf("%v", v))
		if err != nil {
			return 0, errors.New("invalid " + key)
		}
		return intv, nil
	}
}

// GetBool get the value of key from MapStrInter
func (t MapStrInter) GetBool(key string) (bool, error) {
	v, ok := t[key]
	if !ok {
		return false, errors.New(key + " required")
	}

	switch v := v.(type) {
	case bool:
		return v, nil
	case string:
		intv, err := strconv.ParseBool(v)
		if err != nil {
			return false, errors.New("invalid " + key)
		}
		return intv, nil
	default:
		intv, err := strconv.ParseBool(fmt.Sprintf("%v", v))
		if err != nil {
			return false, errors.New("invalid " + key)
		}
		return intv, nil
	}
}

// GetBoolWithDefault get the value of key from MapStrInter
func (t MapStrInter) GetBoolWithDefault(key string, d bool) bool {
	v, ok := t[key]
	if !ok {
		return d
	}

	switch v := v.(type) {
	case bool:
		return v
	case string:
		intv, err := strconv.ParseBool(v)
		if err != nil {
			return false
		}
		return intv
	default:
		intv, err := strconv.ParseBool(fmt.Sprintf("%v", v))
		if err != nil {
			return d
		}
		return intv
	}
}

// GetInt64 get the value of key from MapStrInter
func (t MapStrInter) GetInt64(key string) (int64, error) {
	v, ok := t[key]
	if !ok {
		return 0, errors.New(key + " required")
	}

	switch v := v.(type) {
	case int:
		return int64(v), nil
	case int64:
		return v, nil
	case int8:
		return int64(v), nil
	case int16:
		return int64(v), nil
	case int32:
		return int64(v), nil
	case float64:
		return int64(v), nil
	case string:
		intv, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%s, %v", "invalid "+key, v)
		}
		return intv, nil
	default:
		intv, err := strconv.ParseInt(fmt.Sprintf("%v", v), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%s, %v", "invalid "+key, v)
		}
		return intv, nil
	}
}

// GetFloat64 get the value of key from MapStrInter
func (t MapStrInter) GetFloat64(key string) (float64, error) {
	v, ok := t[key]
	if !ok {
		return 0, errors.New(key + " required")
	}

	switch v := v.(type) {
	case float64:
		return v, nil
	case string:
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return 0, fmt.Errorf("%s, %v", "invalid "+key, v)
		}
		return f, nil
	default:
		f, err := strconv.ParseFloat(fmt.Sprintf("%v", v), 64)
		if err != nil {
			return 0, fmt.Errorf("%s, %v", "invalid "+key, v)
		}
		return f, nil
	}
}

// GetStr get the value of key from MapStrInter
func (t MapStrInter) GetStr(key string) (string, error) {
	v, ok := t[key]
	if !ok {
		return "", errors.New(key + " required")
	}

	str, ok := v.(string)
	if !ok {
		return "", errors.New("invalid " + key)
	}

	return str, nil
}

// GetStrWithDefault get the value of key from MapStrInter
func (t MapStrInter) GetStrWithDefault(key, defaultV string) string {
	v, ok := t[key]
	if !ok || v == nil {
		return defaultV
	}

	str, ok := v.(string)
	if !ok {
		str = fmt.Sprintf("%v", v)
	}

	return str
}

// GetIntWithDefault get the value of key from MapStrInter
func (t MapStrInter) GetIntWithDefault(key string, defaultV int) int {
	v, ok := t[key]
	if !ok {
		return defaultV
	}

	switch v := v.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		intv, err := strconv.Atoi(v)
		if err != nil {
			return defaultV
		}
		return intv
	default:
		intv, err := strconv.Atoi(fmt.Sprintf("%v", v))
		if err != nil {
			return defaultV
		}
		return intv
	}
}

// GetInt64WithDefault get the value of key from MapStrInter
func (t MapStrInter) GetInt64WithDefault(key string, defaultV int64) int64 {
	v, ok := t[key]
	if !ok {
		return defaultV
	}

	switch v := v.(type) {
	case int:
		return int64(v)
	case int64:
		return v
	case float64:
		return int64(v)
	case string:
		intv, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return defaultV
		}
		return intv
	default:
		intv, err := strconv.ParseInt(fmt.Sprintf("%v", v), 10, 64)
		if err != nil {
			return defaultV
		}
		return intv
	}
}

// GetInt32WithDefault get the value of key from MapStrInter
func (t MapStrInter) GetInt32WithDefault(key string, defaultV int32) int32 {
	v, ok := t[key]
	if !ok {
		return defaultV
	}

	switch v := v.(type) {
	case int32:
		return v
	case float64:
		return int32(v)
	case float32:
		return int32(v)
	case string:
		intv, err := strconv.ParseInt(v, 10, 32)
		if err != nil {
			return defaultV
		}
		return int32(intv)
	default:
		intv, err := strconv.ParseInt(fmt.Sprintf("%v", v), 10, 32)
		if err != nil {
			return defaultV
		}
		return int32(intv)
	}
}

// GetMapStrInter get the value of key from MapStrInter
func (t MapStrInter) GetMapStrInter(key string) (MapStrInter, error) {
	v, ok := t[key]
	if !ok || v == nil {
		return nil, errors.New(key + " required")
	}

	m, ok := v.(MapStrInter)
	if ok {
		return m, nil
	}

	m, ok = v.(map[string]interface{})
	if ok {
		return m, nil
	}

	mstr, ok := v.(string)
	if ok {
		if err := json.Unmarshal([]byte(mstr), &m); err == nil {
			return m, nil
		}
	}

	return nil, errors.New("invalid " + key)
}

// GetArray get the value of key from MapStrInter
func (t MapStrInter) GetArray(key string) ([]interface{}, error) {
	v, ok := t[key]
	if !ok {
		return nil, errors.New(key + " required")
	}

	m, ok := v.([]interface{})
	if !ok {
		return nil, errors.New("invalid " + key)
	}

	return m, nil
}

// Set store key and value into MapStrInter
func (t MapStrInter) Set(key string, v interface{}) MapStrInter {
	t[key] = v
	return t
}

// Del remove key and value from MapStrInter
func (t MapStrInter) Del(key string) MapStrInter {
	delete(t, key)
	return t
}

// JSONString encode MapStrInter to json string
func (t MapStrInter) JSONString() string {
	buf, _ := json.Marshal(&t)
	return string(buf)
}

// MapString transfer to map[string]strin
func (t MapStrInter) MapString() map[string]string {
	res := make(map[string]string)
	for key, value := range t {
		switch v := value.(type) {
		case int32:
			res[key] = strconv.Itoa(int(v))
		case int:
			res[key] = strconv.Itoa(v)
		case float64:
			res[key] = strconv.FormatFloat(v, 'f', 10, 64)
		case string:
			res[key] = v
		default:
			buf, _ := json.Marshal(v)
			res[key] = string(buf)
		}
	}
	return res
}
