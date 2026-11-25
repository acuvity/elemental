// Copyright 2019 Aporeto Inc.
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//     http://www.apache.org/licenses/LICENSE-2.0
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"embed"
	"fmt"
	"os"
	"path"
	"reflect"
	"sort"
	"strings"
	"text/template"

	"go.acuvity.ai/regolithe/spec"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

//go:embed templates
var f embed.FS

// An Enum represents an enum.
type Enum struct {
	Type          string
	Values        map[string]string
	AttributeName string
}

func makeTemplate(p string) (*template.Template, error) {

	data, err := f.ReadFile(p)
	if err != nil {
		return nil, err
	}

	return template.New(path.Base(p)).Funcs(functions).Parse(string(data))
}

func writeFile(path string, data []byte) error {

	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("unable to write file: %s", f.Name())
	}

	// #nosec G307
	defer f.Close() // nolint: errcheck
	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("unable to write file: %s", f.Name())
	}

	return nil
}
func attributeTypeConverter(typ spec.AttributeType, subtype string) (string, string) {

	switch typ {

	case spec.AttributeTypeString, spec.AttributeTypeEnum:
		return "string", ""

	case spec.AttributeTypeFloat:
		return "float64", ""

	case spec.AttributeTypeBool:
		return "bool", ""

	case spec.AttributeTypeInt:
		return "int", ""

	case spec.AttributeTypeTime:
		return "time.Time", "time"

	case spec.AttributeTypeList:
		// @TODO: pass subtype as a spec.AttributeType so we can make a recursive call here.
		if subtype == "" || subtype == "object" {
			return "[]any", ""
		}
		if subtype == string(spec.AttributeTypeInt) {
			return "[]int", ""
		}
		if subtype == string(spec.AttributeTypeBool) {
			return "[]bool", ""
		}
		if subtype == string(spec.AttributeTypeFloat) {
			return "[]float64", ""
		}
		if subtype == string(spec.AttributeTypeTime) {
			return "[]time.Time", "time"
		}
		return "[]" + subtype, ""

	default:
		return "any", ""
	}
}

func attributeNameConverter(attrName string) string {

	return cases.Title(language.Und, cases.NoLower).String(attrName)
}

func attrToType(set spec.SpecificationSet, shadow bool, attr *spec.Attribute) string {

	var pointer string
	if mode, ok := attr.Extensions["refMode"]; ok && mode == "pointer" {
		pointer = "*"
	}

	var pointerShadow string
	if shadow {
		pointerShadow = "*"
	}

	var convertedType string
	switch attr.Type {
	case spec.AttributeTypeRef:

		remoteSpec := set.Specification(attr.SubType)
		if remoteSpec == nil {
			panic(fmt.Sprintf("unable to find ref subtype '%s' for attr '%s'\n", attr.SubType, attr.Name))
		}
		convertedType = pointerShadow + pointer + remoteSpec.Model().EntityName
	case spec.AttributeTypeRefList:
		remoteSpec := set.Specification(attr.SubType)
		if remoteSpec == nil {
			panic(fmt.Sprintf("unable to find refList subtype '%s' for attr '%s'\n", attr.SubType, attr.Name))
		}
		if remoteSpec.Model().Detached {
			convertedType = pointerShadow + "[]" + pointer + remoteSpec.Model().EntityName
		} else {
			convertedType = pointerShadow + pointer + remoteSpec.Model().EntityNamePlural + "List"
		}
	case spec.AttributeTypeRefMap:
		remoteSpec := set.Specification(attr.SubType)
		if remoteSpec == nil {
			panic(fmt.Sprintf("unable to find refMap subtype '%s' for attr '%s'\n", attr.SubType, attr.Name))
		}
		convertedType = pointerShadow + "map[string]" + pointer + remoteSpec.Model().EntityName
	default:
		convertedType = pointerShadow + attr.ConvertedType
	}

	if strings.HasPrefix(convertedType, "**") {
		convertedType = convertedType[1:]
	}

	return convertedType
}

