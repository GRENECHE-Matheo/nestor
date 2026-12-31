package projects

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/docker/go-units"
	"go.yaml.in/yaml/v4"

	kit "kit.getarcane.app"
)

type (
	// ScalarEdit replaces a span of YAML source; an empty span inserts Text and empty Text deletes the span.
	ScalarEdit struct {
		Text       []byte
		Start, End int
	}

	// ResourceLimits are a service's limits as Compose writes them, such as "512m" and "1.5"; empty removes one.
	ResourceLimits struct {
		Memory string
		CPUs   string
	}
)

// NewScalarEdit locates node's single-line scalar text in source so it can be
// replaced without re-encoding, which would drop comments and formatting.
func NewScalarEdit(source []byte, node *yaml.Node, value string) (ScalarEdit, error) {
	const lineBreaks = "\r\n\u0085\u2028\u2029"
	start := len(source) - len(bytes.TrimPrefix(source, []byte("\xEF\xBB\xBF")))
	for line, column := 1, 1; line < node.Line || (line == node.Line && column < node.Column); column++ {
		if start >= len(source) {
			return ScalarEdit{}, errors.New("scalar position is outside the YAML source")
		}
		r, size := utf8.DecodeRune(source[start:])
		start += size
		if r == '\r' && bytes.HasPrefix(source[start:], []byte("\n")) {
			start++
		}
		if strings.ContainsRune(lineBreaks, r) {
			line, column = line+1, 0
		}
	}
	// The shortest same-line span that decodes to the parsed value is the scalar's source text, including tags and escapes.
	found := false
	end := start
	for !found && end < len(source) {
		r, size := utf8.DecodeRune(source[end:])
		if strings.ContainsRune(lineBreaks, r) {
			break
		}
		end += size
		var decoded string
		found = yaml.Unmarshal(source[start:end], &decoded) == nil && decoded == node.Value
	}
	if !found {
		return ScalarEdit{}, fmt.Errorf("scalar on line %d must be a single-line value", node.Line)
	}
	text, err := yaml.Marshal(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Style: node.Style, Value: value})
	if err != nil || bytes.ContainsAny(bytes.TrimSuffix(text, []byte("\n")), "\r\n") {
		return ScalarEdit{}, fmt.Errorf("%s cannot be written as a single-line scalar", value)
	}
	return ScalarEdit{Start: start, End: end, Text: bytes.TrimSuffix(text, []byte("\n"))}, nil
}

// ApplyScalarEdits splices non-overlapping edits into a copy of source.
func ApplyScalarEdits(source []byte, edits []ScalarEdit) []byte {
	updated := slices.Clone(source)
	// Splice from the end so earlier spans keep their offsets; at one offset, the wider span goes first so an insertion lands before it.
	for _, edit := range slices.SortedFunc(slices.Values(edits), func(a, b ScalarEdit) int { return cmp.Or(b.Start-a.Start, b.End-a.End) }) {
		updated = slices.Concat(updated[:edit.Start], edit.Text, updated[edit.End:])
	}
	return updated
}

// SetServiceResourceLimits writes a service's memory and CPU limits in place, keeping comments and layout.
// A limit already under deploy.resources.limits is changed there; a new one is added as mem_limit or cpus.
func SetServiceResourceLimits(source []byte, service string, limits ResourceLimits) ([]byte, error) {
	var document yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(source))
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("parse Compose source: %w", err)
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("resource limits can only be written to a single YAML document")
	}
	if len(document.Content) != 1 {
		return nil, errors.New("Compose source must contain a mapping") //nolint:staticcheck // Matches the other Compose edit errors.
	}
	_, services := mappingEntry(document.Content[0], "services")
	serviceKey, serviceNode := mappingEntry(services, service)
	if serviceKey == nil {
		return nil, fmt.Errorf("service %s is not in the main Compose file; set its limits where it is defined", service)
	}
	if serviceNode.Kind != yaml.MappingNode || serviceNode.Style&yaml.FlowStyle != 0 || len(serviceNode.Content) == 0 {
		return nil, fmt.Errorf("service %s must be written as an indented block to add limits; change them in the Compose file", service)
	}
	_, deploy := mappingEntry(serviceNode, "deploy")
	_, resources := mappingEntry(deploy, "resources")
	_, deployLimits := mappingEntry(resources, "limits")
	newline := kit.Ternary(bytes.Contains(source, []byte("\r\n")), "\r\n", "\n")

	var edits []ScalarEdit
	var added strings.Builder
	indent := strings.Repeat(" ", serviceNode.Content[0].Column-1)
	for _, field := range []struct{ key, nested, value string }{
		{key: "mem_limit", nested: "memory", value: limits.Memory},
		{key: "cpus", nested: "cpus", value: limits.CPUs},
	} {
		found := false
		for _, place := range []struct {
			node *yaml.Node
			key  string
		}{{node: serviceNode, key: field.key}, {node: deployLimits, key: field.nested}} {
			key, value := mappingEntry(place.node, place.key)
			if key == nil {
				continue
			}
			found = true
			if field.value != "" && value.Value == field.value {
				continue // Unchanged: left exactly as written.
			}
			edit, err := limitEdit(source, key, value, field.value)
			if err != nil {
				return nil, err
			}
			edits = append(edits, edit)
		}
		if !found && field.value != "" {
			added.WriteString(indent + field.key + ": " + field.value + newline)
		}
	}
	if added.Len() > 0 {
		start := lineOffset(source, serviceNode.Content[0].Line)
		edits = append(edits, ScalarEdit{Text: []byte(added.String()), Start: start, End: start})
	}
	swapEdit, err := memorySwapEdit(source, serviceNode, deployLimits, limits.Memory)
	if err != nil {
		return nil, err
	}
	if swapEdit != nil {
		edits = append(edits, *swapEdit)
	}
	return ApplyScalarEdits(source, edits), nil
}

