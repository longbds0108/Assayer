package board

import (
	"strings"
	"testing"

	"gno.land/p/nt/testutils/v0"
	"gno.land/p/nt/uassert/v0"
)

// The commit-reveal flow, one property per test. Each test uses its own
// package path, because the realm's state is shared by the tests of a run.

var (
	publisher = testutils.TestAddress("publisher")
	attester  = testutils.TestAddress("attester")
	attester2 = testutils.TestAddress("attester2")
	copier    = testutils.TestAddress("copier")

	cfScores   = "64,92,61,11,89"
	cfFuncs    = "AddPost|O(n)|400|759381|1825|538;TopAuthor|O(n^2)|400|296703000|1480000|0"
	cfFindings = "AS-G04|high|board.gno|56;AS-T01|high|board.gno|19"
	cfWorkload = `{"sizes":[10,50,100,200,400],"setup":{"func":"AddPost","args":["post {i}"]}}`
	cfTool     = "assayer/0.6.0 engine:6eba2e0d9474 gno:1.8.0"
	cfSalt     = strings.Repeat("ab", 16)
	cfResult   = cfScores + "\n" + cfFuncs + "\n" + cfFindings
)

func hash64(c string) string { return strings.Repeat(c, 64) }


// submit posts the standard result for pkgPath from publisher, with the
// shortest window.
func submit(cur realm, pkgPath, sourceHash string) int {
	testing.SetRealm(testing.NewUserRealm(publisher))
	return Submit(cross(cur), pkgPath, sourceHash, cfTool, cfWorkload, commitOf(cfSalt, cfResult), MinWindow)
}

func attest(cur realm, who address, id int) int {
	testing.SetRealm(testing.NewUserRealm(who))
	return Attest(cross(cur), id, attestationOf(cfResult, who.String()))
}

func reveal(cur realm, id int) {
	testing.SetRealm(testing.NewUserRealm(publisher))
	Reveal(cross(cur), id, cfSalt, cfScores, cfFuncs, cfFindings)
}

func open(cur realm, who address, id int) int {
	testing.SetRealm(testing.NewUserRealm(who))
	return Open(cross(cur), id)
}

func TestHappyPath(cur realm, t *testing.T) {
	id := submit(cur, "gno.land/r/demo/cr_happy", hash64("1"))
	r := GetReport(id)
	uassert.Equal(t, StateOpen, StateOf(r))
	uassert.Equal(t, r.Height+MinWindow, r.OpenUntil)
	uassert.Equal(t, r.OpenUntil+RevealWindow, r.RevealBy)
	uassert.Equal(t, 0, r.Overall, "scores stay empty while sealed")
	uassert.Equal(t, 0, len(r.Funcs))
	_, _, ok := ScoreBy(r.PkgPath, publisher)
	uassert.False(t, ok, "no score before the reveal")

	uassert.Equal(t, 1, attest(cur, attester, id))
	uassert.Equal(t, 2, attest(cur, attester2, id))

	testing.SkipHeights(MinWindow + 1)
	uassert.Equal(t, StateReveal, StateOf(r))
	reveal(cur, id)
	uassert.Equal(t, StateRevealed, StateOf(r))
	uassert.Equal(t, 64, r.Overall)
	uassert.Equal(t, 2, len(r.Funcs))
	uassert.Equal(t, int64(296703000), r.Funcs[1].GasAtMaxN)
	uassert.Equal(t, 2, len(r.Findings))
	uassert.Equal(t, cfResult, r.result(), "stored result round-trips to the committed bytes")
	uassert.Equal(t, 0, AttestationCount(id), "sealed attestations count only once opened")

	uassert.Equal(t, 1, open(cur, attester, id))
	uassert.Equal(t, 2, open(cur, attester2, id))
	uassert.Equal(t, 0, r.Sealed.Size())
	score, n, ok := ScoreBy(r.PkgPath, publisher)
	uassert.True(t, ok)
	uassert.Equal(t, 64, score)
	uassert.Equal(t, 2, n)
	uassert.AbortsContains(t, cur, "already opened", func() { open(cur, attester, id) })
}

func TestEarlyRevealRefused(cur realm, t *testing.T) {
	id := submit(cur, "gno.land/r/demo/cr_early", hash64("2"))
	uassert.AbortsContains(t, cur, "too early", func() { reveal(cur, id) })
	testing.SkipHeights(MinWindow)
	// The last block of the window still accepts attestations, not reveals.
	uassert.AbortsContains(t, cur, "too early", func() { reveal(cur, id) })
	testing.SkipHeights(1)
	reveal(cur, id)
	uassert.True(t, GetReport(id).Revealed)
}

