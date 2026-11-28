# Assayer — Đặc tả kỹ thuật

> **Ý tưởng:** Công cụ phân tích file `.gno` **trước khi deploy**:
> (1) phát hiện các lỗi logic phổ biến, (2) cảnh báo cấu trúc state/realm chưa tối ưu, (3) ước lượng chi phí thực thi, (4) có AI hỗ trợ.
>
> Gnome Tavern Hackathon. Hạn nộp: **18/12/2026, 08:00 giờ Việt Nam**.
> Tên dự án không được bắt đầu bằng "Gno". *Assayer* là người thẩm định quặng: vừa kiểm tra thật hay giả, vừa định giá. Hai việc đó tương ứng với audit lỗi và ước lượng chi phí.
>
> Ký hiệu: ✅ đã có trong repo · ⬜ cần code

---

## 1. Kỹ thuật lấy từ 2 đội (chỉ lấy ý, tự viết lại code)

| Kỹ thuật | Lấy từ | Assayer dùng thế nào |
|---|---|---|
| Luật kiểm tra **tất định**, mỗi luật có mã riêng (RC-01…RC-08) | RealmCheck | Bộ luật `AS-Sxx` / `AS-Txx` / `AS-Gxx` / `AS-Qxx`, kết quả lặp lại được 100% |
| Trừ điểm theo mức độ nghiêm trọng, thang 0–100 | RealmCheck | Mỗi hạng mục bắt đầu từ 100, trừ theo mức độ (mục 5) |
| **Trích đúng dòng code** cho mỗi lỗi | RealmCheck | Mỗi lỗi có `file:dòng`, kèm nội dung dòng code |
| Thẻ **"explain"**: rủi ro, góc nhìn kẻ tấn công, cần kiểm tra gì, cách sửa | RealmCheck | `assayer explain AS-S03` |
| Lấy mã nguồn **trực tiếp từ testnet** theo đường dẫn realm | RealmCheck, GnoSage | `assayer audit gno.land/r/x/y`: audit realm đã deploy, ngoài thư mục local |
| Realm demo **cố ý chứa lỗi** để thử | RealmCheck | ✅ `demo/r/slowboard`, ✅ `demo/r/leakyvault` |
| Package `p/` để dự án khác import | RealmCheck (`auditrules`) | ✅ `p/assayer/pager` (cách sửa lỗi duyệt không giới hạn), ✅ `p/assayer/guard` (kiểm tra quyền, giới hạn input) |
| Realm lưu báo cáo (đường dẫn, hash mã nguồn, điểm, lỗi), có `Render` | RealmCheck, GnoSage | ✅ `r/assayer/board` |
| **Chế độ agent qua MCP** cho coding agent | RealmCheck | ✅ `assayer mcp`: cung cấp các tool `audit_dir`, `audit_realm`, `estimate_gas`, `explain_rule` |
| Link chia sẻ báo cáo | RealmCheck | Trang gnoweb `/r/<ns>/board:report/<id>` |
| "Kiểm tra tất định làm phần chính, **LLM chỉ viết nhận xét**" | GnoSage | AI viết nhận xét và gợi ý sửa, **không bao giờ quyết định điểm** |
| **Điểm theo hạng mục** | GnoSage | Security · State · Cost · Quality |
| **Lưu lịch sử theo phiên bản**, không ghi đè | GnoSage | ✅ Mỗi package có lịch sử phiên bản, hiện ▲/▼ gas giữa các lần deploy |
| Tự quét realm mới, **chạy định kỳ qua GitHub Actions** | GnoSage | ✅ `assayer watch`, chạy theo lịch qua GitHub Actions |
| Kiểm tra lint, có test hay không, có docs hay không | GnoSage | Hạng mục Quality (`AS-Qxx`) |
| LLM dùng gói miễn phí (Groq) | GnoSage | Hỗ trợ API dạng OpenAI (Groq) **hoặc** Anthropic |
| Web dashboard đọc dữ liệu qua RPC | GnoSage | ✅ dApp `assayer serve`: audit, đo gas, ký báo cáo bằng ví Adena, đọc `board` qua `vm/qrender` (JSON `api/...`) |
| **Mới, cả hai đội chưa có:** đo gas/storage | — | Đo offline qua filetest **và** đo chính xác bằng `gnokey -simulate only` (mục 4) |

