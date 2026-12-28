package config

import (
	"reflect"
	"strings"
	"unicode"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type fieldMerger interface {
	mergeMap(dst, src map[string]any)
}

func newFieldMerger(v any) fieldMerger {
	if pb, ok := v.(proto.Message); ok {
		return &protoFieldMerger{desc: pb.ProtoReflect().Descriptor()}
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return nil
	}
	t := rv.Type().Elem()
	if t.Kind() != reflect.Struct {
		return nil
	}
	return &structFieldMerger{typ: t}
}

type protoFieldMerger struct {
	desc protoreflect.MessageDescriptor
}

func (m *protoFieldMerger) mergeMap(dst, src map[string]any) {
	known := make(map[string]struct{})
	for i := 0; i < m.desc.Fields().Len(); i++ {
		f := m.desc.Fields().Get(i)
		protoName := string(f.Name())
		jsonName := f.JSONName()
		known[protoName] = struct{}{}
		known[jsonName] = struct{}{}

		srcVal, ok := pickAliasValue(src, protoName, jsonName)
		if !ok {
			continue
		}

		canonical := jsonName
		switch f.Kind() {
		case protoreflect.MessageKind:
			subSrc, ok := srcVal.(map[string]any)
			if !ok {
				dst[canonical] = cloneMergeValue(srcVal)
				break
			}
			subDst, _ := dst[canonical].(map[string]any)
			if subDst == nil {
				subDst = make(map[string]any)
			}
			child := &protoFieldMerger{desc: f.Message()}
			child.mergeMap(subDst, subSrc)
			dst[canonical] = subDst
		default:
			dst[canonical] = cloneMergeValue(srcVal)
		}
		clearAliasKeys(dst, canonical, protoName, jsonName)
	}
	for k, v := range src {
		if _, ok := known[k]; ok {
			continue
		}
		mergeUnknown(dst, k, v)
	}
}

type structFieldMerger struct {
	typ reflect.Type
}

func (m *structFieldMerger) mergeMap(dst, src map[string]any) {
	known := make(map[string]struct{})
	for i := 0; i < m.typ.NumField(); i++ {
		sf := m.typ.Field(i)
		if !sf.IsExported() {
			continue
		}
		tag, ok := jsonTagName(sf)
		if !ok {
			continue
		}
		aliases := structJSONAliases(tag)
		for _, a := range aliases {
			known[a] = struct{}{}
		}

		srcVal, ok := pickAliasValues(src, aliases)
		if !ok {
			continue
		}

		if sf.Type.Kind() == reflect.Struct {
			subSrc, ok := srcVal.(map[string]any)
			if !ok {
				dst[tag] = cloneMergeValue(srcVal)
				clearAliasKeys(dst, tag, aliases...)
				continue
			}
			subDst, _ := dst[tag].(map[string]any)
			if subDst == nil {
				subDst = make(map[string]any)
			}
			child := &structFieldMerger{typ: sf.Type}
			child.mergeMap(subDst, subSrc)
			dst[tag] = subDst
			clearAliasKeys(dst, tag, aliases...)
			continue
		}
		if sf.Type.Kind() == reflect.Pointer && sf.Type.Elem().Kind() == reflect.Struct {
			subSrc, ok := srcVal.(map[string]any)
			if !ok {
				dst[tag] = cloneMergeValue(srcVal)
				clearAliasKeys(dst, tag, aliases...)
				continue
			}
			subDst, _ := dst[tag].(map[string]any)
			if subDst == nil {
				subDst = make(map[string]any)
			}
			child := &structFieldMerger{typ: sf.Type.Elem()}
			child.mergeMap(subDst, subSrc)
			dst[tag] = subDst
			clearAliasKeys(dst, tag, aliases...)
			continue
		}
		dst[tag] = cloneMergeValue(srcVal)
		clearAliasKeys(dst, tag, aliases...)
	}
	for k, v := range src {
		if _, ok := known[k]; ok {
			continue
		}
		mergeUnknown(dst, k, v)
	}
}

func jsonTagName(sf reflect.StructField) (string, bool) {
	raw := sf.Tag.Get("json")
	if raw == "" || raw == "-" {
		return "", false
	}
	name, _, _ := strings.Cut(raw, ",")
	if name == "" {
		name = sf.Name
	}
	return name, true
}

func structJSONAliases(jsonName string) []string {
	aliases := []string{jsonName}
	if camel := snakeToLowerCamel(jsonName); camel != jsonName {
		aliases = append(aliases, camel)
	}
	return aliases
}

func pickAliasValue(m map[string]any, names ...string) (any, bool) {
	return pickAliasValues(m, names)
}

func pickAliasValues(m map[string]any, names []string) (any, bool) {
	var (
		val   any
		found bool
	)
	for _, name := range names {
		if v, ok := m[name]; ok {
			val = v
			found = true
		}
	}
	return val, found
}

func clearAliasKeys(dst map[string]any, keep string, aliases ...string) {
	for _, name := range aliases {
		if name != keep {
			delete(dst, name)
		}
	}
}

func mergeUnknown(dst map[string]any, key string, value any) {
	if srcMap, ok := value.(map[string]any); ok {
		dstMap, _ := dst[key].(map[string]any)
		if dstMap != nil {
			mergeMap(dstMap, srcMap)
			return
		}
	}
	dst[key] = cloneMergeValue(value)
}

func snakeToLowerCamel(s string) string {
	if !strings.Contains(s, "_") {
		return s
	}
	var b strings.Builder
	upper := false
	for i, r := range s {
		if r == '_' {
			upper = true
			continue
		}
		if upper && i > 0 {
			b.WriteRune(unicode.ToUpper(r))
			upper = false
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func scanFromSources(c *config, v any, merger fieldMerger) error {
	merged := make(map[string]any)
	for _, src := range c.opts.sources {
		kvs, err := src.Load()
		if err != nil {
			return err
		}
		for _, kv := range kvs {
			next := make(map[string]any)
			if err := c.opts.decoder(kv, next); err != nil {
				return err
			}
			srcMap, ok := convertMap(next).(map[string]any)
			if !ok {
				continue
			}
			merger.mergeMap(merged, srcMap)
		}
	}
	if err := c.opts.resolver(merged); err != nil {
		return err
	}
	data, err := marshalJSON(convertMap(merged))
	if err != nil {
		return err
	}
	return unmarshalJSON(data, v)
}
