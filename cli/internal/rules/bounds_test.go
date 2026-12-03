package rules

import (
	"strings"
	"testing"

	"assayer/internal/source"
)

// boundsSrc holds the bounded patterns that engine 0.3 learned to leave
// alone, next to their unbounded twins, which must still be reported. As in
// the demo realms, a trailing `// AS-xxx` comment is the answer key and every
// other line must stay quiet. Each case mirrors a pattern seen on realms by
// other builders (docs/EVALUATION.md); the code is written for this test.
const boundsSrc = `package x

import (
	"chain"
	"chain/banker"
	"strings"
	"unicode/utf8"

	"gno.land/p/x/check"
)

const (
	MaxNotes = 30
	MaxName  = 16
	pageSize = 20
)

type Entry struct {
	Owner  address
	Amount int64
}

var (
	notes   []string // trimmed to MaxNotes, so quiet
	names   []string // AS-T01
	recent  [8]string
	styles  = []string{"plain", "stars", "flame"}
	units   = [4]int64{86400, 3600, 60, 1}
	entries = map[string]*Entry{} // AS-T01
	total   int64
	queue   []address // AS-T01
)

// AddNote keeps the newest MaxNotes notes.
func AddNote(cur realm, text string) {
	if len(text) > 140 {
		panic("too long")
	}
	notes = append(notes, text)
	if len(notes) > MaxNotes {
		notes = notes[len(notes)-MaxNotes:]
	}
}

// Join checks the name in a local helper.
func Join(cur realm, name string) {
	n := cleanName(name)
	names = append(names, n)
}

func cleanName(raw string) string {
	rs := []rune(strings.TrimSpace(raw))
	if len(rs) > MaxName {
		rs = rs[:MaxName]
	}
	return string(rs)
}

// Tag checks its argument with an imported validator.
func Tag(cur realm, key, label string) {
	if err := check.ValidateKey(key); err != nil {
		panic(err)
	}
	if utf8.RuneCountInString(label) > MaxName {
		panic("label too long")
	}
	names = append(names, key+label)
}

// Shout stores an unchecked string.
func Shout(cur realm, msg string) { // AS-T02
	names = append(names, msg)
}

// Deposit records a stored entry; it is looked up, not taken from the caller.
func Settle(cur realm, id string) {
	e := mustEntry(id)
	total -= e.Amount
	pay(cur, e.Owner, e.Amount)
}

func mustEntry(id string) *Entry {
	e := entries[id]
	if e == nil {
		panic("no entry")
	}
	return e
}

func pay(cur realm, to address, amount int64) {
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	b.SendCoins(cur.Address(), to, chain.Coins{{"ugnot", amount}})
}

// Sweep lets the caller choose where the coins go.
func Sweep(cur realm, to address, amount int64) { // AS-S01
	pay(cur, to, amount)
}

// Record adds to the entries map.
func Record(cur realm, id string, amount int64) {
	if len(id) > 32 {
		panic("id too long")
	}
	entries[id] = &Entry{Owner: cur.Previous().Address(), Amount: amount}
}

// Get asserts after a nil check.
func Get(id string) *Entry {
	var v any = entries[id]
	if v == nil {
		return nil
	}
	return v.(*Entry)
}

// Enqueue grows a queue that pops one at a time.
func Enqueue(cur realm) {
	if len(queue) > 0 {
		queue = queue[1:]
	}
	queue = append(queue, cur.Previous().Address())
}

func init() {
	for i := range recent {
		recent[i] = "-"
	}
}

func isStyle(s string) bool {
	for _, x := range styles {
		if x == s {
			return true
		}
	}
	return false
}

func span(s int64) string {
	out := ""
	for _, u := range units {
		if s >= u {
			out += "x"
		}
	}
	return out
}

func bar(v, n int) string {
	s := ""
	for i := 0; i < n; i++ {
		s += "#"
	}
	return s
}

func cells(parts ...string) string {
	s := ""
	for _, p := range parts {
		s += p
	}
	return s
}

func listNames() []string {
	out := []string{}
	for _, n := range names { // AS-G01
		out = append(out, n)
	}
	return out
}

// Render shows bounded pieces and one unbounded list.
func Render(path string) string {
	out := ""
	out += span(90) + bar(3, 10) + cells("a", "b") + bar(1, MaxName)
	for _, n := range notes {
		line := "- " + n
		line += "\n"
		out += line
	}
	for _, q := range queue { // AS-G02
		out += q.String() // AS-G03
	}
	for _, n := range listNames() {
		out += n
	}
	shown := 0
	for _, n := range names { // stops after pageSize: quiet
		if shown >= pageSize {
			break
		}
		shown++
		_ = n
	}
	return out
}
`