> Ghi nhận cảm hứng trong README (đã có sẵn). Repo của RealmCheck dùng giấy phép MIT, nhưng chúng ta **không sao chép code** của đội nào.

---

## 2. Kiến trúc

```
assayer/
├── gno/
│   ├── p/assayer/pager/v0/     ✅ phân trang avl.Tree có giới hạn
│   ├── p/assayer/guard/v0/     ✅ OnlyOwner, RequireMaxLen, RequireValidAddr, SafeSub
│   └── r/assayer/board/        ✅ realm lưu báo cáo audit, có phiên bản, Render, badge
├── demo/
│   ├── r/slowboard/            ✅ lỗi về state và gas (AS-T*, AS-G*)
│   ├── r/leakyvault/           ✅ lỗi logic và bảo mật (AS-S*)
│   ├── r/fastboard/            ✅ bản đã sửa của slowboard (để demo trước/sau)
│   └── bench/slowboard.json    ✅ cấu hình đo gas
├── cli/                        ✅ Go, chỉ dùng thư viện chuẩn
│   ├── cmd/assayer/main.go
│   └── internal/{source,rules,gas,score,report,ai,chain,mcp}
└── .github/workflows/assayer.yml  ✅ mẫu CI cho người dùng (+ watch.yml)
```

Luồng xử lý:

```
.gno (thư mục local hoặc lấy từ testnet)
   │
   ├─► [1] Phân tích tĩnh (go/ast) ─► lỗi Security / State / Cost / Quality, kèm file:dòng
   ├─► [2] Ước lượng gas
   │       ├─ offline: tự sinh filetest → `gno test -v` → gas + storage
   │       └─ chain:   gnodev hoặc Onyx → `gnokey ... -simulate only`
   │       → fit độ phức tạp O(…) → dự báo khi nào vượt giới hạn gas
   ├─► [3] Chấm điểm (tất định)
   ├─► [4] AI: đọc mã nguồn + kết quả → nhận xét, khả năng báo nhầm, bản vá gợi ý
   └─► [5] report.md / report.json → `assayer submit` → r/assayer/board
```

**Phần Gno đã chạy `gno test` + `gno lint` với gno v1.8.0 (cần `gnowork.toml` ở gốc repo để board import được pager).** Chạy lại:

```bash
cd gno/p/assayer/pager/v0 && gno test -v .
cd gno/r/assayer/board    && gno test -v .
```

Lưu ý cú pháp v1.8: hàm crossing `func F(cur realm, …)`, gọi bằng `F(cross(cur), …)`, người gọi là `cur.Previous().Address()`, địa chỉ của realm là `cur.Address()`, banker tạo bằng `banker.NewBanker(banker.BankerTypeRealmSend, cur)`. Gno type-check theo Go 1.18, nên **không** dùng `for range N`, `min`, `max`, `clear` hay generics.

---

## 3. Bộ luật phân tích tĩnh

Cách làm: dùng `go/parser` để parse các file `.gno` (cú pháp tương thích Go) rồi duyệt AST.

Thông tin cần thu thập trước:
- **Biến state:** các `var` cấp package, phân loại slice, map, `*avl.Tree` (nhận ra qua `avl.NewTree()`; chú ý alias import) hoặc giá trị đơn.
- **Hàm crossing:** tham số đầu tiên có kiểu `realm`.
- **"Có kiểm tra người gọi":** thân hàm có `Previous()`, `OriginCaller`, `AssertOriginCall`, `ownable`, `AssertOwnedBy…`, hoặc một hàm do realm tự định nghĩa có tên chứa `assert`, `only`, `require` + `admin`/`owner`.

### 3.1 Security: lỗi logic phổ biến

