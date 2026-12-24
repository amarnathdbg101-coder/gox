package validx

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

type fieldRule struct {
	kind   string
	intVal int
	oneOf  []string
}

type compiledField struct {
	index         int
	jsonName      string
	isStruct      bool
	isStructPtr   bool
	isStructSlice bool
	rules         []fieldRule
}

var (
	structCacheMu sync.RWMutex
	structCache   = make(map[reflect.Type][]compiledField)
)

// Struct struct tags (`validate:"required,email,min=3,max=50"`) ke basis par struct ko validate karta hai.
// DSA/DAA: Tag parsing per struct type sirf 1 baar hoti hai aur cache hoti hai (zero repeated tag parsing!).
func Struct(target any) error {
	if target == nil {
		return errors.New("validx: target cannot be nil")
	}

	rv := reflect.ValueOf(target)
	if rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return errors.New("validx: target pointer cannot be nil")
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return errors.New("validx: target must be a struct or pointer to struct")
	}

	v := New()
	validateStructValue(rv, "", v)
	return v.Err()
}

func validateStructValue(sv reflect.Value, prefix string, v *Validator) {
	fields := getCompiledFields(sv.Type())
	for _, cf := range fields {
		fv := sv.Field(cf.index)
		fieldName := cf.jsonName
		if prefix != "" {
			fieldName = prefix + "." + cf.jsonName
		}

		if cf.isStruct {
			validateStructValue(fv, fieldName, v)
			continue
		}
		if cf.isStructPtr {
			if !fv.IsNil() {
				validateStructValue(fv.Elem(), fieldName, v)
			}
			continue
		}
		if cf.isStructSlice {
			for idx := 0; idx < fv.Len(); idx++ {
				elem := fv.Index(idx)
				elemPrefix := fmt.Sprintf("%s[%d]", fieldName, idx)
				if elem.Kind() == reflect.Ptr {
					if !elem.IsNil() {
						validateStructValue(elem.Elem(), elemPrefix, v)
					}
				} else if elem.Kind() == reflect.Struct {
					validateStructValue(elem, elemPrefix, v)
				}
			}
			continue
		}

		for _, r := range cf.rules {
			if msg := evalCompiledRule(fv, r); msg != "" {
				v.AddError(fieldName, msg)
				break
			}
		}
	}
}

func getCompiledFields(t reflect.Type) []compiledField {
	structCacheMu.RLock()
	cached, ok := structCache[t]
	structCacheMu.RUnlock()
	if ok {
		return cached
	}

	compiled := make([]compiledField, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}

		jsonName := sf.Name
		if tag := sf.Tag.Get("json"); tag != "" && tag != "-" {
			name, _, _ := strings.Cut(tag, ",")
			if name != "" {
				jsonName = name
			}
		}

		if sf.Type.Kind() == reflect.Struct {
			compiled = append(compiled, compiledField{
				index:    i,
				jsonName: jsonName,
				isStruct: true,
			})
			continue
		}
		if sf.Type.Kind() == reflect.Ptr && sf.Type.Elem().Kind() == reflect.Struct {
			compiled = append(compiled, compiledField{
				index:       i,
				jsonName:    jsonName,
				isStructPtr: true,
			})
			continue
		}
		if sf.Type.Kind() == reflect.Slice {
			elemType := sf.Type.Elem()
			if elemType.Kind() == reflect.Struct || (elemType.Kind() == reflect.Ptr && elemType.Elem().Kind() == reflect.Struct) {
				compiled = append(compiled, compiledField{
					index:         i,
					jsonName:      jsonName,
					isStructSlice: true,
				})
				continue
			}
		}

		vtag := sf.Tag.Get("validate")
		if vtag == "" || vtag == "-" {
			continue
		}
		rules := parseValidateTag(vtag)
		if len(rules) > 0 {
			compiled = append(compiled, compiledField{
				index:    i,
				jsonName: jsonName,
				rules:    rules,
			})
		}
	}

	structCacheMu.Lock()
	structCache[t] = compiled
	structCacheMu.Unlock()
	return compiled
}

func parseValidateTag(tag string) []fieldRule {
	parts := strings.Split(tag, ",")
	rules := make([]fieldRule, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		key, val, hasVal := strings.Cut(p, "=")
		switch key {
		case "required", "email", "url", "uuid", "ip", "json", "alpha", "alphanumeric":
			rules = append(rules, fieldRule{kind: key})
		case "min", "max":
			if hasVal {
				if n, err := strconv.Atoi(val); err == nil {
					rules = append(rules, fieldRule{kind: key, intVal: n})
				}
			}
		case "oneof":
			if hasVal {
				opts := strings.Fields(val)
				rules = append(rules, fieldRule{kind: "oneof", oneOf: opts})
			}
		}
	}
	return rules
}

func evalCompiledRule(fv reflect.Value, r fieldRule) string {
	switch fv.Kind() {
	case reflect.String:
		s := fv.String()
		switch r.kind {
		case "required":
			return Required(s)()
		case "email":
			return Email(s)()
		case "url":
			return URL(s)()
		case "uuid":
			return UUID(s)()
		case "ip":
			return IP(s)()
		case "json":
			return JSON(s)()
		case "alpha":
			return Alpha(s)()
		case "alphanumeric":
			return Alphanumeric(s)()
		case "min":
			if s != "" && utf8.RuneCountInString(s) < r.intVal {
				return fmt.Sprintf("must be at least %d characters", r.intVal)
			}
		case "max":
			if utf8.RuneCountInString(s) > r.intVal {
				return fmt.Sprintf("must be at most %d characters", r.intVal)
			}
		case "oneof":
			if s != "" {
				return OneOf(s, r.oneOf...)()
			}
		}

	case reflect.Int, reflect.Int32, reflect.Int64:
		n := fv.Int()
		switch r.kind {
		case "required":
			if n == 0 {
				return "is required"
			}
		case "min":
			if n < int64(r.intVal) {
				return fmt.Sprintf("must be at least %d", r.intVal)
			}
		case "max":
			if n > int64(r.intVal) {
				return fmt.Sprintf("must be at most %d", r.intVal)
			}
		}

	case reflect.Uint, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n := fv.Uint()
		switch r.kind {
		case "required":
			if n == 0 {
				return "is required"
			}
		case "min":
			if r.intVal > 0 && n < uint64(r.intVal) {
				return fmt.Sprintf("must be at least %d", r.intVal)
			}
		case "max":
			if r.intVal >= 0 && n > uint64(r.intVal) {
				return fmt.Sprintf("must be at most %d", r.intVal)
			}
		}

	case reflect.Float32, reflect.Float64:
		n := fv.Float()
		switch r.kind {
		case "required":
			if n == 0 {
				return "is required"
			}
		case "min":
			if n < float64(r.intVal) {
				return fmt.Sprintf("must be at least %d", r.intVal)
			}
		case "max":
			if n > float64(r.intVal) {
				return fmt.Sprintf("must be at most %d", r.intVal)
			}
		}

	case reflect.Slice:
		ln := fv.Len()
		switch r.kind {
		case "required", "min":
			min := 1
			if r.kind == "min" {
				min = r.intVal
			}
			if ln < min {
				return fmt.Sprintf("must contain at least %d item(s)", min)
			}
		case "max":
			if ln > r.intVal {
				return fmt.Sprintf("must contain at most %d item(s)", r.intVal)
			}
		}
	}
	return ""
}
