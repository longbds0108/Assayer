package rules

import (
	"fmt"
	"sort"
	"strings"
)

// Categories, in report order.
const (
	Security = "security"
	State    = "state"
	Cost     = "cost"
	Quality  = "quality"
)

// Severities, most severe first.
const (
	Critical = "critical"
	High     = "high"
	Medium   = "medium"
	Low      = "low"
	Info     = "info"
)

var severityRank = map[string]int{Critical: 4, High: 3, Medium: 2, Low: 1, Info: 0}

// Rank orders severities; higher is worse.
func Rank(sev string) int { return severityRank[sev] }

// Lower returns the next milder severity.
func Lower(sev string) string {
	switch sev {
	case Critical:
		return High
	case High:
		return Medium
	case Medium:
		return Low
	}
	return Info
}

// Rule is one deterministic check and its explain card.
type Rule struct {
	ID       string
	Category string
	Severity string // default; some rules pick a level per finding
	Title    string
	Risk     string
	Attacker string
	Check    string
	Fix      string
	Example  string
}

// Catalog holds every rule, keyed by ID.
var Catalog = map[string]Rule{}

func add(r Rule) { Catalog[r.ID] = r }

// Lookup finds a rule by ID, case-insensitively, accepting "S01" for "AS-S01".
func Lookup(id string) (Rule, bool) {
	id = strings.ToUpper(strings.TrimSpace(id))
	if !strings.HasPrefix(id, "AS-") {
		id = "AS-" + id
	}
	r, ok := Catalog[id]
	return r, ok
}

// IDs returns all rule IDs in category order.
func IDs() []string {
	order := map[string]int{Security: 0, State: 1, Cost: 2, Quality: 3}
	ids := make([]string, 0, len(Catalog))
	for id := range Catalog {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := Catalog[ids[i]], Catalog[ids[j]]
		if order[a.Category] != order[b.Category] {
			return order[a.Category] < order[b.Category]
		}
		return a.ID < b.ID
	})
	return ids
}

// Card renders the explain card of a rule as markdown.
func (r Rule) Card() string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s · %s\n\n", r.ID, r.Title)
	fmt.Fprintf(&b, "**Category:** %s · **Severity:** %s\n\n", r.Category, r.Severity)
	fmt.Fprintf(&b, "**Risk.** %s\n\n", r.Risk)
	if r.Attacker != "" {
		fmt.Fprintf(&b, "**Attacker's view.** %s\n\n", r.Attacker)
	}
	fmt.Fprintf(&b, "**What to check.** %s\n\n", r.Check)
	fmt.Fprintf(&b, "**Fix.** %s\n", r.Fix)
	if r.Example != "" {
		fmt.Fprintf(&b, "\n```go\n%s\n```\n", strings.TrimSpace(r.Example))
	}
	return b.String()
}