| ID | Mức | Phát hiện | Cách sửa |
|---|---|---|---|
| AS-S01 | critical | `SendCoins` của banker trong hàm crossing **không** kiểm tra người gọi | Kiểm tra quyền trước khi chuyển tiền |
| AS-S02 | critical | Gọi `Mint`/`IssueCoin` trong hàm crossing không kiểm tra người gọi | Chỉ admin hoặc minter được mint |
| AS-S03 | high | Trừ số dư (`x - amount`, `-=`) rồi ghi vào state mà **không** có phép so sánh `amount <= x` / `x < amount` trước đó trong hàm | Kiểm tra đủ số dư; dùng `guard.SafeSub` |
| AS-S04 | high | Hàm crossing cộng tiền cho người dùng dựa trên **tham số** amount mà không đọc `banker.OriginSend()` hay coin thực nhận | Đọc coin thực gửi, kiểm tra denom và số lượng |
| AS-S05 | medium | `ChainHeight()` hoặc `time.Now()` nằm trong biểu thức `%` (dùng làm số ngẫu nhiên) | Commit-reveal, hoặc nguồn ngẫu nhiên có cam kết |
| AS-S06 | medium | Hàm crossing có tên kiểu Set/Update/Delete/Remove/Withdraw/Mint/Burn/Pause/Admin/Config ghi state mà không kiểm tra người gọi | Kiểm tra quyền |
| AS-S07 | low | Biến `admin`/`owner` khởi tạo cố định và không hàm nào gán lại | Thêm hàm chuyển quyền (ownable) |
| AS-S08 | low | Ép kiểu `v.(T)` không dùng dạng comma-ok trên giá trị lấy từ state, trong hàm exported | `v, ok := …` |
| AS-S09 | medium | Tham số kiểu `address` của hàm crossing được dùng để chuyển tiền hoặc ghi state mà không gọi `.IsValid()` | `if !to.IsValid() { panic }` |

### 3.2 State: cấu trúc state chưa tối ưu

Cơ sở: tài liệu Gno (`docs/resources/gno-data-structures.md`) ghi rằng slice và map ở package-level được lưu **toàn bộ** mỗi lần ghi, còn `avl.Tree` **chỉ lưu các node bị đổi**.

| ID | Mức | Phát hiện | Cách sửa |
|---|---|---|---|
| AS-T01 | high (slice) / medium (map) | `x = append(x, …)` hoặc `m[k] = v` với biến state, bên trong hàm crossing | Chuyển sang `avl.Tree` |
| AS-T02 | medium | Tham số `string`/`[]byte` được lưu vào state mà không có `len(param)` | `guard.RequireMaxLen` |
| AS-T03 | medium | `x = append(x[:i], x[i+1:]...)` với slice state | `tree.Remove(key)` |
| AS-T04 | medium | Tham số slice do người dùng truyền vào được duyệt hoặc lưu mà không giới hạn độ dài | Giới hạn độ dài |

### 3.3 Cost: chi phí thực thi (tĩnh)

| ID | Mức | Phát hiện | Cách sửa |
|---|---|---|---|
| AS-G01 | high (crossing) / medium (getter) | `range` qua state, hoặc `Iterate("", "", …)` | `pager.Of` |
| AS-G02 | medium | `Render` duyệt toàn bộ state | `pager.Parse` + `pager.Of` + `page.Nav` |
| AS-G03 | low | `s += …` trong vòng lặp | `strings.Builder` |
| AS-G04 | high | Vòng lặp lồng nhau đều duyệt state (O(n²)) | Thêm index phụ bằng avl |

Nếu vòng lặp có `break` hoặc `return` bên trong thì hạ một mức và ghi chú "có thoát sớm".

### 3.4 Quality

AS-Q01: không có `*_test.gno` · AS-Q02: hàm exported thiếu doc comment · AS-Q03: không có README · AS-Q04: `gno lint` báo lỗi (nếu máy có lệnh `gno`).

### 3.5 Test cho bộ luật

`assayer lint demo/r/slowboard` và `assayer lint demo/r/leakyvault` phải bắt **đúng và đủ** các mã `AS-…` ghi trong comment. Unit test có thể tự đọc các comment `// AS-xxx` làm đáp án, giống golden test.

---

## 4. Ước lượng chi phí thực thi

### 4.1 Chế độ offline, trước khi deploy, không cần node

Mã nguồn `gno test` v1.8.0 (`gnovm/pkg/test/test.go`) in ra cho mỗi filetest:

```
--- PASS: z_bench_AddPost_100_filetest.gno (elapsed: 12ms, gas: 1234567, storage: gno.land/r/demo/slowboard:+512b)
```

Cách làm: với mỗi hàm f và mỗi kích thước n, **tự sinh 2 filetest** vào một thư mục tạm, chép kèm mã nguồn realm:
- `setup_n`: tạo n phần tử
- `setup_n + 1 lần gọi f`

