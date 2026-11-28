package report

import (
	"encoding/json"
	"testing"
)

func TestCanonicalJSON(t *testing.T) {
	in := []byte("{\n  \"args\": [\"héllo `x` 😀\"],\n  \"n\": 1\n}")
	got := CanonicalJSON(in)
	for i := 0; i < len(got); i++ {
		if got[i] < 0x20 || got[i] > 0x7e || got[i] == '`' {
			t.Fatalf("not printable ASCII: %q", got)
		}
	}
	var a, b any
	if err := json.Unmarshal(in, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(got), &b); err != nil {
		t.Fatalf("%v: %s", err, got)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatalf("value changed: %s vs %s", ja, jb)
	}
}
