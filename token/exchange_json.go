package token

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

// Exporter writes a token document in a specific format.
type Exporter interface {
	Export(Document, io.Writer) error
}

// Importer reads a token document in a specific format.
type Importer interface {
	Import(io.Reader) (Document, error)
}

// JSONExporter writes named sets and bindings with nested DTCG token trees.
// Penpot selects its single-file envelope, which uses a common set order.
type JSONExporter struct {
	Penpot bool
}

func (e JSONExporter) Export(d Document, w io.Writer) error {
	if err := d.Validate(); err != nil {
		return err
	}
	var payload any = d
	if e.Penpot {
		file, err := penpotFile(d)
		if err != nil {
			return err
		}
		payload = file
	}
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(payload)
}

// JSONImporter accepts the Pele envelope, standalone DTCG token trees and
// single-file Penpot exports. Set Penpot for a multi-set file that omits
// both $metadata and $themes so it can be distinguished from a DTCG tree.
type JSONImporter struct {
	Penpot bool
}

func (i JSONImporter) Import(r io.Reader) (Document, error) {
	root, keys, err := readJSONObject(r)
	if err != nil {
		return Document{}, fmt.Errorf("read token document: %w", err)
	}

	var d Document
	switch {
	case i.Penpot || root["$themes"] != nil || root["$metadata"] != nil:
		d, err = readPenpot(root, keys)
	case jsontext.Value(root["sets"]).Kind() == '[' || jsontext.Value(root["themes"]).Kind() == '[':
		err = json.Unmarshal(root["sets"], &d.Sets)
		if err == nil && root["themes"] != nil {
			err = json.Unmarshal(root["themes"], &d.Themes)
		}
	default:
		var set TokenSet
		set, err = flatten(root)
		d.Sets = []Set{{Name: "base", Tokens: set}}
	}
	if err != nil {
		return Document{}, fmt.Errorf("decode token document: %w", err)
	}
	if err := d.Validate(); err != nil {
		return Document{}, err
	}
	return d, nil
}

func readJSONObject(r io.Reader) (map[string]json.RawMessage, []string, error) {
	decoder := jsontext.NewDecoder(r)
	first, err := decoder.ReadToken()
	if err != nil {
		return nil, nil, err
	}
	if first.Kind() != '{' {
		return nil, nil, fmt.Errorf("expected a JSON object")
	}
	root := make(map[string]json.RawMessage)
	var order []string
	for decoder.PeekKind() != '}' {
		token, err := decoder.ReadToken()
		if err != nil {
			return nil, nil, err
		}
		key := strings.Clone(token.String())
		raw, err := decoder.ReadValue()
		if err != nil {
			return nil, nil, err
		}
		root[key] = json.RawMessage(raw.Clone())
		order = append(order, key)
	}
	if _, err := decoder.ReadToken(); err != nil {
		return nil, nil, err
	}
	if _, err := decoder.ReadValue(); err != io.EOF {
		if err == nil {
			err = fmt.Errorf("unexpected second JSON value")
		}
		return nil, nil, err
	}
	return root, order, nil
}

// MarshalJSON writes dotted paths as nested groups.
func (set TokenSet) MarshalJSON() ([]byte, error) {
	if err := set.checkPaths(); err != nil {
		return nil, err
	}
	root := make(map[string]any)
	for path, entry := range set {
		parts := strings.Split(path, ".")
		group := root
		for _, key := range parts[:len(parts)-1] {
			child, ok := group[key].(map[string]any)
			if !ok {
				child = make(map[string]any)
				group[key] = child
			}
			group = child
		}
		group[parts[len(parts)-1]] = entry
	}
	return json.Marshal(root)
}

// UnmarshalJSON flattens nested groups and inherits each group's $type.
func (set *TokenSet) UnmarshalJSON(data []byte) error {
	root, _, err := readJSONObject(bytes.NewReader(data))
	if err != nil {
		return err
	}
	flat, err := flatten(root)
	if err == nil {
		*set = flat
	}
	return err
}

func flatten(root map[string]json.RawMessage) (TokenSet, error) {
	set := make(TokenSet)
	if err := set.readGroup(root, "", ""); err != nil {
		return nil, err
	}
	return set, set.checkPaths()
}

func (set TokenSet) readGroup(group map[string]json.RawMessage, path, kind string) error {
	if group == nil {
		return fmt.Errorf("expected a token or group at %q", path)
	}
	if raw, ok := group["$type"]; ok {
		var explicit string
		if err := json.Unmarshal(raw, &explicit); err != nil || explicit == "" {
			return fmt.Errorf("invalid $type at %q", path)
		}
		kind = explicit
	}
	value, leaf := group["$value"]
	for _, key := range slices.Sorted(maps.Keys(group)) {
		if strings.HasPrefix(key, "$") && key != "$root" {
			continue
		}
		if leaf {
			return fmt.Errorf("token %q has a value and child %q", path, key)
		}
		childPath := key
		if path != "" {
			childPath = path + "." + key
		}
		if key == "" {
			return fmt.Errorf("empty token path segment in %q", childPath)
		}
		var child map[string]json.RawMessage
		if err := json.Unmarshal(group[key], &child); err != nil {
			return fmt.Errorf("read token or group %q: %w", childPath, err)
		}
		if err := set.readGroup(child, childPath, kind); err != nil {
			return err
		}
	}
	if !leaf {
		return nil
	}
	if _, exists := set[path]; exists {
		return fmt.Errorf("duplicate token path %q", path)
	}
	v, err := decodeValue(value)
	if err != nil {
		return fmt.Errorf("token %q: %w", path, err)
	}
	set[path] = TokenEntry{Type: kind, Value: v}
	return nil
}

func decodeValue(raw []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	err := decoder.Decode(&value)
	return value, err
}

// Normalization gives the resolver an owned tree and keeps decimal precision.
func normalizeValue(value any) (any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return decodeValue(raw)
}