func attrToField(set spec.SpecificationSet, shadow bool, attr *spec.Attribute) string {

	exposedName := attr.Name
	if attr.ExposedName != "" {
		exposedName = attr.ExposedName
	}

	json := exposedName
	msgpack := exposedName
	bson := strings.ToLower(attr.Name)

	if extname, ok := attr.Extensions["bson_name"].(string); ok {
		bson = extname
	}

	if !attr.Exposed {
		json = "-"
		msgpack = "-"
	}

	if attr.Exposed && (attr.OmitEmpty || shadow) {
		json += ",omitempty"
		msgpack += ",omitempty"
	}

	if !attr.Stored {
		bson = "-"
	} else if attr.Identifier {
		bson = "-"
	} else if shadow || attr.OmitEmpty {
		bson += ",omitempty"
	}

	descLines := strings.Split(attr.Description, "\n")
	for i := range len(descLines) {
		descLines[i] = "// " + descLines[i]
	}

	convertedType := attrToType(set, shadow, attr)

	return fmt.Sprintf(
		"%s\n    %s %s `json:\"%s\" msgpack:\"%s\" bson:\"%s\" mapstructure:\"%s,omitempty\"`\n\n",
		strings.Join(descLines, "\n"),
		attr.ConvertedName,
		convertedType,
		json,
		msgpack,
		bson,
		strings.Replace(json, ",omitempty", "", 1),
	)
}

func attrToMongoField(set spec.SpecificationSet, shadow bool, attr *spec.Attribute) string {

	if !attr.Stored {
		panic(fmt.Sprintf("cannot use attrToMongoField on a non stored attribute: %s", attr.Name))
	}

	bson := strings.ToLower(attr.Name)

	if extname, ok := attr.Extensions["bson_name"].(string); ok {
		bson = extname
	}

	if attr.Identifier {
		bson = "_id,omitempty"
	} else if shadow || attr.OmitEmpty {
		bson += ",omitempty"
	}

	var convertedType string

	if attr.Identifier {
		convertedType = "bson.ObjectId"
	} else {
		convertedType = attrToType(set, shadow, attr)
	}

	return fmt.Sprintf(
		"%s %s `bson:\"%s\"`",
		attr.ConvertedName,
		convertedType,
		bson,
	)
}

func attrBSONFieldName(attr *spec.Attribute) string {

	if !attr.Stored {
		panic(fmt.Sprintf("cannot use attrBSONFieldName on a non-stored attribute: %s", attr.Name))
	}

	if attr.Identifier {
		return "_id"
	}

	if override, ok := attr.Extensions["bson_name"].(string); ok {
		return override
	}

	return strings.ToLower(attr.Name)
}

func escapeBackticks(str string) string {
	return strings.ReplaceAll(str, "`", "`+\"`\"+`")
}

func buildEnums(s spec.Specification, version string) []Enum {

	var enums []Enum // nolint
	attributes := s.Attributes(version)

	for _, attr := range attributes {

		if attr.Type != spec.AttributeTypeEnum {
			continue
		}

		attr.ConvertedType = fmt.Sprintf("%s%sValue", s.Model().EntityName, attr.ConvertedName)

		values := map[string]string{}
		for _, v := range attr.AllowedChoices {
			k := fmt.Sprintf("%s%s%s", s.Model().EntityName, attr.ConvertedName, v)
			values[k] = v
		}

		enums = append(enums, Enum{
			Type:          attr.ConvertedType,
			Values:        values,
			AttributeName: attr.Name,
		})
	}

	return enums
}

func shouldGenerateGetter(attr *spec.Attribute, publicMode bool) bool {

	if publicMode {
		return attr.Getter && attr.Exposed
	}

	return attr.Getter
}

func shouldGenerateSetter(attr *spec.Attribute, publicMode bool) bool {

	if publicMode {
		return attr.Setter && attr.Exposed
	}

	return attr.Setter
}

func shouldWriteInitializer(s spec.Specification, attrConvertedName string, version string, publicMode bool) bool {

	if !publicMode {
		return true
	}

	var attr *spec.Attribute
	for _, a := range s.Attributes(version) {
		if a.ConvertedName == attrConvertedName {
			attr = a
			break
		}
	}

	return attr.Exposed
}

func shouldWriteAttributeMap(attr *spec.Attribute, publicMode bool) bool {

	if publicMode {
		return attr.Exposed
	}

	return true
}

func shouldRegisterSpecification(s spec.Specification, publicMode bool) bool {

	if s.Model().Detached {
		return false
	}

	if publicMode {
		return !s.Model().Private && !s.Model().Undocumented
	}

	return true
}

func shouldRegisterRelationship(set spec.SpecificationSet, entityName string, publicMode bool) bool {

	var s spec.Specification
	for _, i := range set.Specifications() {
		if i.Model().EntityName == entityName {
			s = i
		}
	}

	if s.Model().Detached {
		return false
	}

	if publicMode {
		return !s.Model().Private && !s.Model().Undocumented
	}

	return true
}

