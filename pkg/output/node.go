package output

import (
	"cmp"
	"encoding"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.yaml.in/yaml/v4"
)

// The YAML tags of the nodes built by hand.
const (
	tagNull   = "!!null"
	tagString = "!!str"
	tagMap    = "!!map"
	tagSeq    = "!!seq"
)

// The options a `yaml` struct tag can carry after the field name.
const (
	tagOptionOmitEmpty = "omitempty"
	tagOptionInline    = "inline"
)

// toNode converts a value into a YAML node tree. It mirrors what the YAML
// library does for structs, maps and sequences, with one difference:
// time.Duration values become readable strings. Everything else, including
// types with their own YAML or text marshaling, is delegated to the library.
func toNode(value any) (*yaml.Node, humane.Error) {
	if value == nil {
		return nullNode(), nil
	}

	return nodeOf(reflect.ValueOf(value))
}

// nodeOf converts one reflected value.
func nodeOf(value reflect.Value) (*yaml.Node, humane.Error) {
	if !value.IsValid() {
		return nullNode(), nil
	}

	if value.Type() == reflect.TypeFor[time.Duration]() {
		return stringNode(time.Duration(value.Int()).String()), nil
	}

	if marshalsItself(value) {
		return libraryNode(value)
	}

	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		return indirectNode(value)
	case reflect.Struct:
		return structNode(value)
	case reflect.Map:
		return mapNode(value)
	case reflect.Slice, reflect.Array:
		return sequenceNode(value)
	}

	return libraryNode(value)
}

// marshalsItself reports whether the YAML library has dedicated handling for
// the value that a field-by-field walk would bypass.
func marshalsItself(value reflect.Value) bool {
	if !value.CanInterface() {
		return false
	}

	if value.Kind() == reflect.Pointer && value.IsNil() {
		return false
	}

	switch value.Interface().(type) {
	case time.Time, yaml.Marshaler, encoding.TextMarshaler, yaml.Node, *yaml.Node:
		return true
	}

	return false
}

// libraryNode lets the YAML library encode the value.
func libraryNode(value reflect.Value) (*yaml.Node, humane.Error) {
	if !value.CanInterface() {
		return nullNode(), nil
	}

	node := &yaml.Node{}
	if encodeErr := node.Encode(value.Interface()); encodeErr != nil {
		return nil, humane.Wrap(
			encodeErr,
			fmt.Sprintf("A value of type %q could not be converted to YAML.", value.Type().String()),
			"Report this at https://github.com/spechtlabs/unifi-cli/issues with the command you ran; it is a bug in unifi-cli.",
		)
	}

	return node, nil
}

// indirectNode converts what a pointer or interface refers to.
func indirectNode(value reflect.Value) (*yaml.Node, humane.Error) {
	if value.IsNil() {
		return nullNode(), nil
	}

	return nodeOf(value.Elem())
}

// structNode converts a struct into a mapping, field by field in declaration
// order, honoring the `yaml` struct tags.
func structNode(value reflect.Value) (*yaml.Node, humane.Error) {
	node := &yaml.Node{Kind: yaml.MappingNode, Tag: tagMap}

	for index := range value.NumField() {
		field := value.Type().Field(index)
		if !field.IsExported() {
			continue
		}

		if fieldErr := appendField(node, field, value.Field(index)); fieldErr != nil {
			return nil, fieldErr
		}
	}

	return node, nil
}

// appendField adds one struct field to a mapping node.
func appendField(node *yaml.Node, field reflect.StructField, value reflect.Value) humane.Error {
	name, tagOptions := parseTag(field)
	if name == "-" {
		return nil
	}

	if slices.Contains(tagOptions, tagOptionOmitEmpty) && isEmpty(value) {
		return nil
	}

	child, childErr := nodeOf(value)
	if childErr != nil {
		return childErr
	}

	if slices.Contains(tagOptions, tagOptionInline) && child.Kind == yaml.MappingNode {
		node.Content = append(node.Content, child.Content...)

		return nil
	}

	node.Content = append(node.Content, stringNode(name), child)

	return nil
}

// parseTag returns a field's YAML name and tag options. A field without a
// name in its tag uses the lowercased field name, as the YAML library does.
func parseTag(field reflect.StructField) (string, []string) {
	parts := strings.Split(field.Tag.Get("yaml"), ",")

	name := parts[0]
	if name == "" {
		name = strings.ToLower(field.Name)
	}

	return name, parts[1:]
}

// isEmpty reports whether `omitempty` drops the value.
func isEmpty(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Map, reflect.Slice, reflect.Array, reflect.String:
		return value.Len() == 0
	}

	return value.IsZero()
}

// mapNode converts a map into a mapping with its keys in sorted order.
func mapNode(value reflect.Value) (*yaml.Node, humane.Error) {
	node := &yaml.Node{Kind: yaml.MappingNode, Tag: tagMap}

	keys := value.MapKeys()
	slices.SortFunc(keys, func(left reflect.Value, right reflect.Value) int {
		return cmp.Compare(fmt.Sprint(left.Interface()), fmt.Sprint(right.Interface()))
	})

	for _, key := range keys {
		keyNode, keyErr := nodeOf(key)
		if keyErr != nil {
			return nil, keyErr
		}

		valueNode, valueErr := nodeOf(value.MapIndex(key))
		if valueErr != nil {
			return nil, valueErr
		}

		node.Content = append(node.Content, keyNode, valueNode)
	}

	return node, nil
}

// sequenceNode converts a slice or array into a sequence.
func sequenceNode(value reflect.Value) (*yaml.Node, humane.Error) {
	node := &yaml.Node{Kind: yaml.SequenceNode, Tag: tagSeq}

	for index := range value.Len() {
		child, childErr := nodeOf(value.Index(index))
		if childErr != nil {
			return nil, childErr
		}

		node.Content = append(node.Content, child)
	}

	return node, nil
}

// nullNode returns the YAML null scalar.
func nullNode() *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tagNull, Value: "null"}
}

// stringNode returns a string scalar. The library quotes it on output when
// the plain form would read as another type.
func stringNode(text string) *yaml.Node {
	node := &yaml.Node{}
	node.SetString(text)

	return node
}
