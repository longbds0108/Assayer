# Assayer report: `gno.land/r/gov/dao`

**🟢 87/100 · 28 low**

| Overall | Security | State | Cost | Quality |
|---|---|---|---|---|
| 🟢 **87** | 🟢 100 | 🟢 100 | 🟢 100 | 🔴 16 |

Source sha256 `1c225edf0f04ff0eaf4f1105c07070e7f7eeb79f8d1a9c59118e317ee1854071` · proxy.gno, types.gno · assayer/0.5.0 engine:6eba2e0d9474

## Advisory findings

Static rules read the code and can be wrong. Each finding carries its rule's confidence: how often that rule was right on a held-out sample of other builders' realms ([docs/EVALUATION.md](https://github.com/longbds0108/Assayer/blob/main/docs/EVALUATION.md)).

### Quality

- **AS-Q03** `low` No README · `proxy.gno:1` · check of fact
  No README.md next to the package.
- **AS-Q02** `low` Exported function without a doc comment · `proxy.gno:93` · check of fact
  Exported MustVoteOnProposal has no doc comment.
  ```go
  93: func MustVoteOnProposal(cur realm, r VoteRequest) {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `proxy.gno:117` · check of fact
  Exported MustGetProposal has no doc comment.
  ```go
  117: func MustGetProposal(pid ProposalID) *Proposal {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `proxy.gno:225` · check of fact
  Exported AllowedDAOs has no doc comment.
  ```go
  225: func AllowedDAOs() []string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `proxy.gno:231` · check of fact
  Exported InAllowedDAOs has no doc comment.
  ```go
  231: func InAllowedDAOs(pkg string) bool {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:13` · check of fact
  Exported String has no doc comment.
  ```go
  13: func (pid ProposalID) String() string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:34` · check of fact
  Exported NewVoteRequest has no doc comment.
  ```go
  34: func NewVoteRequest(option VoteOption, proposalID ProposalID) VoteRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:41` · check of fact
  Exported NewVoteRequestWithMetadata has no doc comment.
  ```go
  41: func NewVoteRequestWithMetadata(option VoteOption, proposalID ProposalID, metadata interface{}) VoteRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:49` · check of fact
  Exported NewProposalRequest has no doc comment.
  ```go
  49: func NewProposalRequest(title string, description string, executor Executor) ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:57` · check of fact
  Exported NewProposalRequestWithFilter has no doc comment.
  ```go
  57: func NewProposalRequestWithFilter(title string, description string, executor Executor, filter Filter) ProposalRequest {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:75` · check of fact
  Exported Title has no doc comment.
  ```go
  75: func (p *ProposalRequest) Title() string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:79` · check of fact
  Exported Description has no doc comment.
  ```go
  79: func (p *ProposalRequest) Description() string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:83` · check of fact
  Exported Filter has no doc comment.
  ```go
  83: func (p *ProposalRequest) Filter() Filter {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:97` · check of fact
  Exported Author has no doc comment.
  ```go
  97: func (p *Proposal) Author() address {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:101` · check of fact
  Exported Title has no doc comment.
  ```go
  101: func (p *Proposal) Title() string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:105` · check of fact
  Exported Description has no doc comment.
  ```go
  105: func (p *Proposal) Description() string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:109` · check of fact
  Exported ExecutorString has no doc comment.
  ```go
  109: func (p *Proposal) ExecutorString() string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:117` · check of fact
  Exported ExecutorCreationRealm has no doc comment.
  ```go
  117: func (p *Proposal) ExecutorCreationRealm() string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:125` · check of fact
  Exported AllowedDAOs has no doc comment.
  ```go
  125: func (p *Proposal) AllowedDAOs() []string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:134` · check of fact
  Exported NewProposals has no doc comment.
  ```go
  134: func NewProposals() *Proposals {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:138` · check of fact
  Exported SetProposal has no doc comment.
  ```go
  138: func (ps *Proposals) SetProposal(p *Proposal) ProposalID {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:148` · check of fact
  Exported GetProposal has no doc comment.
  ```go
  148: func (ps *Proposals) GetProposal(pid ProposalID) *Proposal {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:235` · check of fact
  Exported String has no doc comment.
  ```go
  235: func (e *SimpleExecutor) String() string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:239` · check of fact
  Exported CreationRealm has no doc comment.
  ```go
  239: func (e *SimpleExecutor) CreationRealm() string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:243` · check of fact
  Exported NewSafeExecutor has no doc comment.
  ```go
  243: func NewSafeExecutor(e Executor) *SafeExecutor {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:255` · check of fact
  Exported Execute has no doc comment.
  ```go
  255: func (e *SafeExecutor) Execute(cur realm) error {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:279` · check of fact
  Exported String has no doc comment.
  ```go
  279: func (e *SafeExecutor) String() string {
  ```
- **AS-Q02** `low` Exported function without a doc comment · `types.gno:283` · check of fact
  Exported CreationRealm has no doc comment.
  ```go
  283: func (e *SafeExecutor) CreationRealm() string {
  ```

Run `assayer explain <rule>` for the risk, the attacker's view and the fix.

<details><summary>Score breakdown</summary>

| Category | Points | Reason |
|---|---|---|
| quality | −3 | AS-Q03 low at proxy.gno:1 |
| quality | −3 | AS-Q02 low at proxy.gno:93 |
| quality | −3 | AS-Q02 low at proxy.gno:117 |
| quality | −3 | AS-Q02 low at proxy.gno:225 |
| quality | −3 | AS-Q02 low at proxy.gno:231 |
| quality | −3 | AS-Q02 low at types.gno:13 |
| quality | −3 | AS-Q02 low at types.gno:34 |
| quality | −3 | AS-Q02 low at types.gno:41 |
| quality | −3 | AS-Q02 low at types.gno:49 |
| quality | −3 | AS-Q02 low at types.gno:57 |
| quality | −3 | AS-Q02 low at types.gno:75 |
| quality | −3 | AS-Q02 low at types.gno:79 |
| quality | −3 | AS-Q02 low at types.gno:83 |
| quality | −3 | AS-Q02 low at types.gno:97 |
| quality | −3 | AS-Q02 low at types.gno:101 |
| quality | −3 | AS-Q02 low at types.gno:105 |
| quality | −3 | AS-Q02 low at types.gno:109 |
| quality | −3 | AS-Q02 low at types.gno:117 |
| quality | −3 | AS-Q02 low at types.gno:125 |
| quality | −3 | AS-Q02 low at types.gno:134 |
| quality | −3 | AS-Q02 low at types.gno:138 |
| quality | −3 | AS-Q02 low at types.gno:148 |
| quality | −3 | AS-Q02 low at types.gno:235 |
| quality | −3 | AS-Q02 low at types.gno:239 |
| quality | −3 | AS-Q02 low at types.gno:243 |
| quality | −3 | AS-Q02 low at types.gno:255 |
| quality | −3 | AS-Q02 low at types.gno:279 |
| quality | −3 | AS-Q02 low at types.gno:283 |

Overall = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality; capped at 49 when any finding is critical.

</details>
