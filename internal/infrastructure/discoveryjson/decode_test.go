package discoveryjson

import (
	"os"
	"strings"
	"testing"
)

func fixture(t *testing.T) string {
	t.Helper()
	b, e := os.ReadFile("../../../testdata/renderer/discovery.json")
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func TestDecode(t *testing.T) {
	raw := fixture(t)
	d, e := Decode([]byte(raw))
	if e != nil || len(d.Groups) != 5 || len(d.Groups[0].Repositories) != 2 {
		t.Fatal(e)
	}
	bad := []string{
		"", "null", "[", raw + "{}", strings.Repeat("[", 34) + strings.Repeat("]", 34), raw + "\xff",
		strings.Replace(raw, `"schema_version": 1`, `"schema_version": 1,"schema_version": 1`, 1),
		strings.Replace(raw, `"schema_version"`, `"Schema_Version"`, 1),
		strings.Replace(raw, `"schema_version": 1`, `"schema_version": "1"`, 1),
		strings.Replace(raw, `"id": 1409425295`, `"id": null`, 1),
		strings.Replace(raw, `"id": 1409425295`, `"id": 1409425295,"id":4`, 1),
		strings.Replace(raw, `"visibility": "public"`, `"Visibility": "public"`, 1),
		strings.Replace(raw, `"visibility": "public",`, "", 1),
		strings.Replace(raw, `"visibility": "public"`, `"visibility": null`, 1),
		strings.Replace(raw, `"archived": false`, `"archived": false,"extra": 1`, 1),
		strings.Replace(raw, `"archived": false`, `"archived": "false"`, 1),
		strings.Replace(raw, `"category": "Featured"`, `"other": "Featured"`, 1),
		strings.Replace(raw, `"topics": [`, `"topics": [null,`, 1),
		`{"schema_version":1,"groups":[]}`,
		`{"schema_version":1,"groups":[null,{}, {}, {}, {}]}`,
	}
	for _, s := range bad {
		if _, e := Decode([]byte(s)); e == nil {
			t.Fatalf("accepted %.100s", s)
		}
	}
	if _, e := Decode(make([]byte, MaxInput+1)); e == nil {
		t.Fatal("oversize")
	}
}
