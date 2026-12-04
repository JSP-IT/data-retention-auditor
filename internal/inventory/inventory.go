// Package inventory imports explicitly supplied file inventories (manifests).
//
// The inventory is the only description of the data the tool ever sees: listed
// paths are never opened, listed, moved or deleted, and no storage system is
// contacted.
package inventory

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Limits for manifests.
const (
	MaxManifestBytes = 256 << 20
	MaxRecords       = 1_000_000
	MaxFieldBytes    = 64 << 10
)

// Record is one inventory entry.
type Record struct {
	ID       string
	Path     string
	Category string
	// Fields holds every other column or property, such as created, modified
	// or owner. An absent or empty value is not stored.
	Fields map[string]string
	// Line is the CSV line or JSON record index (1-based), for messages.
	Line int
}

// RecordID returns the record identifier.
func (r *Record) RecordID() string { return r.ID }

// RecordPath returns the record path.
func (r *Record) RecordPath() string { return r.Path }

// RecordCategory returns the record category.
func (r *Record) RecordCategory() string { return r.Category }

// Attribute returns a field value.
func (r *Record) Attribute(name string) (string, bool) {
	v, ok := r.Fields[name]
	return v, ok
}

var columnPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`)

// Load reads a manifest in the given format ("csv" or "json").
func Load(r io.Reader, format string) ([]*Record, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxManifestBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading the manifest: %w", err)
	}
	if len(data) > MaxManifestBytes {
		return nil, fmt.Errorf("the manifest is larger than %d bytes", MaxManifestBytes)
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if !utf8.Valid(data) {
		return nil, errors.New("the manifest is not valid UTF-8")
	}
	var records []*Record
	switch format {
	case "csv":
		records, err = loadCSV(data)
	case "json":
		records, err = loadJSON(data)
	default:
		return nil, fmt.Errorf("unknown manifest format %q (use csv or json)", format)
	}
	if err != nil {
		return nil, err
	}
	if err := checkIDs(records); err != nil {
		return nil, err
	}
	return records, nil
}

// FormatFromName returns "csv" or "json" from a file name, or "".
func FormatFromName(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".csv"):
		return "csv"
	case strings.HasSuffix(lower, ".json"):
		return "json"
	}
	return ""
}

func loadCSV(data []byte) ([]*Record, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = 0 // every row must have as many fields as the header
	reader.ReuseRecord = false
	header, err := reader.Read()
	if err == io.EOF {
		return nil, errors.New("the CSV manifest is empty")
	}
	if err != nil {
		return nil, csvError(err)
	}
	columns := make([]string, len(header))
	seen := map[string]bool{}
	for i, h := range header {
		name := strings.TrimSpace(h)
		if !columnPattern.MatchString(name) {
			return nil, fmt.Errorf("CSV header column %d (%q) is not a valid name", i+1, truncate(name))
		}
		if seen[name] {
			return nil, fmt.Errorf("CSV header has the column %q twice", name)
		}
		seen[name] = true
		columns[i] = name
	}
	if !seen["id"] {
		return nil, errors.New(`the CSV header needs an "id" column`)
	}
	var records []*Record
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, csvError(err)
		}
		line, _ := reader.FieldPos(0)
		if len(records) >= MaxRecords {
			return nil, fmt.Errorf("the manifest has more than %d records", MaxRecords)
		}
		rec := &Record{Fields: map[string]string{}, Line: line}
		for i, value := range row {
			if len(value) > MaxFieldBytes {
				return nil, fmt.Errorf("CSV line %d: a value is longer than %d bytes", line, MaxFieldBytes)
			}
			assign(rec, columns[i], value)
		}
		records = append(records, rec)
	}
	return records, nil
}

func csvError(err error) error {
	var pe *csv.ParseError
	if errors.As(err, &pe) {
		if errors.Is(pe.Err, csv.ErrFieldCount) {
			return fmt.Errorf("CSV line %d has a different number of fields than the header", pe.Line)
		}
		return fmt.Errorf("CSV line %d is malformed: %v", pe.Line, pe.Err)
	}
	return fmt.Errorf("the CSV manifest is malformed: %v", err)
}

func assign(rec *Record, name, value string) {
	switch name {
	case "id":
		rec.ID = strings.TrimSpace(value)
	case "path":
		rec.Path = normalisePath(value)
	case "category":
		rec.Category = strings.TrimSpace(value)
	default:
		if strings.TrimSpace(value) != "" {
			rec.Fields[name] = value
		}
	}
}

// normalisePath uses forward slashes, so policies match the same way for
// inventories exported on any operating system.
func normalisePath(p string) string {
	return strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
}

// loadJSON reads {"version": 1, "records": [{...}, ...]}. Record properties
// other than id, path and category are fields; values must be strings or null.
func loadJSON(data []byte) ([]*Record, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := expectDelim(dec, '{'); err != nil {
		return nil, errors.New("the JSON manifest must be an object with version and records")
	}
	var version json.Number
	var records []*Record
	sawRecords := false
	keys := map[string]bool{}
	for dec.More() {
		key, err := stringToken(dec)
		if err != nil {
			return nil, jsonError(err)
		}
		if keys[key] {
			return nil, fmt.Errorf("the JSON manifest has the property %q twice", key)
		}
		keys[key] = true
		switch key {
		case "version":
			if err := dec.Decode(&version); err != nil {
				return nil, errors.New(`"version" must be a number`)
			}
		case "records":
			sawRecords = true
			records, err = jsonRecords(dec)
			if err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("the JSON manifest has an unknown property %q", truncate(key))
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, jsonError(err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("the JSON manifest has content after the top-level object")
	}
	if version.String() != "1" {
		return nil, errors.New(`the JSON manifest needs "version": 1`)
	}
	if !sawRecords {
		return nil, errors.New(`the JSON manifest has no "records" array`)
	}
	return records, nil
}

func jsonRecords(dec *json.Decoder) ([]*Record, error) {
	if err := expectDelim(dec, '['); err != nil {
		return nil, errors.New(`"records" must be an array`)
	}
	var records []*Record
	for dec.More() {
		index := len(records) + 1
		if index > MaxRecords {
			return nil, fmt.Errorf("the manifest has more than %d records", MaxRecords)
		}
		if err := expectDelim(dec, '{'); err != nil {
			return nil, fmt.Errorf("records[%d] is not an object", index-1)
		}
		rec := &Record{Fields: map[string]string{}, Line: index}
		seen := map[string]bool{}
		for dec.More() {
			key, err := stringToken(dec)
			if err != nil {
				return nil, jsonError(err)
			}
			if !columnPattern.MatchString(key) {
				return nil, fmt.Errorf("records[%d] has an invalid property name %q", index-1, truncate(key))
			}
			if seen[key] {
				return nil, fmt.Errorf("records[%d] has the property %q twice", index-1, key)
			}
			seen[key] = true
			tok, err := dec.Token()
			if err != nil {
				return nil, jsonError(err)
			}
			switch v := tok.(type) {
			case nil:
				// null: the value is unavailable
			case string:
				if len(v) > MaxFieldBytes {
					return nil, fmt.Errorf("records[%d].%s is longer than %d bytes", index-1, key, MaxFieldBytes)
				}
				assign(rec, key, v)
			default:
				return nil, fmt.Errorf("records[%d].%s must be a string or null", index-1, key)
			}
		}
		if _, err := dec.Token(); err != nil {
			return nil, jsonError(err)
		}
		records = append(records, rec)
	}
	if _, err := dec.Token(); err != nil {
		return nil, jsonError(err)
	}
	return records, nil
}

func expectDelim(dec *json.Decoder, want json.Delim) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); !ok || d != want {
		return fmt.Errorf("expected %q", want)
	}
	return nil
}

func stringToken(dec *json.Decoder) (string, error) {
	tok, err := dec.Token()
	if err != nil {
		return "", err
	}
	s, ok := tok.(string)
	if !ok {
		return "", errors.New("expected a property name")
	}
	return s, nil
}

func jsonError(err error) error {
	var se *json.SyntaxError
	if errors.As(err, &se) {
		return fmt.Errorf("the JSON manifest is malformed at byte %d", se.Offset)
	}
	return fmt.Errorf("the JSON manifest is malformed: %v", err)
}

func checkIDs(records []*Record) error {
	seen := make(map[string]int, len(records))
	var missing []int
	for _, r := range records {
		if r.ID == "" {
			missing = append(missing, r.Line)
			continue
		}
		if first, dup := seen[r.ID]; dup {
			return fmt.Errorf("record id %q appears more than once (entries %d and %d)", truncate(r.ID), first, r.Line)
		}
		seen[r.ID] = r.Line
	}
	if len(missing) > 0 {
		sort.Ints(missing)
		shown := missing
		if len(shown) > 5 {
			shown = shown[:5]
		}
		return fmt.Errorf("%d record(s) have no id (entries %v)", len(missing), shown)
	}
	return nil
}

func truncate(s string) string {
	if len(s) > 40 {
		return s[:40] + "..."
	}
	return s
}