Gas của f tại n bằng hiệu gas của hai filetest. Storage tính tương tự. Sau đó chạy `gno test -v -run bench` và parse các dòng `--- PASS`.

Ước lượng phí: `fee ≈ gas × gasPrice` (giá gas lấy từ cấu hình, hoặc truy vấn `auth/gasprice` khi có node) cộng với storage fee.

### 4.2 Chế độ chain, số liệu chính xác

Dùng gnodev (local) hoặc Onyx (chỉ simulate, không tốn tiền). Định dạng output lấy từ `gno.land/pkg/keyscli/root.go` v1.8.0:

```
gnokey maketx call -pkgpath P -func F -args … -gas-fee 1000000ugnot -gas-wanted 50000000 \
  -broadcast -simulate only -chainid dev -remote 127.0.0.1:26657 -insecure-password-stdin test1
→ GAS USED:   123456
→ STORAGE DELTA:  512 bytes
→ STORAGE FEE:    51200ugnot
→ INFO:       estimated gas usage: …, gas fee: 130ugnot, current gas price: …
```

- Tạo dữ liệu nhanh: gom các lần gọi vào một script `maketx run` (`func main(cur realm) { for … { target.F(cross(cur), …) } }`), mỗi giao dịch chứa `batchSize` lần gọi.
- Đo `Render` hoặc hàm getter: sinh script `maketx run` gọi hàm đó, rồi chạy với `-simulate only`.
- Cấu hình mẫu: ✅ `demo/bench/slowboard.json`. Template tham số: `{i}`, `{n}`, `{mid}`, `{last}`.

### 4.3 Phân tích kết quả

1. **Fit độ phức tạp:** với mỗi f ∈ {0, log n, n, n·log n, n²}, fit `gas = a + b·f(n)` bằng bình phương tối thiểu và chọn mô hình có R² cao nhất.
   - Nếu `b·f(nmax) < 5%·a` thì xếp O(1).
   - Nếu hai mô hình có R² chênh nhau dưới 0.01 thì chọn mô hình đơn giản hơn.
2. **Dự báo:** gas tại `projectTo` (ví dụ 10.000 phần tử) và **n nhỏ nhất làm vượt `maxTxGas`**. Câu chốt cho demo: *"AddPost sẽ không gọi được nữa sau khoảng N bài"*.
3. **Đối chiếu với luật tĩnh:** hàm bị đánh AS-G01/AS-T01 mà đo ra O(n) thì **xác nhận** lỗi (confirmed); đo ra O(1) thì đánh dấu có thể báo nhầm. Đây là điểm cộng kỹ thuật lớn: phân tích tĩnh và số đo thật kiểm chứng lẫn nhau.

Để test được mà không cần node: tạo interface `Runner` với hai bản cài đặt, `GnoTestRunner` / `GnokeyRunner` (chạy thật) và `FakeRunner` (trả output có sẵn).

Key local `test1` của gnodev (mnemonic công khai, **chỉ dùng cho local**): `source bonus chronic canvas draft south burst lottery vacant surface solve popular case indicate oppose farm nothing bullet exhibit title speed wink action roast`

---

## 5. Chấm điểm (tất định)

- Trừ điểm theo mức độ: critical −25 · high −15 · medium −8 · low −3 · info 0. Mỗi hạng mục bắt đầu từ 100, thấp nhất là 0.
- **Security:** AS-S*
- **State:** AS-T*; storage delta mỗi lần gọi tăng theo n: −15
- **Cost:** AS-G*, cộng phần trừ theo số đo:
  - hàm crossing: O(n) −15, O(n log n) −20, O(n²) −35
  - Render/getter: O(n) −8, O(n²) −20
  - dự báo vượt `maxTxGas`: −20
- **Quality:** AS-Q*
- **Overall** = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality. Nếu có bất kỳ lỗi critical nào, Overall tối đa là 49 (🔴).

---

## 6. AI hỗ trợ

`assayer review report.json`:
- Đầu vào: mã nguồn, các lỗi (kèm dòng code), số đo gas.
- Đầu ra (JSON có cấu trúc):
  - `summary`
  - với mỗi lỗi: `likely_false_positive` (true/false + lý do), `fix` (đoạn diff ngắn)
  - `optimizations`: gợi ý dựa trên **số đo thật**, ví dụ "AddPost tốn 7.000 gas cho mỗi bài thêm vào…"
