package i2s

import (
	"errors"
	"fmt"
	"math"
	"reflect"
)

// i2s заполняет out данными data — тем, что получается после
// json.Unmarshal в any.
func i2s(data any, out any) error {
	rv := reflect.ValueOf(out)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return errors.New("i2s: out must be a non-nil pointer")
	}
	return fill(data, rv.Elem())
}

// fill записывает data в адресуемое значение v, рекурсивно по Kind().
func fill(data any, v reflect.Value) error {
	switch v.Kind() {
	case reflect.Int:
		f, ok := data.(float64)
		if !ok {
			return fmt.Errorf("i2s: expected number, got %T", data)
		}
		if f != math.Trunc(f) {
			return fmt.Errorf("i2s: %v is not an integer", f)
		}
		v.SetInt(int64(f))
	case reflect.String:
		s, ok := data.(string)
		if !ok {
			return fmt.Errorf("i2s: expected string, got %T", data)
		}
		v.SetString(s)
	case reflect.Bool:
		b, ok := data.(bool)
		if !ok {
			return fmt.Errorf("i2s: expected bool, got %T", data)
		}
		v.SetBool(b)
	case reflect.Struct:
		m, ok := data.(map[string]any)
		if !ok {
			return fmt.Errorf("i2s: expected object, got %T", data)
		}
		for i := 0; i < v.NumField(); i++ {
			name := v.Type().Field(i).Name
			item, ok := m[name]
			if !ok {
				continue
			}
			if err := fill(item, v.Field(i)); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	case reflect.Slice:
		arr, ok := data.([]any)
		if !ok {
			return fmt.Errorf("i2s: expected array, got %T", data)
		}
		res := reflect.MakeSlice(v.Type(), len(arr), len(arr))
		for i, item := range arr {
			if err := fill(item, res.Index(i)); err != nil {
				return fmt.Errorf("[%d]: %w", i, err)
			}
		}
		v.Set(res)
	default:
		return fmt.Errorf("i2s: unsupported type %s", v.Type())
	}
	return nil
}