func shouldRegisterInnerRelationship(set spec.SpecificationSet, restName string, publicMode bool) bool {

	s := set.Specification(restName)

	if s.Model().Detached {
		return false
	}

	if publicMode {
		return !s.Model().Private && !s.Model().Undocumented
	}

	return true
}

func writeInitializer(set spec.SpecificationSet, s spec.Specification, attr *spec.Attribute) string {

	if attr.Initializer == "" &&
		attr.DefaultValue == nil &&
		attr.Type != spec.AttributeTypeList &&
		attr.Type != spec.AttributeTypeRef &&
		attr.Type != spec.AttributeTypeRefList &&
		attr.Type != spec.AttributeTypeRefMap {
		return ""
	}

	if ok1, ok2 := attr.Extensions["noInit"].(bool); ok2 && ok1 {
		return ""
	}

	return fmt.Sprintf("%s: %s,", attr.ConvertedName, writeDefaultValue(set, s, attr))
}

func writeDefaultValue(set spec.SpecificationSet, s spec.Specification, attr *spec.Attribute) string {

	if attr.Initializer != "" {
		return attr.Initializer
	}

	var pointer string
	var ref string
	if mode, ok := attr.Extensions["refMode"]; ok && mode == "pointer" {
		pointer = "*"
		ref = "New"
	}

	switch attr.Type {

	case spec.AttributeTypeList:
		if attr.DefaultValue == nil {
			return ref + attr.ConvertedType + "{}"
		}

	case spec.AttributeTypeRef:
		return ref + set.Specification(attr.SubType).Model().EntityName + "()"

	case spec.AttributeTypeRefList:
		remoteSpec := set.Specification(attr.SubType)
		if remoteSpec.Model().Detached {
			return "[]" + pointer + remoteSpec.Model().EntityName + "{}"
		}
		return pointer + remoteSpec.Model().EntityNamePlural + "List{}"

	case spec.AttributeTypeRefMap:
		return "map[string]" + pointer + set.Specification(attr.SubType).Model().EntityName + "{}"
	}

	var prefix string
	if attr.Type == spec.AttributeTypeEnum {
		prefix = s.Model().EntityName + attr.ConvertedName
	}

	return crawl(reflect.ValueOf(attr.DefaultValue), prefix)
}

func crawl(val reflect.Value, prefix string) string {

	switch val.Kind() {

	case reflect.Bool:
		if val.Bool() {
			return "true"
		}
		return "false"

	case reflect.String:
		if prefix != "" {
			return fmt.Sprintf(`%s%s`, prefix, val.String())
		}
		return fmt.Sprintf(`"%s"`, val.String())

	case reflect.Int, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Int8:
		return fmt.Sprintf(`%d`, val.Int())

	case reflect.Float32, reflect.Float64:
		return fmt.Sprintf(`%f`, val.Float())

		// case reflect.Map:

	case reflect.Slice:

		out := "[]" + val.Index(0).Elem().Kind().String() + "{\n"
		for i := range val.Len() {
			out += fmt.Sprintf("%s,\n", crawl(val.Index(i).Elem(), prefix))
		}
		out += "}"

		return out
	}

	return ""
}

func sortAttributes(attrs []*spec.Attribute) []*spec.Attribute {

	out := make([]*spec.Attribute, len(attrs))
	copy(out, attrs)

	sort.Slice(out, func(i int, j int) bool {
		return out[i].Name < out[j].Name
	})

	return out
}

func sortIndexes(indexes [][]string) [][]string {

	out := make([][]string, len(indexes))
	copy(out, indexes)

	sort.Slice(out, func(i int, j int) bool {
		return sortSlices(out[i], out[j], 0)
	})

	return out
}

func sortSlices(a, b []string, ind int) bool {

	if a[ind] == b[ind] {
		if len(a)-1 < ind+1 {
			return true
		}

		if len(b)-1 < ind+1 {
			return false
		}

		return sortSlices(a, b, ind+1)
	}

	return a[ind] < b[ind]
}