func TestBoundedPatterns(t *testing.T) {
	p := &source.Package{Files: []source.File{{Name: "x.gno", Body: boundsSrc}}, HasReadme: true}
	fs, err := Analyze(p)
	if err != nil {
		t.Fatal(err)
	}
	want := expected(p)
	have := got(fs)
	if strings.Join(want, "\n") != strings.Join(have, "\n") {
		t.Errorf("findings mismatch\nwant:\n  %s\ngot:\n  %s", strings.Join(want, "\n  "), strings.Join(have, "\n  "))
		for _, f := range fs {
			t.Logf("%s %s %s: %s", f.Rule, f.Severity, f.Loc(), f.Message)
		}
	}
}

func TestPrivilegedNameIsAWholeWord(t *testing.T) {
	for name, want := range map[string]bool{"SetFee": true, "Settle": false, "UpdateConfig": true, "Updater": false, "Admins": true, "Withdraw": true} {
		if got := isPrivilegedName(name); got != want {
			t.Errorf("isPrivilegedName(%q) = %v, want %v", name, got, want)
		}
	}
}

// trustedSrc pins engine 0.4: functions only a trusted caller can reach,
// amounts pinned to constants, payouts, keys that must already exist,
// balance checks made in a helper, and callbacks that stop after a constant
// count. Each sits next to an open twin that must still be reported.
const trustedSrc = `package y

import (
	"chain"
	"chain/banker"

	"gno.land/p/nt/avl/v0"
)

const (
	OneUnit = 1000000
	perPage = 20
)

var (
	admin     address
	responder address
	notes     = map[string]string{}
	balances  = map[string]int64{}
	credits   = map[string]int64{}
	members   = avl.NewTree()
	attestors = avl.NewTree()
)

func caller(cur realm) address { return cur.Previous().Address() }

func isGovAuthorized(cur realm) bool { return cur.Previous().Address() == admin }

// SetResponder is admin-only: an unvalidated address is the admin's call.
func SetResponder(cur realm, a address) {
	if caller(cur) != admin {
		panic("admin only")
	}
	responder = a
}

// SetAttestor is DAO-only.
func SetAttestor(cur realm, who address, note string) {
	if !isGovAuthorized(cur) {
		panic("unauthorized")
	}
	notes[who.String()] = note
}

// Record is oracle-only: the caller must be in the allowlist.
func Record(cur realm, txHash string) {
	who := cur.Previous().Address().String()
	raw := attestors.Get(who)
	if raw == nil {
		panic("not an attestor")
	}
	notes[txHash] = "seen"
}

// Note is open to anyone.
func Note(cur realm, key, text string) { // AS-T02
	if !cur.Previous().IsUserCall() {
		panic("user calls only")
	}
	notes[key] = text
}

// Ring writes under a key that must already exist.
func Ring(cur realm, id string) {
	n, ok := notes[id]
	if !ok {
		panic("unknown")
	}
	notes[id] = n + "!"
}

// Claim accepts only fixed allocations.
func Claim(cur realm, amount int64) {
	if amount != OneUnit && amount != 2*OneUnit {
		panic("bad allocation")
	}
	credits[cur.Previous().Address().String()] += amount
}

// Deposit trusts its argument.
func Deposit(cur realm, amount int64) { // AS-S04
	credits[cur.Previous().Address().String()] += amount
}

// Spend checks the balance in a helper, then pays out.
func Spend(cur realm, to address, amount int64) { // AS-S09
	owner := cur.Previous().Address().String()
	if reason := checkSpend(owner, amount); reason != "" {
		panic(reason)
	}
	balances[owner] = balances[owner] - amount
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	b.SendCoins(cur.Address(), to, chain.Coins{{"ugnot", amount}})
}

func checkSpend(owner string, amount int64) string {
	if amount > balances[owner] {
		return "balance too low"
	}
	return ""
}

func Latest() string {
	out := ""
	n := 0
	members.ReverseIterate("", "", func(k string, _ any) bool {
		out = k
		n++
		return n >= perPage
	})
	return out
}
`

func TestTrustedAndPinned(t *testing.T) {
	p := &source.Package{Files: []source.File{{Name: "y.gno", Body: trustedSrc}}, HasReadme: true}
	fs, err := Analyze(p)
	if err != nil {
		t.Fatal(err)
	}
	want := expected(p)
	var have []string
	for _, x := range got(fs) {
		if !strings.HasPrefix(x, "AS-T01") { // the maps are re-saved whole: true, but not what this test is about
			have = append(have, x)
		}
	}
	if strings.Join(want, "\n") != strings.Join(have, "\n") {
		t.Errorf("findings mismatch\nwant:\n  %s\ngot:\n  %s", strings.Join(want, "\n  "), strings.Join(have, "\n  "))
		for _, f := range fs {
			t.Logf("%s %s %s: %s", f.Rule, f.Severity, f.Loc(), f.Message)
		}
	}
}

