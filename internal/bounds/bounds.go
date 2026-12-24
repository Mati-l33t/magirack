// Package bounds keeps numbers from other devices in a range that is safe to
// calculate with. JSON has no way to write infinity, so a single result of that
// kind would keep the values of all devices from the browser.
package bounds

import (
	"math"
	"reflect"
)

// most is more than any device can have of anything, even in bytes.
const most = 1e18

// Sane is false for numbers that no device can mean.
func Sane(number float64) bool {
	return math.Abs(number) <= most
}

// Clamp limits all numbers that value points to, also inside of lists.
func Clamp(value any) {
	clamp(reflect.ValueOf(value))
}

func clamp(value reflect.Value) {
	switch value.Kind() {
	case reflect.Pointer:
		if !value.IsNil() {
			clamp(value.Elem())
		}
	case reflect.Struct:
		for index := range value.NumField() {
			clamp(value.Field(index))
		}
	case reflect.Slice, reflect.Array:
		for index := range value.Len() {
			clamp(value.Index(index))
		}
	case reflect.Float64:
		if number := value.Float(); value.CanSet() && !Sane(number) {
			value.SetFloat(min(max(number, -most), most))
		}
	}
}