// SetsServiceFields tells whether a Compose file says something about these fields of a service, or takes the service from
// somewhere else.
func SetsServiceFields(source []byte, service string, fields ...string) (bool, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(source))
	for {
		var document yaml.Node
		if err := decoder.Decode(&document); errors.Is(err, io.EOF) {
			return false, nil
		} else if err != nil {
			return false, fmt.Errorf("parse Compose source: %w", err)
		}
		if len(document.Content) != 1 {
			continue
		}
		included, _ := mappingEntry(document.Content[0], "include")
		_, services := mappingEntry(document.Content[0], "services")
		merged, _ := mappingEntry(services, "<<")
		if included != nil || merged != nil {
			return true, nil
		}
		_, node := mappingEntry(services, service)
		for _, field := range slices.Concat(fields, []string{"extends", "<<"}) {
			if key, _ := mappingEntry(node, field); key != nil {
				return true, nil
			}
		}
	}
}

// memorySwapEdit preserves an explicit swap allowance when the RAM limit changes.
func memorySwapEdit(source []byte, service, deployLimits *yaml.Node, memory string) (*ScalarEdit, error) {
	swapKey, swapNode := mappingEntry(service, "memswap_limit")
	if swapKey == nil {
		return nil, nil
	}
	value := ""
	if memory != "" {
		_, memoryNode := mappingEntry(service, "mem_limit")
		if memoryNode == nil {
			_, memoryNode = mappingEntry(deployLimits, "memory")
		}
		if memoryNode != nil && memoryNode.Kind == yaml.ScalarNode && memory == memoryNode.Value {
			return nil, nil
		}
		nextMemory, nextErr := units.RAMInBytes(memory)
		if nextErr != nil || nextMemory <= 0 {
			return nil, fmt.Errorf("memory limit %q is not a positive supported memory size", memory)
		}
		var previousMemory int64
		var previousErr error
		if memoryNode != nil && memoryNode.Kind == yaml.ScalarNode {
			previousMemory, previousErr = units.RAMInBytes(memoryNode.Value)
		}
		if previousErr == nil && previousMemory == nextMemory {
			return nil, nil
		}
		if swapNode.Kind != yaml.ScalarNode || strings.Contains(swapNode.Value, "$") {
			return nil, errors.New("memswap_limit is set through a variable or alias; change it in the Compose file")
		}
		if swapNode.Value == "-1" {
			return nil, nil // Unlimited swap stays unlimited.
		}
		swapBytes, swapErr := units.RAMInBytes(swapNode.Value)
		if swapErr != nil || swapBytes < 0 {
			return nil, fmt.Errorf("memswap_limit %q is not a supported memory size", swapNode.Value)
		}
		if swapBytes == 0 {
			return nil, nil // Zero keeps Docker's default swap policy.
		}
		if memoryNode == nil || memoryNode.Kind != yaml.ScalarNode || strings.Contains(memoryNode.Value, "$") {
			return nil, errors.New("memswap_limit requires an explicit memory limit; change both in the Compose file")
		}
		if previousErr != nil || previousMemory <= 0 || swapBytes < previousMemory {
			return nil, errors.New("memswap_limit must be at least the positive memory limit; change both in the Compose file")
		}
		allowance := swapBytes - previousMemory
		if nextMemory > math.MaxInt64-allowance {
			return nil, errors.New("memory and swap allowance exceed the supported size")
		}
		value = strconv.FormatInt(nextMemory+allowance, 10)
	}
	edit, err := limitEdit(source, swapKey, swapNode, value)
	if err != nil {
		return nil, err
	}
	return &edit, nil
}

// limitEdit changes one limit's value, or removes its line when limit is empty.
func limitEdit(source []byte, key, value *yaml.Node, limit string) (ScalarEdit, error) {
	if value.Kind != yaml.ScalarNode || value.Line != key.Line || strings.Contains(value.Value, "$") {
		return ScalarEdit{}, fmt.Errorf("%s on line %d is set through a variable or spans lines; change it in the Compose file", key.Value, key.Line)
	}
	if limit != "" {
		return NewScalarEdit(source, value, limit)
	}
	return ScalarEdit{Text: nil, Start: lineOffset(source, key.Line), End: lineOffset(source, key.Line+1)}, nil
}

// mappingEntry returns the key and value nodes for key, or nils when node is not a mapping holding it.
func mappingEntry(node *yaml.Node, key string) (*yaml.Node, *yaml.Node) {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i], node.Content[i+1]
		}
	}
	return nil, nil
}

// lineOffset is the byte offset where the 1-based line starts, or the end of source past its last line.
func lineOffset(source []byte, line int) int {
	offset := 0
	for range line - 1 {
		next := bytes.IndexByte(source[offset:], '\n')
		if next < 0 {
			return len(source)
		}
		offset += next + 1
	}
	return offset
}
