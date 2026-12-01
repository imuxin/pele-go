package usecase

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

type jsonRow struct{ key, value string }

func (p *parser) jsonNode() error {
	p.space()
	at := p.mark()
	id, err := p.identifier("a JSON node ID")
	if err != nil {
		return err
	}
	if !p.take("@") {
		return p.here("expected '@' before the JSON object")
	}
	opening := p.mark()
	raw, err := p.jsonObject()
	if err != nil {
		return err
	}
	reader := jsonTable{decoder: json.NewDecoder(strings.NewReader(string(raw)))}
	reader.decoder.UseNumber()
	if err := reader.read(nil); err != nil {
		return p.at(opening, "invalid JSON object: "+err.Error())
	}
	d := declaration{id: id, label: caption{text: id}, kind: "json", rows: reader.rows, at: at}
	if p.take(":::") {
		d.classes, err = p.ids()
		if err != nil {
			return err
		}
	}
	p.declarations = append(p.declarations, d)
	return p.endLine()
}

func (s *scanner) jsonObject() (json.RawMessage, error) {
	s.space()
	if !strings.HasPrefix(s.rest(), "{") {
		return nil, s.here("expected a JSON object")
	}
	var raw json.RawMessage
	decoder := json.NewDecoder(strings.NewReader(s.rest()))
	if err := decoder.Decode(&raw); err != nil {
		var invalid *json.SyntaxError
		pos := s.pos
		if errors.As(err, &invalid) {
			pos += max(0, int(invalid.Offset)-1)
		}
		return nil, s.at(pos, "invalid JSON object: "+err.Error())
	}
	s.pos += int(decoder.InputOffset())
	return raw, nil
}

type jsonTable struct {
	decoder *json.Decoder
	rows    []jsonRow
}

func (t *jsonTable) read(path []string) error {
	value, err := t.decoder.Token()
	if err != nil {
		return err
	}
	return t.readValue(value, path)
}

func (t *jsonTable) readValue(value json.Token, path []string) error {
	switch v := value.(type) {
	case json.Delim:
		if v == '{' {
			return t.object(path)
		}
		return t.array(path)
	case nil:
		t.row(path, "null")
	case string:
		t.row(path, v)
	case bool:
		t.row(path, strconv.FormatBool(v))
	case json.Number:
		t.row(path, v.String())
	}
	return nil
}

func (t *jsonTable) row(path []string, value string) {
	t.rows = append(t.rows, jsonRow{key: strings.Join(path, ""), value: value})
}

func (t *jsonTable) object(path []string) error {
	if !t.decoder.More() {
		t.row(path, "{}")
	}
	if len(path) > 0 {
		path = append(path, ".")
	}
	for t.decoder.More() {
		key, err := t.decoder.Token()
		if err != nil {
			return err
		}
		if err := t.read(append(path, key.(string))); err != nil {
			return err
		}
	}
	_, err := t.decoder.Token()
	return err
}

func (t *jsonTable) array(path []string) error {
	if !t.decoder.More() {
		t.row(path, "[]")
	}
	start := len(t.rows)
	scalars := true
	for i := 0; t.decoder.More(); i++ {
		value, err := t.decoder.Token()
		if err != nil {
			return err
		}
		if _, nested := value.(json.Delim); nested {
			scalars = false
		}
		if err := t.readValue(value, append(path, "["+strconv.Itoa(i)+"]")); err != nil {
			return err
		}
	}
	if scalars && len(t.rows) > start {
		t.rows[start].key = strings.Join(path, "")
		for i := start + 1; i < len(t.rows); i++ {
			t.rows[i].key = ""
		}
	}
	_, err := t.decoder.Token()
	return err
}
