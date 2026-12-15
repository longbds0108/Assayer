package gas

import (
	"os"
	"strings"
	"testing"
)

func TestStarterSlowboard(t *testing.T) {
	body, err := os.ReadFile("../../../demo/r/slowboard/board.gno")
	if err != nil {
		t.Fatal(err)
	}
	extra := "package slowboard\n\nfunc Weird(cur realm, m map[string]int) {}\nfunc Owner(a address, ok bool) bool { return ok }\n"
	res, err := Starter("gno.land/r/demo/slowboard", []File{{"board.gno", string(body)}, {"extra.gno", extra}, {"x_test.gno", "package slowboard\nfunc TestX() {}"}})
	if err != nil {
		t.Fatal(err)
	}
	c := res.Config
	if c.Setup.Func != "AddPost" || strings.Join(c.Setup.Args, ",") != "item {i}" {
		t.Fatalf("setup %+v", c.Setup)
	}
	var got []string
	for _, call := range c.Calls {
		s := call.Name() + "(" + strings.Join(call.Args, ",") + ")"
		if call.Query {
			s += "q"
		}
		got = append(got, s)
	}
	want := "AddPost(bench {n}) Like({mid}) Delete({mid}) SetTitle(bench {n}) TopAuthor()q Owner({caller},true)q Render:()"
	if strings.Join(got, " ") != want {
		t.Fatalf("calls\n got %s\nwant %s", strings.Join(got, " "), want)
	}
	if len(res.Skipped) != 1 || !strings.HasPrefix(res.Skipped[0], "Weird: argument type map[string]int") {
		t.Fatalf("skipped %v", res.Skipped)
	}
}
