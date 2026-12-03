package board

import (
	"strconv"
	"strings"
	"testing"

	"gno.land/p/nt/testutils/v0"
	"gno.land/p/nt/uassert/v0"
)

// The publish / confirm flow, one property per test. Each test uses its own
// package path, because the realm's state is shared by the tests of a run.

var (
	publisher = testutils.TestAddress("publisher")
	verifier  = testutils.TestAddress("verifier")
	verifier2 = testutils.TestAddress("verifier2")

	cfScores   = "64,92,61,11,89"
	cfFuncs    = "AddPost|O(n)|400|759381|1825|538;TopAuthor|O(n^2)|400|296703000|1480000|0"
	cfFindings = "AS-G04|high|board.gno|56;AS-T01|high|board.gno|19"
	cfWorkload = `{"sizes":[10,50,100,200,400],"setup":{"func":"AddPost","args":["post {i}"]}}`
	cfTool     = "assayer/0.5.0 engine:6eba2e0d9474 gno:1.8.0"
)

func hash64(c string) string { return strings.Repeat(c, 64) }

// publish submits the standard result for pkgPath from who.
func publish(cur realm, who address, pkgPath, sourceHash string) int {
	testing.SetRealm(testing.NewUserRealm(who))
	return Submit(cross(cur), pkgPath, sourceHash, cfTool, cfScores, cfFuncs, cfFindings, cfWorkload)
}

func confirmAs(cur realm, who address, id int, scores, funcs, findings string) int {
	testing.SetRealm(testing.NewUserRealm(who))
	return Confirm(cross(cur), id, scores, funcs, findings)
}

func TestPublishStoresWhatWasSent(cur realm, t *testing.T) {
	const p = "gno.land/r/demo/cf_publish"
	before, pkgsBefore := Count(), PackageCount()

	id := publish(cur, publisher, p, hash64("1"))
	r := GetReport(id)
	uassert.True(t, r != nil)
	uassert.Equal(t, before+1, Count())
	uassert.Equal(t, pkgsBefore+1, PackageCount())
	uassert.Equal(t, publisher, r.Submitter)
	uassert.Equal(t, p, r.PkgPath)
	uassert.Equal(t, 1, r.Version)
	uassert.Equal(t, hash64("1"), r.SourceHash)
	uassert.Equal(t, cfTool, r.Tool)
	uassert.Equal(t, cfWorkload, r.Workload)
	uassert.Equal(t, resultHash(cfScores, cfFuncs, cfFindings), r.ResultHash)
	uassert.Equal(t, 0, ConfirmationCount(id))
	uassert.Equal(t, 2, len(r.Funcs))
	uassert.Equal(t, "O(n^2)", r.Funcs[1].Class)
	uassert.Equal(t, int64(296703000), r.Funcs[1].GasAtMaxN)
	uassert.Equal(t, 2, len(r.Findings))
	uassert.Equal(t, "AS-G04", r.Findings[0].Rule)
	uassert.Equal(t, 56, r.Findings[0].Line)
	uassert.True(t, GetReport(99999) == nil, "unknown id")
	uassert.Equal(t, 0, ConfirmationCount(99999))

	// A new source from the same wallet is the next version of the package.
	id2 := publish(cur, publisher, p, hash64("2"))
	uassert.Equal(t, 2, GetReport(id2).Version)
	// The same source from another wallet is allowed: it is that wallet's claim.
	id3 := publish(cur, verifier, p, hash64("2"))
	uassert.Equal(t, 3, GetReport(id3).Version)
	uassert.Equal(t, id3, Latest(p).ID)
	// ... but the same wallet cannot post the same source twice.
	uassert.AbortsContains(t, cur, "already submitted", func() { publish(cur, publisher, p, hash64("2")) })
	uassert.Equal(t, pkgsBefore+1, PackageCount(), "versions do not add packages")
}

func TestConfirmFromAnotherWallet(cur realm, t *testing.T) {
	id := publish(cur, publisher, "gno.land/r/demo/cf_confirm", hash64("3"))

	uassert.Equal(t, 1, confirmAs(cur, verifier, id, cfScores, cfFuncs, cfFindings))
	uassert.Equal(t, 2, confirmAs(cur, verifier2, id, cfScores, cfFuncs, cfFindings))
	uassert.Equal(t, 2, ConfirmationCount(id))

	score, confs, ok := ScoreBy("gno.land/r/demo/cf_confirm", publisher)
	uassert.True(t, ok)
	uassert.Equal(t, 64, score)
	uassert.Equal(t, 2, confs)

	uassert.True(t, GetReport(id).Confirmations.Has(verifier.String()))
	uassert.True(t, GetReport(id).Confirmations.Has(verifier2.String()))
	uassert.False(t, GetReport(id).Confirmations.Has(publisher.String()))
}

