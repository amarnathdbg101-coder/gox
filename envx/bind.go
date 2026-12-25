package envx

import (
	"encoding"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"
)

var (
	durationType = reflect.TypeOf(time.Duration(0))
	secretType   = reflect.TypeOf(Secret{})
	strSliceType = reflect.TypeOf([]string(nil))
)

type lookupFunc func(key string) (string, bool)

// BindMap populates target struct pointer fields from an in-memory map without reading or
// mutating global OS environment variables (ideal for tests and isolated configs).
func BindMap(target any, values map[string]string, opts ...Option) error {
	cfg := buildOptions(opts...)
	return bindStructWithLookup(target, cfg.prefix, func(key string) (string, bool) {
		if values == nil {
			return "", false
		}
		v, ok := values[key]
		return v, ok
	})
}

// GenerateTemplate inspects a config struct and writes a clean .env.example template to w.
func GenerateTemplate(target any, w io.Writer) error {
	rv := reflect.ValueOf(target)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return errors.New("envx: target must be a struct")
	}
	return generateTemplateRecursive(rv.Type(), "", w)
}

func generateTemplateRecursive(st reflect.Type, prefix string, w io.Writer) error {
	for i := 0; i < st.NumField(); i++ {
		sf := st.Field(i)
		if !sf.IsExported() {
			continue
		}

		if sf.Type.Kind() == reflect.Struct && sf.Type != secretType {
			subPrefix := prefix + sf.Tag.Get("envPrefix")
			if err := generateTemplateRecursive(sf.Type, subPrefix, w); err != nil {
				return err
			}
			continue
		}

		envKey, required := parseEnvTag(sf.Tag.Get("env"))
		if envKey == "" {
			continue
		}
		if sf.Tag.Get("required") == "true" {
			required = true
		}

		fullKey := prefix + envKey
		defVal := sf.Tag.Get("default")

		_, _ = fmt.Fprintf(w, "# Type: %s, Required: %v\n", sf.Type.Name(), required)
		if defVal != "" {
			_, _ = fmt.Fprintf(w, "%s=%s\n\n", fullKey, defVal)
		} else {
			_, _ = fmt.Fprintf(w, "%s=\n\n", fullKey)
		}
	}
	return nil
}

// bindStruct target struct pointer ke fields ko environment variables aur defaults se populate karta hai.
// Saare missing ya invalid fields ki errors ek saath return hoti hain (fail-fast report).
func bindStruct(target any, prefix string) error {
	return bindStructWithLookup(target, prefix, os.LookupEnv)
}

func bindStructWithLookup(target any, prefix string, lookup lookupFunc) error {
	rv := reflect.ValueOf(target)
	if rv.Kind() != reflect.Ptr || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return errors.New("envx: target must be a non-nil pointer to a struct")
	}

	var errs []error
	bindValue(rv.Elem(), prefix, lookup, &errs)
	return errors.Join(errs...)
}

// bindValue recursively struct aur nested structs ke exported fields bind karta hai.
func bindValue(sv reflect.Value, prefix string, lookup lookupFunc, errs *[]error) {
	st := sv.Type()

	for i := 0; i < st.NumField(); i++ {
		sf := st.Field(i)
		fv := sv.Field(i)

		// Unexported fields skip karein.
		if !fv.CanSet() {
			continue
		}

		// Nested struct handle karein (Secret ko chhodkar kyunki Secret bhi ek struct hai).
		if fv.Kind() == reflect.Struct && sf.Type != secretType {
			subPrefix := prefix + sf.Tag.Get("envPrefix")
			bindValue(fv, subPrefix, lookup, errs)
			continue
		}

		envKey, required := parseEnvTag(sf.Tag.Get("env"))
		if envKey == "" {
			continue
		}
		if sf.Tag.Get("required") == "true" {
			required = true
		}

		fullKey := prefix + envKey
		raw, exists := lookup(fullKey)
		if !exists || raw == "" {
			if def, hasDef := sf.Tag.Lookup("default"); hasDef {
				raw = def
				exists = true
			}
		}

		if !exists || raw == "" {
			if required {
				*errs = append(*errs, fmt.Errorf("envx: missing required variable %q (field %s)", fullKey, sf.Name))
			}
			continue
		}

		divider := sf.Tag.Get("envDivider")
		if err := setFieldWithDivider(fv, raw, divider); err != nil {
			*errs = append(*errs, fmt.Errorf("envx: invalid value for %q (field %s): %w", fullKey, sf.Name, err))
		}
	}
}

// parseEnvTag `env:"KEY,required"` jaise tag ko key aur required flag me todta hai.
func parseEnvTag(tag string) (string, bool) {
	if tag == "" || tag == "-" {
		return "", false
	}
	key, opts, hasOpts := strings.Cut(tag, ",")
	required := hasOpts && strings.Contains(opts, "required")
	return strings.TrimSpace(key), required
}

func setFieldWithDivider(fv reflect.Value, raw string, divider string) error {
	if divider == "" {
		divider = ","
	}

	if fv.Kind() == reflect.Map && fv.Type().Key().Kind() == reflect.String && fv.Type().Elem().Kind() == reflect.String {
		m := make(map[string]string)
		parts := splitBy(raw, divider)
		for _, p := range parts {
			k, v, ok := strings.Cut(p, ":")
			if ok {
				m[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
		fv.Set(reflect.ValueOf(m))
		return nil
	}

	if fv.Kind() == reflect.Slice {
		parts := splitBy(raw, divider)
		slice := reflect.MakeSlice(fv.Type(), 0, len(parts))
		for _, p := range parts {
			elem := reflect.New(fv.Type().Elem()).Elem()
			if err := setField(elem, p); err != nil {
				return err
			}
			slice = reflect.Append(slice, elem)
		}
		fv.Set(slice)
		return nil
	}

	return setField(fv, raw)
}

// setField string value ko reflect.Value ke exact type me convert karke assign karta hai.
func setField(fv reflect.Value, raw string) error {
	if tu, ok := fv.Addr().Interface().(encoding.TextUnmarshaler); ok {
		return tu.UnmarshalText([]byte(raw))
	}

	switch fv.Type() {
	case secretType:
		fv.Set(reflect.ValueOf(NewSecret(raw)))
		return nil
	case durationType:
		d, err := time.ParseDuration(strings.TrimSpace(raw))
		if err != nil {
			return err
		}
		fv.SetInt(int64(d))
		return nil
	case strSliceType:
		fv.Set(reflect.ValueOf(splitCSV(raw)))
		return nil
	}

	switch fv.Kind() {
	case reflect.String:
		fv.SetString(raw)
	case reflect.Int, reflect.Int32, reflect.Int64:
		v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, fv.Type().Bits())
		if err != nil {
			return err
		}
		fv.SetInt(v)
	case reflect.Uint, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v, err := strconv.ParseUint(strings.TrimSpace(raw), 10, fv.Type().Bits())
		if err != nil {
			return err
		}
		fv.SetUint(v)
	case reflect.Float32, reflect.Float64:
		v, err := strconv.ParseFloat(strings.TrimSpace(raw), fv.Type().Bits())
		if err != nil {
			return err
		}
		fv.SetFloat(v)
	case reflect.Bool:
		v, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			return err
		}
		fv.SetBool(v)
	default:
		return fmt.Errorf("unsupported field type %s", fv.Type())
	}
	return nil
}