// engine05Src pins engine 0.5: collections capped by refusing entries past a
// constant, written only in init, or grown only by an admin; caller checks in
// a helper that receives the caller's address; pagination; fixed arrays;
// token deposits pulled with TransferFrom. Each sits next to an open twin
// that must still be reported. A record owner (caller != p.owner) is not an
// admin: anyone can create a record and own it.
const engine05Src = `package z

import (
	"gno.land/p/demo/tokens/grc20"
	"gno.land/p/nt/avl/v0"
)

const (
	MaxInstruments = 10
	pageSize       = 20
)

type post struct {
	owner address
	body  string
}

var (
	admin       address
	agent       address
	teller      grc20.Teller
	instruments []string
	guests      []string // AS-T01
	challenges  []string
	markets     []string
	orders      []string // AS-T01
	comments    []string // AS-T01
	slots       [8]string
	screened    = map[string]string{}
	credits     = map[string]int64{} // AS-T01
	posts       = avl.NewTree()
)

func init() {
	for _, c := range []string{"not", "and", "or"} {
		challenges = append(challenges, c)
	}
}

// AddInstrument refuses past a constant: the list is capped.
func AddInstrument(cur realm, name string) {
	if len(instruments) >= MaxInstruments {
		panic("full")
	}
	if len(name) > 32 {
		panic("name too long")
	}
	instruments = append(instruments, name)
}

// Join adds anyone: the list grows without bound.
func Join(cur realm) {
	guests = append(guests, cur.Previous().Address().String())
}

// ListMarket is admin-only: the list is assumed small.
func ListMarket(cur realm, ticker string) {
	if cur.Previous().Address() != admin {
		panic("admin only")
	}
	markets = append(markets, ticker)
}

// Order is open.
func Order(cur realm) {
	orders = append(orders, cur.Previous().Address().String())
}

// Comment is gated by the post's owner, which anyone can be.
func Comment(cur realm, id string) {
	v := posts.Get(id)
	if v == nil {
		panic("no post")
	}
	p := v.(*post)
	if cur.Previous().Address() != p.owner {
		panic("owner only")
	}
	comments = append(comments, cur.Previous().Address().String())
}

// CheckAgent panics unless addr is the agent.
func CheckAgent(addr address) {
	if addr != agent {
		panic("not the agent")
	}
}

func assertAgent(cur realm) { CheckAgent(cur.Previous().Address()) }

// Screen is agent-only, through a helper given the caller's address.
func Screen(cur realm, wallet address, note string) {
	assertAgent(cur)
	screened[wallet.String()] = note
}

// DepositToken pulls the tokens it credits.
func DepositToken(cur realm, amount int64) {
	who := cur.Previous().Address()
	if err := teller.TransferFrom(who, cur.Address(), amount); err != nil {
		panic(err)
	}
	credits[who.String()] += amount
}

// DepositFree credits an amount nobody pays.
func DepositFree(cur realm, amount int64) { // AS-S04
	credits[cur.Previous().Address().String()] += amount
}

func CountInstruments() int {
	n := 0
	for range instruments {
		n++
	}
	return n
}

func CountGuests() int {
	n := 0
	for range guests { // AS-G01
		n++
	}
	return n
}

func CountChallenges() int {
	n := 0
	for range challenges {
		n++
	}
	return n
}

func CountMarkets() int {
	n := 0
	for range markets {
		n++
	}
	return n
}

func CountOrders() int {
	n := 0
	for range orders { // AS-G01
		n++
	}
	return n
}

func CountSlots() int {
	n := 0
	for _, s := range slots {
		if s != "" {
			n++
		}
	}
	return n
}

func Page(page int) int {
	n := 0
	posts.IterateByOffset(page*pageSize, pageSize, func(_ string, _ any) bool {
		n++
		return false
	})
	return n
}

func AllPosts() int {
	n := 0
	posts.Iterate("", "", func(_ string, _ any) bool { // AS-G01
		n++
		return false
	})
	return n
}
`

func TestEngine05Patterns(t *testing.T) {
	p := &source.Package{Files: []source.File{{Name: "z.gno", Body: engine05Src}}, HasReadme: true}
	fs, err := Analyze(p)
	if err != nil {
		t.Fatal(err)
	}
	want := expected(p)
	have := got(fs)
	if strings.Join(want, "\n") != strings.Join(have, "\n") {
		t.Errorf("findings mismatch\nwant:\n  %s\ngot:\n  %s", strings.Join(want, "\n  "), strings.Join(have, "\n  "))
		for _, f := range fs {
			t.Logf("%s %s %s: %s", f.Rule, f.Severity, f.Loc(), f.Message)
		}
	}
}