func TestConfirmRefusesTheSubmitter(cur realm, t *testing.T) {
	id := publish(cur, publisher, "gno.land/r/demo/cf_self", hash64("4"))
	uassert.AbortsContains(t, cur, "the submitter cannot confirm their own report", func() {
		confirmAs(cur, publisher, id, cfScores, cfFuncs, cfFindings)
	})
	uassert.Equal(t, 0, ConfirmationCount(id))
	_, confs, _ := ScoreBy("gno.land/r/demo/cf_self", publisher)
	uassert.Equal(t, 0, confs)
}

func TestConfirmRefusesAnAlteredResult(cur realm, t *testing.T) {
	id := publish(cur, publisher, "gno.land/r/demo/cf_altered", hash64("5"))
	altered := map[string][3]string{
		"a score":            {"64,92,61,11,90", cfFuncs, cfFindings},
		"a gas figure":       {cfScores, strings.Replace(cfFuncs, "759381", "759382", 1), cfFindings},
		"a complexity class": {cfScores, strings.Replace(cfFuncs, "O(n^2)", "O(n)", 1), cfFindings},
		"a finding's line":   {cfScores, cfFuncs, strings.Replace(cfFindings, "|56", "|57", 1)},
		"a dropped finding":  {cfScores, cfFuncs, "AS-G04|high|board.gno|56"},
		"reordered findings": {cfScores, cfFuncs, "AS-T01|high|board.gno|19;AS-G04|high|board.gno|56"},
		"trailing space":     {cfScores + " ", cfFuncs, cfFindings},
		"empty strings":      {"", "", ""},
	}
	for what, a := range altered {
		uassert.AbortsContains(t, cur, "result differs from report "+strconv.Itoa(id), func() {
			confirmAs(cur, verifier, id, a[0], a[1], a[2])
		}, what)
	}
	uassert.Equal(t, 0, ConfirmationCount(id), "no altered result was counted")
	// The identical result still confirms afterwards.
	uassert.Equal(t, 1, confirmAs(cur, verifier, id, cfScores, cfFuncs, cfFindings))
}

func TestConfirmRefusesADoubleConfirm(cur realm, t *testing.T) {
	id := publish(cur, publisher, "gno.land/r/demo/cf_double", hash64("6"))
	uassert.Equal(t, 1, confirmAs(cur, verifier, id, cfScores, cfFuncs, cfFindings))
	uassert.AbortsContains(t, cur, "already confirmed by this address", func() {
		confirmAs(cur, verifier, id, cfScores, cfFuncs, cfFindings)
	})
	uassert.Equal(t, 1, ConfirmationCount(id))
}

func TestConfirmRefusesUnknownReportsAndOversizedInput(cur realm, t *testing.T) {
	id := publish(cur, publisher, "gno.land/r/demo/cf_bounds", hash64("7"))
	uassert.AbortsContains(t, cur, "no such report", func() {
		confirmAs(cur, verifier, 99999, cfScores, cfFuncs, cfFindings)
	})
	uassert.AbortsContains(t, cur, "input too large", func() {
		confirmAs(cur, verifier, id, strings.Repeat("9", maxScoresInput+1), cfFuncs, cfFindings)
	})
	uassert.AbortsContains(t, cur, "input too large", func() {
		confirmAs(cur, verifier, id, cfScores, strings.Repeat("x", maxFieldsInput+1), cfFindings)
	})
	uassert.Equal(t, 0, ConfirmationCount(id))
}

// Confirmations belong to one report: a new version starts from zero, and
// ScoreBy reports the newest version with its own count.
func TestConfirmationsDoNotCarryOverToANewVersion(cur realm, t *testing.T) {
	const p = "gno.land/r/demo/cf_versions"
	v1 := publish(cur, publisher, p, hash64("8"))
	confirmAs(cur, verifier, v1, cfScores, cfFuncs, cfFindings)

	testing.SetRealm(testing.NewUserRealm(publisher))
	v2 := Submit(cross(cur), p, hash64("9"), cfTool, "90,95,90,85,80", "AddPost|O(log n)|400|300000|20|180", "", "")

	score, confs, ok := ScoreBy(p, publisher)
	uassert.True(t, ok)
	uassert.Equal(t, 90, score)
	uassert.Equal(t, 0, confs)
	uassert.Equal(t, 1, ConfirmationCount(v1))
	uassert.Equal(t, 0, ConfirmationCount(v2))
	// v2's result is not v1's: v1's strings cannot confirm it.
	uassert.AbortsContains(t, cur, "result differs", func() {
		confirmAs(cur, verifier, v2, cfScores, cfFuncs, cfFindings)
	})
}