func modelCommentFlags(exts map[string]any) []string {

	if exts == nil || exts["commentFlags"] == nil {
		return nil
	}

	flags, ok := exts["commentFlags"].([]any)
	if !ok {
		panic(fmt.Sprintf("commentFlags must be a []any, but got %T", exts["commentFlags"]))
	}

	if len(flags) == 0 {
		return nil
	}

	out := make([]string, len(flags))
	for i, item := range flags {
		str, ok := item.(string)
		if !ok {
			panic(fmt.Sprintf("content of commentFlags must be strings. got %T", str))
		}
		str = strings.TrimSpace(str)
		str = strings.TrimPrefix(str, "//")
		str = strings.TrimSpace(str)

		out[i] = str
	}

	return out
}

func constraintKeys(attr *spec.Attribute) []string {

	var keys []string

	if attr.Required {
		keys = append(keys, "required")
	}
	if len(attr.Validations) > 0 {
		keys = append(keys, "validations")
	}
	if attr.AllowedChars != "" {
		keys = append(keys, "allowed_chars")
	}
	// allowed_choices defines the type of an enum, not a constraint.
	if len(attr.AllowedChoices) > 0 && attr.Type != spec.AttributeTypeEnum {
		keys = append(keys, "allowed_choices")
	}
	if attr.MaxLength > 0 {
		keys = append(keys, "max_length")
	}
	if attr.MinLength > 0 {
		keys = append(keys, "min_length")
	}
	if attr.MaxValue > 0 {
		keys = append(keys, "max_value")
	}
	if attr.MinValue > 0 {
		keys = append(keys, "min_value")
	}

	return keys
}

// ignoredConstraints returns the constraints of a non exposed attribute: they are never validated.
func ignoredConstraints(attr *spec.Attribute) []string {

	if attr.Exposed {
		return nil
	}

	return constraintKeys(attr)
}

func hasTransientConstraints(attr *spec.Attribute) bool {
	return attr.Exposed && attr.Transient && len(constraintKeys(attr)) > 0
}

func hasTransientValueConstraints(attr *spec.Attribute) bool {

	if !hasTransientConstraints(attr) {
		return false
	}

	for _, k := range constraintKeys(attr) {
		if k != "required" {
			return true
		}
	}

	return false
}

func isRefAttribute(attr *spec.Attribute) bool {
	return attr.Type == spec.AttributeTypeRef ||
		attr.Type == spec.AttributeTypeRefList ||
		attr.Type == spec.AttributeTypeRefMap
}

func needsTransientValidation(set spec.SpecificationSet, restName string) bool {
	return needsTransientValidationIn(set, restName, map[string]struct{}{})
}

func needsTransientValidationIn(set spec.SpecificationSet, restName string, visited map[string]struct{}) bool {

	if _, ok := visited[restName]; ok {
		return false
	}
	visited[restName] = struct{}{}

	s := set.Specification(restName)
	if s == nil {
		return false
	}

	for _, attr := range s.Attributes(s.LatestAttributesVersion()) {

		if hasTransientConstraints(attr) {
			return true
		}

		if attr.Exposed && !attr.Transient && isRefAttribute(attr) &&
			needsTransientValidationIn(set, attr.SubType, visited) {
			return true
		}
	}

	return false
}

func refNeedsTransientValidation(set spec.SpecificationSet, attr *spec.Attribute) bool {
	return attr.Exposed && !attr.Transient && isRefAttribute(attr) && needsTransientValidation(set, attr.SubType)
}

func verifyAttributeConstraints(s spec.Specification) []string {

	var msgs []string

	for _, attr := range s.Attributes(s.LatestAttributesVersion()) {

		keys := ignoredConstraints(attr)
		if len(keys) == 0 {
			continue
		}

		msgs = append(msgs, fmt.Sprintf(
			"%s.spec: attribute '%s' is not exposed but defines %s which are never validated: remove them or make it exposed",
			s.Model().RestName,
			attr.Name,
			strings.Join(keys, ", "),
		))
	}

	return msgs
}

func verifySpecificationSet(set spec.SpecificationSet) error {

	msgs := make([]string, 0, len(set.Specifications()))
	for _, s := range set.Specifications() {
		msgs = append(msgs, verifyAttributeConstraints(s)...)
	}

	if len(msgs) == 0 {
		return nil
	}

	sort.Strings(msgs)

	// The trailing newline is intentional: the error is printed as is by the command.
	return fmt.Errorf( //nolint:staticcheck
		"found %d attribute(s) with constraints that would be silently ignored:\n  - %s\n",
		len(msgs),
		strings.Join(msgs, "\n  - "),
	)
}