- Nhà cung cấp: `ANTHROPIC_API_KEY` (Claude) hoặc `GROQ_API_KEY` (API dạng OpenAI, gói miễn phí). Khi không có key, chỉ in thẻ explain.
- **Nguyên tắc:** AI không đổi điểm và không thêm hay bớt lỗi. Nhận xét của AI được đánh dấu rõ là "AI-generated".
- **Chế độ agent (MCP):** `assayer mcp` chạy một MCP server qua stdio, cung cấp các tool `audit_dir`, `audit_realm`, `estimate_gas`, `explain_rule`, để Claude Code hoặc Cursor tự audit trước khi deploy.

---

## 7. Lệnh CLI

| Lệnh | Việc |
|---|---|
| `assayer audit <dir \| gno.land/r/...> [-gas offline\|chain] [-config bench.json]` | Chạy toàn bộ → `report.md` + `report.json` |
| `assayer lint <dir>` | Chỉ chạy luật tĩnh |
| `assayer gas -config bench.json [-mode offline\|chain]` | Chỉ ước lượng chi phí |
| `assayer explain <RULE>` | In thẻ giải thích |
| `assayer review report.json` | Nhận xét bằng AI |
| `assayer diff old.json new.json [-max 10]` | Báo regression (dùng trong CI) |
| `assayer submit report.json [-exec]` | Gửi báo cáo lên `r/assayer/board` |
| `assayer watch` | Quét các realm mới trên Onyx, audit rồi submit (chạy bằng GitHub Actions) |
| `assayer mcp` | Chạy MCP server |

### Định dạng `board.Submit` ✅

`Submit(cur, pkgPath, sourceHash, tool, scores, funcs, findings)`:
- `sourceHash`: sha256 dạng hex của các file `.gno` (không tính test), sắp theo tên, ghép thành `tên\nnội dung\n`
- `scores`: `"overall,security,state,cost,quality"`
- `funcs`: `"name|class|maxN|gasAtMaxN|gasPerItem|storageBytes;…"`, trong đó class ∈ `O(1)`, `O(log n)`, `O(n)`, `O(n log n)`, `O(n^2)`, `?`
- `findings`: `"rule|severity|file|line;…"`, trong đó severity ∈ `critical`, `high`, `medium`, `low`, `info`

---

## 8. Kế hoạch 3 tuần

| Tuần | Việc |
|---|---|
| 1 (28/11–4/12) | `gno test` cho pager và board; viết `guard`, `fastboard`; CLI `lint` + `explain` với đủ 9 luật Security và các luật State/Cost, test trên 2 demo |
| 2 (5/12–11/12) | Ước lượng gas: offline (filetest) → chain (gnokey simulate); fit O(…); chấm điểm; `audit`, `report.md`, `diff` |
| 3 (12/12–17/12) | `review` (AI), `submit`, deploy lên Onyx, `watch` + GitHub Actions, `mcp` (nếu kịp), README, video 2–3 phút |

Nếu thiếu thời gian, bỏ theo thứ tự: `mcp` → `watch` → web dashboard. **Không bỏ** phần ước lượng gas, vì đó là điểm khác biệt duy nhất so với 2 đội kia.

## 9. Deploy lên Onyx

- Đổi namespace `assayer` thành namespace của bạn trong: các `gnomod.toml`, import pager trong `render.gno`, hằng `self` trong `render.gno`.
- Simulate trước khi deploy. Một đội khác từng bị OutOfGas với gas-wanted 5M và phải nâng lên 20M.

## 10. Kịch bản video demo (2–3 phút)

1. `assayer audit demo/r/leakyvault`: 🔴 2 lỗi critical (ai cũng rút được tiền, số dư âm), mỗi lỗi chỉ đúng dòng. Chạy `explain AS-S01`.
2. `assayer audit demo/r/slowboard -gas offline`: AddPost O(n), TopAuthor O(n²), *"sẽ vượt giới hạn gas ở khoảng N bài"*. Static và số đo khớp nhau ("confirmed").
3. `assayer review`: AI gợi ý chuyển sang `avl.Tree` + `pager`.
4. Chạy với fastboard rồi `assayer diff`: gas giảm khoảng 80%.
5. `assayer submit`, mở gnoweb `/r/<ns>/board:pkg/...` để xem lịch sử phiên bản và mũi tên ▼.