func init() {
	// ---- Security ----
	add(Rule{
		ID: "AS-S01", Category: Security, Severity: Critical,
		Title:    "Coins sent from a crossing function with no caller check",
		Risk:     "The realm's banker sends coins, but nothing restricts who can trigger it. Every coin the realm holds is up for grabs.",
		Attacker: "Call the function with my own address as the recipient and drain the realm in one transaction.",
		Check:    "Is there an owner/admin check (cur.Previous().Address() compared to an owner, ownable.AssertOwnedBy, guard.OnlyOwner) before SendCoins? Is the amount bounded by what this caller is owed?",
		Fix:      "Check the caller before moving funds, and only send what the caller is entitled to.",
		Example: `func Sweep(cur realm, to address) {
	guard.OnlyOwner(cur.Previous().Address(), admin)
	guard.RequireValidAddr(to, "to")
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	b.SendCoins(cur.Address(), to, b.GetCoins(cur.Address()))
}`,
	})
	add(Rule{
		ID: "AS-S02", Category: Security, Severity: Critical,
		Title:    "Mint or IssueCoin with no caller check",
		Risk:     "Anyone can create new tokens or coins, which inflates the supply to worthless.",
		Attacker: "Mint myself a billion tokens, dump them on every pool that lists the token.",
		Check:    "Who is allowed to mint? Is that check done in this function, before Mint/IssueCoin?",
		Fix:      "Restrict minting to an admin or minter role, ideally with ownable so the role can rotate.",
		Example: `func Mint(cur realm, to address, amount int64) {
	owner.AssertOwnedBy(cur.Previous().Address())
	ledger.Mint(to, amount)
}`,
	})
	add(Rule{
		ID: "AS-S03", Category: Security, Severity: High,
		Title:    "Balance decreased without checking it is large enough",
		Risk:     "A value is subtracted and written back to state with no prior `amount <= balance` comparison. Balances go negative (int) or wrap to huge numbers (uint).",
		Attacker: "Withdraw more than I deposited; the negative balance is the realm's loss.",
		Check:    "Is the subtrahend compared with the balance before the subtraction? Is a negative amount rejected?",
		Fix:      "Compare first, or use guard.SafeSub, which panics on negative amounts and insufficient balance.",
		Example:  `balances.Set(key, guard.SafeSub(bal, amount))`,
	})
	add(Rule{
		ID: "AS-S04", Category: Security, Severity: High,
		Title:    "Deposit credited from an argument, not from coins actually sent",
		Risk:     "The function credits the caller with an `amount` parameter but never reads banker.OriginSend(), so a deposit costs nothing.",
		Attacker: "Call Deposit(1_000_000_000) without attaching any coins, then withdraw real coins.",
		Check:    "Does the function read banker.OriginSend() (or the realm balance delta), check the denom and use that amount?",
		Fix:      "Credit exactly what was sent, in the expected denom.",
		Example: `func Deposit(cur realm) {
	sent := banker.OriginSend()
	amount := sent.AmountOf("ugnot")
	guard.RequirePositive(amount, "deposit")
	caller := cur.Previous().Address()
	balances.Set(caller.String(), guard.SafeAdd(balanceOf(caller), amount))
}`,
	})
	add(Rule{
		ID: "AS-S05", Category: Security, Severity: Medium,
		Title:    "Block height or time used as randomness",
		Risk:     "`ChainHeight() % n` or `time.Now() % n` is known before the transaction lands, so the \"random\" pick is predictable.",
		Attacker: "Compute the winning height off-chain and submit my transaction for that block.",
		Check:    "Does anything of value depend on the result (lotteries, rewards, ordering)?",
		Fix:      "Use commit-reveal, or a randomness source with a commitment (e.g. a VRF oracle).",
	})
	add(Rule{
		ID: "AS-S06", Category: Security, Severity: Medium,
		Title:    "Privileged-looking function writes state with no caller check",
		Risk:     "Set/Update/Delete/Remove/Withdraw/Mint/Burn/Pause/Admin/Config functions usually belong to an admin, but this one lets anyone change state.",
		Attacker: "Change the configuration (fees, titles, limits) to whatever suits me.",
		Check:    "Is this function meant to be public? If not, where is the owner check?",
		Fix:      "Check the caller, e.g. with ownable or guard.OnlyOwner.",
		Example: `func UpdateFee(cur realm, fee int64) {
	owner.AssertOwnedBy(cur.Previous().Address())
	feeBps = fee
}`,
	})
	add(Rule{
		ID: "AS-S07", Category: Security, Severity: Low,
		Title: "Hard-coded admin that can never change",
		Risk:  "The admin/owner address is fixed at deploy and no function reassigns it. A lost or leaked key cannot be rotated out.",
		Check: "Is there any way to transfer or renounce the role?",
		Fix:   "Store the role in ownable and expose TransferOwnership.",
		Example: `var owner = ownable.NewWithAddress("g1...")

func TransferOwnership(cur realm, to address) {
	if err := owner.TransferOwnership(0, cur, to); err != nil {
		panic(err)
	}
}`,
	})
	add(Rule{
		ID: "AS-S08", Category: Security, Severity: Low,
		Title: "Unchecked type assertion on a value read from state",
		Risk:  "`v.(T)` panics if the stored value has another type (or is nil), which can brick an exported function.",
		Check: "Can the key be missing? Can another code path store a different type?",
		Fix:   "Use the comma-ok form and handle the miss.",
		Example: `addr, ok := v.(address)
if !ok {
	return address("")
}`,
	})
	add(Rule{
		ID: "AS-S09", Category: Security, Severity: Medium,
		Title:   "Address argument used without IsValid()",
		Risk:    "An address parameter receives coins or is written to state without validation; a typo or empty address burns funds or corrupts state.",
		Check:   "Is `addr.IsValid()` checked before use?",
		Fix:     "Validate the address first.",
		Example: `guard.RequireValidAddr(to, "to")`,
	})

	// ---- State ----
	add(Rule{
		ID: "AS-T01", Category: State, Severity: High,
		Title: "Package-level slice or map written by a transaction",
		Risk: "Gno persists a package-level slice or map as one object: every write re-saves all of it, so each call gets more expensive as it grows " +
			"(see docs/resources/gno-data-structures.md). An avl.Tree only persists the nodes that changed. Slices are reported high, maps medium.",
		Attacker: "Spam cheap writes until the next honest call no longer fits in the gas limit.",
		Check:    "Is the collection unbounded? Does Assayer's gas measurement show O(n) for the functions that write it?",
		Fix:      "Move the collection to an avl.Tree keyed by a padded id.",
		Example: `var posts = avl.NewTree() // padded id -> *Post

func AddPost(cur realm, body string) int {
	id := nextID
	nextID++
	posts.Set(pad(id), &Post{Body: body})
	return id
}`,
	})
	add(Rule{
		ID: "AS-T02", Category: State, Severity: Medium,
		Title:    "Unbounded string stored into a collection",
		Risk:     "A string/[]byte argument is stored into a growing collection with no length check, so one call can bloat the realm's storage.",
		Attacker: "Post a megabyte; every reader that renders or iterates the collection pays for it.",
		Check:    "Is `len(arg)` checked before storing?",
		Fix:      "Cap the length.",
		Example:  `guard.RequireMaxLen(body, 280, "body")`,
	})
	add(Rule{
		ID: "AS-T03", Category: State, Severity: Medium,
		Title: "Slice element removed by shifting",
		Risk:  "`x = append(x[:i], x[i+1:]...)` copies every later element and re-saves the whole slice: O(n) per delete.",
		Check: "How large can the slice grow?",
		Fix:   "Keep the items in an avl.Tree and call tree.Remove(key).",
	})
	add(Rule{
		ID: "AS-T04", Category: State, Severity: Medium,
		Title:   "Unbounded slice argument",
		Risk:    "A slice argument is iterated or stored with no length limit, so the caller decides how much work and storage the call costs.",
		Check:   "Is `len(arg)` checked?",
		Fix:     "Limit the number of items.",
		Example: `guard.RequireMaxItems(len(ids), 50, "ids")`,
	})

	// ---- Cost ----
	add(Rule{
		ID: "AS-G01", Category: Cost, Severity: High,
		Title:    "Unbounded iteration over state",
		Risk:     "A loop walks a whole state collection (`range`, `len(x)` loop, or `Iterate(\"\", \"\", …)`). Its gas grows with the collection until the call fails. High in a transaction, medium in a getter, one level lower with an early exit.",
		Attacker: "Grow the collection until the function is unusable.",
		Check:    "Can the collection grow without bound? Does Assayer's measurement show O(n)?",
		Fix:      "Walk a bounded page with pager.Of(tree, offset, limit, reverse), or keep an index that answers the question directly.",
	})
	add(Rule{
		ID: "AS-G02", Category: Cost, Severity: Medium,
		Title: "Render walks all state",
		Risk:  "Render iterates every entry, so the page gets slower with every entry until gnoweb queries time out or run out of gas.",
		Check: "Does the page need every entry at once?",
		Fix:   "Paginate.",
		Example: `func Render(path string) string {
	offset, limit := pager.Parse(path)
	page := pager.Of(posts, offset, limit, true)
	var b strings.Builder
	for _, it := range page.Items {
		b.WriteString(it.Value.(*Post).Body + "\n")
	}
	b.WriteString(page.Nav(""))
	return b.String()
}`,
	})
	add(Rule{
		ID: "AS-G03", Category: Cost, Severity: Low,
		Title: "String concatenation in a loop",
		Risk:  "`s += …` inside a loop copies the whole string each time: O(n²) bytes.",
		Check: "How many iterations can the loop run?",
		Fix:   "Use strings.Builder.",
	})
	add(Rule{
		ID: "AS-G04", Category: Cost, Severity: High,
		Title: "Nested loops over state (O(n²))",
		Risk:  "Two nested loops both walk state, so gas grows with the square of the size. A few hundred entries are enough to exhaust the gas limit.",
		Check: "What question does the inner loop answer? Can an index answer it?",
		Fix:   "Maintain a secondary avl index updated on every write (e.g. count -> author) and read it in O(log n).",
	})

	// ---- Quality ----
	add(Rule{
		ID: "AS-Q01", Category: Quality, Severity: Medium,
		Title: "No tests",
		Risk:  "The package has no *_test.gno or filetest, so nothing guards its behavior across changes.",
		Check: "Are the critical paths (funds, access control) covered?",
		Fix:   "Add *_test.gno unit tests and filetests for the crossing functions.",
	})
	add(Rule{
		ID: "AS-Q02", Category: Quality, Severity: Low,
		Title: "Exported function without a doc comment",
		Risk:  "Users read the realm on gnoweb; undocumented entry points are guesswork.",
		Check: "Does every exported function say what it does and who may call it?",
		Fix:   "Add a `// Name …` comment above the function.",
	})
	add(Rule{
		ID: "AS-Q03", Category: Quality, Severity: Low,
		Title: "No README",
		Risk:  "Without a README the purpose and the trust assumptions of the package are undocumented.",
		Check: "Is there a README.md next to gnomod.toml?",
		Fix:   "Add a README.md: purpose, entry points, admin powers.",
	})
	add(Rule{
		ID: "AS-Q04", Category: Quality, Severity: Medium,
		Title: "gno lint reports a problem",
		Risk:  "`gno lint` found type errors or issues that will likely fail at deploy.",
		Check: "Run `gno lint <dir>` and read the message.",
		Fix:   "Fix what lint reports before deploying.",
	})
}
