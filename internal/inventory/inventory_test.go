package inventory

import (
	"strings"
	"testing"
)

func TestLoadCSV(t *testing.T) {
	data := "\xef\xbb\xbfid,path,category,created,owner\n" +
		"R-1,finance\\2024\\inv-1.pdf,invoice,2019-01-15,team-a\n" +
		"R-2,logs/app.log,log,,\n" +
		"R-3,\"docs/with, comma.txt\",note,2024-01-01T10:00:00Z,team-b\n"
	records, err := Load(strings.NewReader(data), "csv")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 3 {
		t.Fatalf("got %d records", len(records))
	}
	if records[0].Path != "finance/2024/inv-1.pdf" {
		t.Errorf("backslashes should become slashes: %q", records[0].Path)
	}
	if _, ok := records[1].Fields["created"]; ok {
		t.Errorf("an empty value must be absent, not an empty timestamp")
	}
	if records[2].Path != "docs/with, comma.txt" || records[2].Fields["owner"] != "team-b" || records[2].Line != 4 {
		t.Errorf("unexpected record: %+v", records[2])
	}
}

func TestLoadJSON(t *testing.T) {
	data := `{"version": 1, "records": [
	  {"id": "R-1", "path": "a/b.pdf", "category": "invoice", "created": "2019-01-15", "modified": null},
	  {"id": "R-2", "path": "c.txt", "owner": "team-a"}
	]}`
	records, err := Load(strings.NewReader(data), "json")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[0].Fields["created"] != "2019-01-15" {
		t.Fatalf("unexpected records: %+v", records)
	}
	if _, ok := records[0].Fields["modified"]; ok {
		t.Errorf("null must mean unavailable")
	}
}

func TestMalformedManifests(t *testing.T) {
	cases := []struct {
		name, format, data, wantErr string
	}{
		{"empty csv", "csv", "", "empty"},
		{"no id column", "csv", "path,created\na,2020-01-01\n", `needs an "id" column`},
		{"duplicate column", "csv", "id,id\n1,2\n", "twice"},
		{"bad column name", "csv", "id,created at\n1,2\n", "not a valid name"},
		{"short row", "csv", "id,path,created\nR-1,a\n", "line 2 has a different number of fields"},
		{"long row", "csv", "id,path\nR-1,a,extra\n", "line 2 has a different number of fields"},
		{"bad quote", "csv", "id,path\nR-1,\"a\n", "line"},
		{"duplicate id", "csv", "id,path\nR-1,a\nR-1,b\n", "more than once"},
		{"missing id", "csv", "id,path\n,a\n", "no id"},
		{"invalid utf8", "csv", "id,path\nR-1,\xff\n", "not valid UTF-8"},
		{"json array", "json", `[{"id": "1"}]`, "must be an object"},
		{"json version", "json", `{"version": 2, "records": []}`, `"version": 1`},
		{"json no records", "json", `{"version": 1}`, `no "records"`},
		{"json number value", "json", `{"version": 1, "records": [{"id": "1", "size": 10}]}`, "string or null"},
		{"json nested value", "json", `{"version": 1, "records": [{"id": "1", "meta": {}}]}`, "string or null"},
		{"json duplicate key", "json", `{"version": 1, "records": [{"id": "1", "id": "2"}]}`, "twice"},
		{"json unknown top key", "json", `{"version": 1, "records": [], "extra": 1}`, "unknown property"},
		{"json trailing", "json", `{"version": 1, "records": []} []`, "after the top-level"},
		{"json truncated", "json", `{"version": 1, "records": [{"id": "1"`, "malformed"},
		{"json duplicate id", "json", `{"version": 1, "records": [{"id": "1"}, {"id": "1"}]}`, "more than once"},
		{"unknown format", "xml", "<x/>", "unknown manifest format"},
	}
	for _, c := range cases {
		_, err := Load(strings.NewReader(c.data), c.format)
		if err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("%s: got %v, want error containing %q", c.name, err, c.wantErr)
		}
	}
}

func TestFormatFromName(t *testing.T) {
	if FormatFromName("x.CSV") != "csv" || FormatFromName("x.json") != "json" || FormatFromName("x.txt") != "" {
		t.Errorf("unexpected format detection")
	}
}
