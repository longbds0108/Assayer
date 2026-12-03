# Assayer report: `gno.land/r/gnoland/blog`

**🟢 87/100 · 2 medium, 16 low**

| Overall | Security | State | Cost | Quality |
|---|---|---|---|---|
| 🟢 **87** | 🟢 84 | 🟢 100 | 🟢 100 | 🟡 52 |

Source sha256 `52fd9360993138a7b23db250131f8ef22ec55f2b0fe892ec5eb16d1b79d73a78` · admin.gno, gnoblog.gno, util.gno · assayer/0.5.0 engine:6eba2e0d9474

## Advisory findings

Static rules read the code and can be wrong. Each finding carries its rule's confidence: how often that rule was right on a held-out sample of other builders' realms ([docs/EVALUATION.md](https://github.com/longbds0108/Assayer/blob/main/docs/EVALUATION.md)).

### Security

- **AS-S09** `medium` Address argument used without IsValid() · `admin.gno:99` · advisory, low confidence (0 of 3 right on held-out sample E)
  Address argument `addr` of ModAddCommenter is used without `addr.IsValid()`.
  ```go
  99: func ModAddCommenter(_ realm, addr address) {
  ```
- **AS-S09** `medium` Address argument used without IsValid() · `admin.gno:104` · advisory, low confidence (0 of 3 right on held-out sample E)
  Address argument `addr` of ModDelCommenter is used without `addr.IsValid()`.
  ```go
  104: func ModDelCommenter(_ realm, addr address) {
  ```
### Quality

- **AS-Q03** `low` No README · `admin.gno:1` · check of fact
  No README.md next to the package.
- **AS-Q02** `low` Exported function without a doc comment · `admin.gno:26` · check of fact
  Exported AdminSetAdminAddr has no doc comment.
  ```go
  26: func AdminSetAdminAddr(_ realm, addr address) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `admin.gno:31` · check of fact
  Exported AdminSetInPause has no doc comment.
  ```go
  31: func AdminSetInPause(_ realm, state bool) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `admin.gno:36` · check of fact
  Exported AdminAddModerator has no doc comment.
  ```go
  36: func AdminAddModerator(_ realm, addr address) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `admin.gno:41` · check of fact
  Exported AdminRemoveModerator has no doc comment.
  ```go
  41: func AdminRemoveModerator(_ realm, addr address) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `admin.gno:46` · check of fact
  Exported NewPostProposalRequest has no doc comment.
  ```go
  46: func NewPostProposalRequest(cur realm, slug, title, body, publicationDate, authors, tags string) dao.ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `admin.gno:64` · check of fact
  Exported ModAddPost has no doc comment.
  ```go
  64: func ModAddPost(_ realm, slug, title, body, publicationDate, authors, tags string) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `admin.gno:85` · check of fact
  Exported ModEditPost has no doc comment.
  ```go
  85: func ModEditPost(_ realm, slug, title, body, publicationDate, authors, tags string) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `admin.gno:94` · check of fact
  Exported ModRemovePost has no doc comment.
  ```go
  94: func ModRemovePost(_ realm, slug string) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `admin.gno:99` · check of fact
  Exported ModAddCommenter has no doc comment.
  ```go
  99: func ModAddCommenter(_ realm, addr address) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `admin.gno:104` · check of fact
  Exported ModDelCommenter has no doc comment.
  ```go
  104: func ModDelCommenter(_ realm, addr address) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `admin.gno:109` · check of fact
  Exported ModDelComment has no doc comment.
  ```go
  109: func ModDelComment(_ realm, slug string, index int) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `gnoblog.gno:14` · check of fact
  Exported AddComment has no doc comment.
  ```go
  14: func AddComment(_ realm, postSlug, comment string) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `gnoblog.gno:23` · check of fact
  Exported Render has no doc comment.
  ```go
  23: func Render(path string) string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `gnoblog.gno:27` · check of fact
  Exported RenderLastPostsWidget has no doc comment.
  ```go
  27: func RenderLastPostsWidget(limit int) string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `gnoblog.gno:31` · check of fact
  Exported PostExists has no doc comment.
  ```go
  31: func PostExists(slug string) bool {
  ```

Run `assayer explain <rule>` for the risk, the attacker's view and the fix.

<details><summary>Score breakdown</summary>

| Category | Points | Reason |
|---|---|---|
| security | −8 | AS-S09 medium at admin.gno:99 |
| security | −8 | AS-S09 medium at admin.gno:104 |
| quality | −3 | AS-Q03 low at admin.gno:1 |
| quality | −3 | AS-Q02 low at admin.gno:26 |
| quality | −3 | AS-Q02 low at admin.gno:31 |
| quality | −3 | AS-Q02 low at admin.gno:36 |
| quality | −3 | AS-Q02 low at admin.gno:41 |
| quality | −3 | AS-Q02 low at admin.gno:46 |
| quality | −3 | AS-Q02 low at admin.gno:64 |
| quality | −3 | AS-Q02 low at admin.gno:85 |
| quality | −3 | AS-Q02 low at admin.gno:94 |
| quality | −3 | AS-Q02 low at admin.gno:99 |
| quality | −3 | AS-Q02 low at admin.gno:104 |
| quality | −3 | AS-Q02 low at admin.gno:109 |
| quality | −3 | AS-Q02 low at gnoblog.gno:14 |
| quality | −3 | AS-Q02 low at gnoblog.gno:23 |
| quality | −3 | AS-Q02 low at gnoblog.gno:27 |
| quality | −3 | AS-Q02 low at gnoblog.gno:31 |

Overall = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality; capped at 49 when any finding is critical.

</details>
