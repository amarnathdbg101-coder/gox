package envx

import (
	"fmt"
	"os"
	"reflect"
	"strings"
)

// Dump inspects a config struct and returns a formatted string representation with all Secret fields safely redacted.
// Ideal for secure startup diagnostics and configuration auditing.
func Dump(target any) string {
	rv := reflect.ValueOf(target)
	if rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return "<nil>"
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return fmt.Sprintf("%v", target)
	}

	var sb strings.Builder
	sb.WriteString("Configuration Dump:\n")
	dumpRecursive(rv, "", &sb)
	return sb.String()
}

func dumpRecursive(rv reflect.Value, prefix string, sb *strings.Builder) {
	st := rv.Type()
	for i := 0; i < st.NumField(); i++ {
		sf := st.Field(i)
		fv := rv.Field(i)

		if !sf.IsExported() {
			continue
		}

		if fv.Kind() == reflect.Struct && sf.Type != secretType {
			subPrefix := prefix + sf.Tag.Get("envPrefix")
			dumpRecursive(fv, subPrefix, sb)
			continue
		}

		envKey, _ := parseEnvTag(sf.Tag.Get("env"))
		if envKey == "" {
			envKey = sf.Name
		}
		fullKey := prefix + envKey

		valStr := fmt.Sprintf("%v", fv.Interface())
		if sf.Type == secretType {
			valStr = "[REDACTED]"
		}

		sb.WriteString(fmt.Sprintf("  %s = %s\n", fullKey, valStr))
	}
}

// CheckRequired scans a config struct and returns a list of missing required environment variable keys.
// Useful for health check endpoints or pre-flight checks.
func CheckRequired(target any, opts ...Option) []string {
	cfg := buildOptions(opts...)
	rv := reflect.ValueOf(target)
	if rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return nil
	}

	var missing []string
	checkRequiredRecursive(rv, cfg.prefix, osLookup, &missing)
	return missing
}

func osLookup(key string) (string, bool) {
	return os.LookupEnv(key)
}

func checkRequiredRecursive(sv reflect.Value, prefix string, lookup lookupFunc, missing *[]string) {
	st := sv.Type()

	for i := 0; i < st.NumField(); i++ {
		sf := st.Field(i)
		fv := sv.Field(i)

		if !fv.CanSet() {
			continue
		}

		if fv.Kind() == reflect.Struct && sf.Type != secretType {
			subPrefix := prefix + sf.Tag.Get("envPrefix")
			checkRequiredRecursive(fv, subPrefix, lookup, missing)
			continue
		}

		envKey, required := parseEnvTag(sf.Tag.Get("env"))
		if envKey == "" {
			continue
		}
		if sf.Tag.Get("required") == "true" {
			required = true
		}

		if !required {
			continue
		}

		fullKey := prefix + envKey
		raw, exists := lookup(fullKey)
		if !exists || raw == "" {
			if _, hasDef := sf.Tag.Lookup("default"); !hasDef {
				*missing = append(*missing, fullKey)
			}
		}
	}
}