func TestWrongRevealRefused(cur realm, t *testing.T) {
	id := submit(cur, "gno.land/r/demo/cr_wrong", hash64("3"))
	testing.SkipHeights(MinWindow + 1)
	testing.SetRealm(testing.NewUserRealm(publisher))
	uassert.AbortsContains(t, cur, "does not match", func() {
		Reveal(cross(cur), id, cfSalt, "99,99,99,99,99", cfFuncs, cfFindings)
	})
	uassert.AbortsContains(t, cur, "does not match", func() {
		Reveal(cross(cur), id, strings.Repeat("cd", 16), cfScores, cfFuncs, cfFindings)
	})
	uassert.AbortsContains(t, cur, "salt must be", func() {
		Reveal(cross(cur), id, "abc", cfScores, cfFuncs, cfFindings)
	})
	testing.SetRealm(testing.NewUserRealm(attester))
	uassert.AbortsContains(t, cur, "only the submitter", func() {
		Reveal(cross(cur), id, cfSalt, cfScores, cfFuncs, cfFindings)
	})
	reveal(cur, id)
	uassert.AbortsContains(t, cur, "already revealed", func() { reveal(cur, id) })
}

func TestCopyAfterRevealRefused(cur realm, t *testing.T) {
	id := submit(cur, "gno.land/r/demo/cr_copy", hash64("4"))
	testing.SkipHeights(MinWindow + 1)
	reveal(cur, id)
	// The result is public now; a wallet that copies it is too late.
	uassert.AbortsContains(t, cur, "window", func() { attest(cur, copier, id) })
	uassert.AbortsContains(t, cur, "no sealed attestation", func() { open(cur, copier, id) })
	uassert.Equal(t, 0, AttestationCount(id))
}

func TestCopiedCommitmentDoesNotOpen(cur realm, t *testing.T) {
	id := submit(cur, "gno.land/r/demo/cr_replay", hash64("5"))
	// copier replays attester's commitment, read from the chain, as its own.
	testing.SetRealm(testing.NewUserRealm(copier))
	Attest(cross(cur), id, attestationOf(cfResult, attester.String()))
	attest(cur, attester, id)
	testing.SkipHeights(MinWindow + 1)
	reveal(cur, id)
	uassert.AbortsContains(t, cur, "does not match", func() { open(cur, copier, id) })
	uassert.Equal(t, 1, open(cur, attester, id))
	uassert.Equal(t, 1, AttestationCount(id))
}

func TestSelfAttestRefused(cur realm, t *testing.T) {
	id := submit(cur, "gno.land/r/demo/cr_self", hash64("6"))
	uassert.AbortsContains(t, cur, "submitter cannot attest", func() { attest(cur, publisher, id) })
	testing.SetRealm(testing.NewUserRealm(attester))
	uassert.AbortsContains(t, cur, "64 hex", func() { Attest(cross(cur), id, "nothex") })
	uassert.AbortsContains(t, cur, "no such report", func() { attest(cur, attester, 99999) })
}

func TestDoubleAttestRefused(cur realm, t *testing.T) {
	id := submit(cur, "gno.land/r/demo/cr_double", hash64("7"))
	attest(cur, attester, id)
	uassert.AbortsContains(t, cur, "already attested", func() { attest(cur, attester, id) })
	testing.SkipHeights(MinWindow + 1)
	reveal(cur, id)
	open(cur, attester, id)
	// Opening moves it out of Sealed; it still cannot attest again.
	uassert.Equal(t, 1, AttestationCount(id))
}

func TestUnrevealedTimeout(cur realm, t *testing.T) {
	id := submit(cur, "gno.land/r/demo/cr_timeout", hash64("8"))
	attest(cur, attester, id)
	uassert.AbortsContains(t, cur, "not revealed yet", func() { open(cur, attester, id) })
	testing.SkipHeights(MinWindow + RevealWindow + 1)
	r := GetReport(id)
	uassert.Equal(t, StateUnrevealed, StateOf(r))
	uassert.AbortsContains(t, cur, "too late", func() { reveal(cur, id) })
	uassert.True(t, strings.Contains(Render("report/"+itoa(id)), "Never revealed"))
	uassert.True(t, strings.Contains(Render("api/report/"+itoa(id)), `"state":"unrevealed"`))
	_, _, ok := ScoreBy(r.PkgPath, publisher)
	uassert.False(t, ok)
}

