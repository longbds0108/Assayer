package board

import (
	"strconv"
	"strings"
	"testing"

	"gno.land/p/nt/testutils/v0"
	"gno.land/p/nt/uassert/v0"
)

// Every Render route, and the JSON API, on a package of its own.

const rpPkg = "gno.land/r/demo/rp_render"

func rpSetup(cur realm) (v1, v2 int) {
	testing.SetRealm(testing.NewUserRealm(testutils.TestAddress("renderer")))
	v1 = Submit(cross(cur), rpPkg, hash64("a"), cfTool, "40,30,35,70,50",
		"Post|O(n)|200|1500000|7000|1600", "AS-G02|medium|board.gno|21;AS-S01|critical|vault.gno|30", cfWorkload)
	v2 = Submit(cross(cur), rpPkg, hash64("b"), cfTool, "90,95,90,85,80",
		"Post|O(log n)|200|300000|20|180", "", "")
	return v1, v2
}

func TestRenderPaths(cur realm, t *testing.T) {
	v1, v2 := rpSetup(cur)
	id1, id2 := strconv.Itoa(v1), strconv.Itoa(v2)
	for path, want := range map[string][]string{
		"":                                {"# Assayer board", strconv.Itoa(Count()) + " audits", "rp_render", ":report/" + id2},
		"?page=1&size=1":                  {"## Latest audits", "[next »](?page=2&size=1)"},
		"pkg/" + rpPkg:                    {"# rp_render", "2 audited versions", "[report " + id1 + "]", "[report " + id2 + "]", "Overall score by version"},
		"pkg/" + rpPkg + "?page=2&size=1": {"[« prev](pkg/" + rpPkg + "?page=1&size=1)", "[report " + id1 + "]"},
		"report/" + id1:                   {hash64("a")[:12], "> [!CAUTION]", "vault.gno"},
		"report/" + id2:                   {hash64("b")[:12], "**Version**\n\n[2](" + self + ":pkg/" + rpPkg + ")"},
		"badge/" + rpPkg:                  {"**Assayer 90/100**", "v2", ":report/" + id2},
		"badge/gno.land/r/x/y":            {"not audited yet"},
		"report/abc":                      {"# Not found", "That report number is not valid."},
		"report/99999":                    {"# Not found"},
		"pkg/gno.land/r/x/y":              {"# Not found", "No audits of `gno.land/r/x/y`"},
		"no/such/page":                    {"# Not found", "This page does not exist."},
	} {
		page := Render(path)
		for _, w := range want {
			uassert.True(t, strings.Contains(page, w), "Render("+path+") lacks "+w+":\n"+page)
		}
	}
	// The second page of the package lists only the older version.
	uassert.False(t, strings.Contains(Render("pkg/"+rpPkg+"?page=2&size=1"), "[report "+id2+"]"))
	// Home never lists more than 12 cards, whatever size asks for.
	uassert.True(t, strings.Count(Render("?size=100"), "<gno-frame>") <= 3+12)
}

// wellFormed checks that s is one JSON value with balanced brackets outside
// strings, the way a strict parser would read it.
func wellFormed(s string) bool {
	depth, inStr, esc := 0, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inStr && esc:
			esc = false
		case inStr && c == '\\':
			esc = true
		case inStr && c == '"':
			inStr = false
		case inStr:
			if c < 0x20 {
				return false
			}
		case c == '"':
			inStr = true
		case c == '{' || c == '[':
			depth++
		case c == '}' || c == ']':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0 && !inStr && len(s) > 1 && (s[0] == '{' || s[0] == '[')
}

func TestJSONOutput(cur realm, t *testing.T) {
	v1, _ := rpSetup2(cur)
	full := Render("api/report/" + strconv.Itoa(v1))
	uassert.True(t, wellFormed(full), full)
	for _, w := range []string{
		`"id":` + strconv.Itoa(v1) + `,`,
		`"pkgpath":"gno.land/r/demo/rp_json"`,
		`"version":1`,
		`"sourceHash":"` + hash64("c") + `"`,
		`"tool":"` + cfTool + `"`,
		`"submitter":"` + testutils.TestAddress("jsoner").String() + `"`,
		`"confirmations":1`,
		`"confirmedBy":[{"address":"` + verifier.String() + `","height":`,
		`"scores":{"overall":64,"security":92,"state":61,"cost":11,"quality":89}`,
		`"worst":"TopAuthor O(n^2)"`,
		`"counts":{"high":2}`,
		`"resultHash":"` + resultHash(cfScores, cfFuncs, cfFindings) + `"`,
		// The workload is a JSON string: its quotes are escaped.
		`"workload":"{\"sizes\":[10,50,100,200,400],\"setup\":{\"func\":\"AddPost\",\"args\":[\"post {i}\"]}}"`,
		`{"name":"TopAuthor","class":"O(n^2)","maxN":400,"gasAtMaxN":296703000,"gasPerItem":1480000,"storageBytes":0}`,
		`{"rule":"AS-G04","severity":"high","file":"board.gno","line":56}`,
	} {
		uassert.True(t, strings.Contains(full, w), "api/report lacks "+w+":\n"+full)
	}

	list := Render("api/reports?page=1&size=1")
	uassert.True(t, wellFormed(list), list)
	uassert.True(t, strings.HasPrefix(list, `{"total":`+strconv.Itoa(Count())+`,"offset":0,"limit":1,"items":[{"id":`), list)
	uassert.Equal(t, 1, strings.Count(list, `"pkgpath"`), "one item per page of size 1")
	uassert.False(t, strings.Contains(list, `"findings"`), "list items are summaries")
	uassert.True(t, strings.Contains(Render("api/reports?page=2&size=1"), `"offset":1`))
	uassert.True(t, strings.Contains(Render("api/reports?size=5000"), `"limit":100`), "the page size is capped")

	pkg := Render("api/pkg/gno.land/r/demo/rp_json")
	uassert.True(t, wellFormed(pkg), pkg)
	uassert.True(t, strings.HasPrefix(pkg, `{"total":1,"offset":0,"limit":20,"items":[`), pkg)

	uassert.Equal(t, `{"reports":`+strconv.Itoa(Count())+`,"packages":`+strconv.Itoa(PackageCount())+`}`, Render("api/stats"))
	uassert.Equal(t, `{"error":"bad id"}`, Render("api/report/abc"))
	uassert.Equal(t, `{"error":"not found"}`, Render("api/report/99999"))
	uassert.Equal(t, `{"error":"not found"}`, Render("api/pkg/gno.land/r/x/y"))
	uassert.Equal(t, `{"error":"unknown route"}`, Render("api/nope"))

	// Control characters and quotes are escaped, so the output stays parseable.
	uassert.Equal(t, `"tab\tnl\nq\"bs\\ctl\u0001"`, jstr("tab\tnl\nq\"bs\\ctl\x01"))
}

func rpSetup2(cur realm) (int, int) {
	testing.SetRealm(testing.NewUserRealm(testutils.TestAddress("jsoner")))
	id := Submit(cross(cur), "gno.land/r/demo/rp_json", hash64("c"), cfTool, cfScores, cfFuncs, cfFindings, cfWorkload)
	confirmAs(cur, verifier, id, cfScores, cfFuncs, cfFindings)
	return id, 0
}