func TestSubmitValidation(cur realm, t *testing.T) {
	testing.SetRealm(testing.NewUserRealm(publisher))
	c := commitOf(cfSalt, cfResult)
	const p = "gno.land/r/demo/cr_valid"
	uassert.AbortsContains(t, cur, "window must be", func() { Submit(cross(cur), p, hash64("9"), cfTool, "", c, 10) })
	uassert.AbortsContains(t, cur, "window must be", func() { Submit(cross(cur), p, hash64("9"), cfTool, "", c, MaxWindow+1) })
	uassert.AbortsContains(t, cur, "resultCommit", func() { Submit(cross(cur), p, hash64("9"), cfTool, "", "xyz", 0) })
	uassert.AbortsContains(t, cur, "invalid pkgPath", func() { Submit(cross(cur), "evil/x", hash64("9"), cfTool, "", c, 0) })
	id := Submit(cross(cur), p, hash64("9"), cfTool, "", c, 0)
	r := GetReport(id)
	uassert.Equal(t, r.Height+DefaultWindow, r.OpenUntil, "0 means the default window")
	uassert.Equal(t, 1, r.Version)
	uassert.AbortsContains(t, cur, "already submitted", func() { Submit(cross(cur), p, hash64("9"), cfTool, "", c, 0) })
	uassert.Equal(t, id, Latest(p).ID)
	uassert.True(t, LatestRevealed(p) == nil)
}

func TestRenderStates(cur realm, t *testing.T) {
	const p = "gno.land/r/demo/cr_render"
	id := submit(cur, p, hash64("a"))
	attest(cur, attester, id)
	page := Render("report/" + itoa(id))
	uassert.True(t, strings.Contains(page, "Sealed, open for attestations"), page)
	uassert.True(t, strings.Contains(page, "assayer attest "+itoa(id)), page)
	uassert.False(t, strings.Contains(page, "Gas as the state grows"), "no result while sealed")
	api := Render("api/report/" + itoa(id))
	uassert.True(t, strings.Contains(api, `"state":"open"`), api)
	uassert.True(t, strings.Contains(api, `"sealed":1`), api)
	uassert.True(t, strings.Contains(api, `"resultHash":""`), api)
	uassert.True(t, strings.Contains(Render("badge/"+p), "no revealed audit yet"))
	uassert.True(t, strings.Contains(Render(""), "1 sealed"))

	testing.SkipHeights(MinWindow + 1)
	reveal(cur, id)
	open(cur, attester, id)
	page = Render("report/" + itoa(id))
	uassert.True(t, strings.Contains(page, "Gas as the state grows"), page)
	uassert.True(t, strings.Contains(page, "Attested by 1 other wallet(s)"), page)
	uassert.True(t, strings.Contains(page, attester.String()), page)
	api = Render("api/report/" + itoa(id))
	uassert.True(t, strings.Contains(api, `"state":"revealed"`), api)
	uassert.True(t, strings.Contains(api, `"confirmations":1`), api)
	uassert.True(t, strings.Contains(api, `"resultHash":"`+sha(cfResult)+`"`), api)
	uassert.True(t, strings.Contains(api, `"salt":"`+cfSalt+`"`), api)
	uassert.True(t, strings.Contains(Render("badge/"+p), "Assayer 64/100"))
	uassert.True(t, strings.Contains(Render("api/stats"), `"board":"assayer3"`))
}

func TestNonCanonicalRevealRefused(cur realm, t *testing.T) {
	const scores = "064,92,61,11,89" // parses to 64, but is not the bytes Open recomputes
	as := publisher
	testing.SetRealm(testing.NewUserRealm(as))
	id := Submit(cross(cur), "gno.land/r/demo/cr_canon", hash64("b"), cfTool, "", commitOf(cfSalt, scores+"\n\n"), MinWindow)
	testing.SkipHeights(MinWindow + 1)
	testing.SetRealm(testing.NewUserRealm(as))
	uassert.AbortsContains(t, cur, "canonical", func() { Reveal(cross(cur), id, cfSalt, scores, "", "") })
	uassert.False(t, GetReport(id).Revealed)
}

// The CLI checks the same vectors (cli/internal/verify/commit_test.go).
func TestHashVectors(t *testing.T) {
	c := resultOf("64,92,61,11,89", "AddPost|O(n)|400|759381|1825|538", "AS-G04|high|board.gno|56")
	uassert.Equal(t, "42fba8a2c79c47ec5c14f02675eb18d94358cd57524e676f815eb8664928f1c0", commitOf("abababababababababababababababab", c))
	uassert.Equal(t, "fd1ca3a1717a54c5ce2be80ab08c1699b23505d48ed754e6eaea0caca21529ea", attestationOf(c, "g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex"))
	uassert.Equal(t, "53f6e876a240f857e62a4b7470e2428c9f1ea5b53307b0fa1c4069b4cf7009ff", sha(c))
}
