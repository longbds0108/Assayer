// Assayer dApp. Talks to `assayer serve` (/api/*) for audits, to the chain RPC
// for the board, and to the Adena wallet for signing.

const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];
const esc = (v) => String(v ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const view = $("#view");

const S = {
  cfg: null,
  net: null,
  rules: {},
  current: null, // { id, report, files, markdown, took, review }
  history: [], // [{ key, label, report, at }]
  account: null,
  src: { mode: "demo", demo: "", files: [], pkgpath: "", path: "" },
  bench: "",
  measure: true,
  demos: [],
};

const SEV = ["critical", "high", "medium", "low", "info"];
const CATS = ["security", "state", "cost", "quality"];
const CAT_LABEL = { security: "Security", state: "State", cost: "Cost", quality: "Quality" };

// ---------------------------------------------------------------- storage

const store = {
  get(k, d) { try { const v = localStorage.getItem("assayer:" + k); return v ? JSON.parse(v) : d; } catch { return d; } },
  set(k, v) { try { localStorage.setItem("assayer:" + k, JSON.stringify(v)); } catch { /* full or blocked */ } },
};

// ---------------------------------------------------------------- formatting

function human(g) {
  const a = Math.abs(g);
  const t = (x, d) => String(+x.toFixed(d));
  if (a >= 1e9) return t(g / 1e9, 2) + "B";
  if (a >= 1e6) return t(g / 1e6, 2) + "M";
  if (a >= 1e3) return t(g / 1e3, 1) + "k";
  return String(Math.round(g));
}
const group = (n) => Number(n).toLocaleString("en-US");
const cls = (c) => String(c || "?").replace("^2", "²");
const short = (s, n = 10) => (s && s.length > n + 6 ? s.slice(0, n) + "…" + s.slice(-4) : s || "");
const mark = (s) => (s < 50 ? "var(--crit)" : s < 80 ? "var(--med)" : "var(--ok)");
const verdictWord = (s) => (s < 50 ? "Not safe to deploy" : s < 80 ? "Deployable after fixes" : "Ready to deploy");
const growing = (c) => ["O(n)", "O(n log n)", "O(n^2)"].includes(c);

function toast(msg, ms = 2600) {
  const t = $("#toast");
  t.textContent = msg;
  t.classList.add("show");
  clearTimeout(toast.h);
  toast.h = setTimeout(() => t.classList.remove("show"), ms);
}

// ---------------------------------------------------------------- api & rpc

async function api(path, body) {
  const res = await fetch("/api/" + path, body === undefined ? {} : {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
  });
  let data;
  try { data = await res.json(); } catch { throw new Error(`server returned ${res.status}`); }
  if (!res.ok || (data && data.error)) throw new Error(data.error || `HTTP ${res.status}`);
  return data;
}

const rpcURL = (r) => (/^https?:\/\//.test(r) ? r : (r.endsWith(":443") ? "https://" : "http://") + r);
const b64 = (s) => btoa(String.fromCharCode(...new TextEncoder().encode(s)));
const unb64 = (s) => new TextDecoder().decode(Uint8Array.from(atob(s), (c) => c.charCodeAt(0)));

async function abci(net, path, data = "") {
  const res = await fetch(rpcURL(net.rpc), {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "abci_query", params: { path, data: data ? b64(data) : "" } }),
  });
  const j = await res.json();
  if (j.error) throw new Error(j.error.message);
  const rb = j.result.response.ResponseBase;
  if (rb.Error) throw new Error((rb.Log || "query failed").split("\n").find((l) => l.trim() && !l.startsWith("--=")) || "query failed");
  return unb64(rb.Data || "");
}

// balance returns ugnot held by addr on net (bank/balances).
async function balance(net, addr) {
  const raw = (await abci(net, "bank/balances/" + addr)).replace(/"/g, "");
  const m = raw.match(/(\d+)ugnot/);
  return m ? Number(m[1]) : 0;
}
const gnot = (u) => (u / 1e6).toLocaleString("en-US", { maximumFractionDigits: 2 }) + " GNOT";
const NEEDED = 3e6; // ~1 GNOT gas fee headroom + ~2 GNOT storage deposit for one Submit

async function qrender(net, pkg, path) {
  const res = await fetch(rpcURL(net.rpc), {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "abci_query", params: { path: "vm/qrender", data: b64(pkg + ":" + path) } }),
  });
  const j = await res.json();
  if (j.error) throw new Error(j.error.message);
  const rb = j.result.response.ResponseBase;
  if (rb.Error) throw new Error((rb.Log || "query failed").split("\n").find((l) => l.trim() && !l.startsWith("--=")) || "query failed");
  return unb64(rb.Data || "");
}

async function boardAPI(route) {
  if (!S.net.board) throw new Error("No board configured for this network.");
  const txt = await qrender(S.net, S.net.board, "api/" + route);
  const data = JSON.parse(txt);
  if (data.error) throw new Error(data.error);
  return data;
}

async function pingNet() {
  const dot = $("#netDot");
  dot.className = "dot";
  try {
    const r = await fetch(rpcURL(S.net.rpc) + "/status", { signal: AbortSignal.timeout(4000) });
    dot.className = "dot " + (r.ok ? "up" : "down");
  } catch { dot.className = "dot down"; }
}

// ---------------------------------------------------------------- wallet (Adena)

const adena = () => window.adena;
const gnowebLink = (suffix) => S.net.gnoweb + S.net.board.replace(/^gno\.land/, "") + suffix;

async function adenaCall(fn, ...args) {
  try { return await adena()[fn](...args); } catch (e) { return { status: "failure", message: e?.message || String(e) }; }
}

async function connectWallet() {
  if (!adena()) { openModal(installAdena()); return null; }
  const c = await adenaCall("AddEstablish", "Assayer");
  if (c.status !== "success" && c.type !== "ALREADY_CONNECTED") throw new Error(c.message || "Connection rejected");
  const acc = await adenaCall("GetAccount");
  if (acc.status !== "success") throw new Error(acc.message || "Could not read the account");
  S.account = { address: acc.data.address, chainId: acc.data.chainId || acc.data.chain_id };
  renderWallet();
  return S.account;
}

async function ensureNetwork(net) {
  if (!S.account || S.account.chainId === net.chainId) return;
  let r = await adenaCall("SwitchNetwork", net.chainId);
  if (r.status !== "success" && r.type !== "REDUNDANT_CHANGE_REQUEST") {
    const add = await adenaCall("AddNetwork", { chainId: net.chainId, chainName: net.name, rpcUrl: rpcURL(net.rpc) });
    if (add.status !== "success" && add.type !== "NETWORK_ALREADY_EXISTS") throw new Error(add.message || "Could not add the network to Adena");
    r = await adenaCall("SwitchNetwork", net.chainId);
    if (r.status !== "success") throw new Error(r.message || "Switch the network in Adena to " + net.chainId);
  }
  S.account.chainId = net.chainId;
  renderWallet();
}

function renderWallet() {
  const b = $("#walletBtn");
  if (S.account) {
    b.textContent = short(S.account.address, 8);
    b.title = `${S.account.address} on ${S.account.chainId}`;
  } else {
    b.textContent = "Connect Adena";
    b.title = "";
  }
}

// fundingHTML explains how to get GNOT on the selected network.
function fundingHTML(net) {
  if (net.id === "local") {
    return S.cfg.devKey
      ? `<button class="btn ghost small" data-fund>Send 10,000 local GNOT from test1</button>`
      : `<span class="faint">Restart gnodev with <code>-add-account ${esc(S.account?.address || "g1…")}=10000000000ugnot</code>, or start the server with <code>-dev-key test1</code>.</span>`;
  }
  if (net.faucet) return `<a class="btn ghost small" href="${esc(net.faucet)}" target="_blank" rel="noopener">Get testnet GNOT at the faucet</a>`;
  return `<span class="faint">Mainnet has no faucet.</span>`;
}

function wireFunding(root, after) {
  $$("[data-fund]", root).forEach((b) => (b.onclick = async () => {
    b.disabled = true;
    try {
      await api("fund-dev", { address: S.account.address, network: S.net.id });
      toast("Sent 10,000 GNOT on gnodev");
      after && after();
    } catch (e) { toast(e.message, 5000); b.disabled = false; }
  }));
}

async function walletModal() {
  const a = S.account, net = S.net;
  const m = openModal(`<div class="modal-in"><h2>Wallet</h2><p class="mono" style="word-break:break-all;margin:6px 0">${esc(a.address)}</p>
    <div class="chips"><span class="chip">Adena on <b>${esc(a.chainId || "?")}</b></span><span class="chip">App on <b>${esc(net.chainId)}</b></span>
      <span class="chip" id="balChip">balance …</span></div>
    ${a.chainId && a.chainId !== net.chainId ? `<div class="warn" style="margin-top:12px">Adena is on another network.
      <button class="btn ghost small" id="switchNet" style="margin-left:8px">Switch Adena to ${esc(net.chainId)}</button></div>` : ""}
    <div class="opt"><b>Funds on ${esc(net.name)}</b><p class="faint" style="margin:4px 0 10px">A board submission pays gas (fee at least 1 ugnot per 1000 gas)
      and locks a storage deposit of 100 ugnot per byte: plan for about 3 GNOT.</p><div id="fundBox">${fundingHTML(net)}</div></div>
    ${net.gnoweb ? `<p class="faint" style="margin-top:12px">Browse this network on <a href="${esc(net.gnoweb)}" target="_blank" rel="noopener">${esc(net.gnoweb)}</a></p>` : ""}
    <div class="row" style="justify-content:flex-end;margin-top:14px"><button class="btn ghost" data-close>Close</button></div></div>`);
  const refresh = async () => {
    try { $("#balChip", m).innerHTML = "balance <b>" + gnot(await balance(net, a.address)) + "</b>"; } catch { $("#balChip", m).textContent = "balance unavailable"; }
  };
  refresh();
  wireFunding(m, () => setTimeout(refresh, 1500));
  $("#switchNet", m)?.addEventListener("click", async () => {
    try { await ensureNetwork(net); walletModal(); } catch (e) { toast(e.message, 5000); }
  });
}

function installAdena() {
  return `<div class="modal-in"><h2>Adena wallet not found</h2>
    <p class="muted">Assayer signs board submissions with <a href="https://adena.app/" target="_blank" rel="noopener">Adena</a>,
    the Gno.land browser wallet. Install it, then reload this page.</p>
    <p class="muted">You can still audit, measure gas and compare without a wallet. To submit, you can also copy the
    <code>gnokey</code> command from the submit dialog${S.cfg.devKey ? ", or use the local test key on gnodev" : ""}.</p>
    <div class="row" style="justify-content:flex-end;margin-top:16px"><button class="btn ghost" data-close>Close</button>
    <a class="btn" href="https://adena.app/" target="_blank" rel="noopener">Get Adena</a></div></div>`;
}

// ---------------------------------------------------------------- modal

function openModal(html) {
  const m = $("#modal");
  $("#modalBody").innerHTML = html;
  $$("[data-close]", m).forEach((b) => (b.onclick = () => m.close()));
  if (!m.open) m.showModal();
  return m;
}
$("#modal").addEventListener("click", (e) => { if (e.target.id === "modal") e.target.close(); });

// ---------------------------------------------------------------- components

function hallmark(score, label = "OVERALL", size = 150) {
  const r = 58, c = 2 * Math.PI * r, frac = Math.max(0, Math.min(100, score)) / 100;
  const ticks = Array.from({ length: 48 }, (_, i) => {
    const a = (i / 48) * 2 * Math.PI, r1 = 70, r2 = i % 4 === 0 ? 64 : 67;
    return `<line x1="${75 + r1 * Math.sin(a)}" y1="${75 - r1 * Math.cos(a)}" x2="${75 + r2 * Math.sin(a)}" y2="${75 - r2 * Math.cos(a)}"/>`;
  }).join("");
  return `<svg class="hallmark" viewBox="0 0 150 150" width="${size}" height="${size}" role="img" aria-label="${label} score ${score} of 100">
    <g stroke="var(--line)" stroke-width="1.2">${ticks}</g>
    <circle cx="75" cy="75" r="${r}" fill="none" stroke="var(--sunk)" stroke-width="9"/>
    <circle cx="75" cy="75" r="${r}" fill="none" stroke="${mark(score)}" stroke-width="9" stroke-linecap="round"
      stroke-dasharray="${c * frac} ${c}" transform="rotate(-90 75 75)"/>
    <circle cx="75" cy="75" r="46" fill="none" stroke="var(--line)" stroke-width="1"/>
    <text class="num" x="75" y="84" text-anchor="middle">${score}</text>
    <text class="lbl" x="75" y="104" text-anchor="middle">${label}</text></svg>`;
}

function catBlocks(scores) {
  return `<div class="cats">${CATS.map((k) => `<div class="cat"><div class="k">${CAT_LABEL[k]}</div>
    <div class="v">${scores[k]}</div><div class="bar"><i style="width:${scores[k]}%;background:${mark(scores[k])}"></i></div></div>`).join("")}</div>`;
}

const sevBadge = (s) => `<span class="sev ${esc(s)}">${esc(s)}</span>`;

function counts(findings) {
  const c = {};
  for (const f of findings || []) c[f.severity] = (c[f.severity] || 0) + 1;
  return c;
}

function countChips(c) {
  const parts = SEV.filter((s) => c[s]).map((s) => `<span class="sev ${s}">${c[s]} ${s}</span>`);
  return parts.length ? parts.join(" ") : `<span class="sev info">no findings</span>`;
}

function snippet(files, f, ctx = 2) {
  const file = (files || []).find((x) => x.name === f.file);
  if (!file) return f.code ? `<div class="snippet"><div class="hit"><span>${f.line}</span><span>${esc(f.code)}</span></div></div>` : "";
  const lines = file.body.split("\n");
  const from = Math.max(1, f.line - ctx), to = Math.min(lines.length, f.line + ctx);
  let out = "";
  for (let i = from; i <= to; i++) out += `<div class="${i === f.line ? "hit" : ""}"><span>${i}</span><span>${esc(lines[i - 1])}</span></div>`;
  return `<div class="snippet">${out}</div>`;
}

function explainHTML(id) {
  const r = S.rules[id];
  if (!r) return "";
  return `<div class="explain"><p><b>Risk.</b> ${esc(r.Risk)}</p>
    ${r.Attacker ? `<p><b>Attacker's view.</b> ${esc(r.Attacker)}</p>` : ""}
    <p><b>What to check.</b> ${esc(r.Check)}</p><p><b>Fix.</b> ${esc(r.Fix)}</p>
    ${r.Example ? `<pre><code>${esc(r.Example)}</code></pre>` : ""}</div>`;
}

function findingCard(f, files, withSourceLink) {
  const r = S.rules[f.rule] || {};
  const v = f.verdict ? `<div class="verdict ${f.verdict.startsWith("confirmed") ? "ok" : "fp"}">${f.verdict.startsWith("confirmed") ? "✓" : "?"} ${esc(f.verdict)}</div>` : "";
  return `<article class="finding ${esc(f.severity)}">
    <div class="head">${sevBadge(f.severity)}<span class="rule">${esc(f.rule)}</span><span class="title">${esc(r.Title || "")}</span>
      <span class="loc">${esc(f.file)}:${f.line}</span></div>
    ${f.message ? `<p class="msg">${esc(f.message)}${f.note ? ` <span class="faint">(${esc(f.note)})</span>` : ""}</p>` : ""}
    ${f.category === "quality" ? "" : snippet(files, f)}${v}
    <div class="row" style="margin-top:10px;gap:16px"><button class="linkbtn" data-explain="${esc(f.rule)}">Explain &amp; fix</button>
    ${withSourceLink && f.category !== "quality" && files?.some((x) => x.name === f.file) ? `<button class="linkbtn" data-goto="${esc(f.file)}:${f.line}">View in source</button>` : ""}</div>
    <div class="exp"></div></article>`;
}

function wireFindings(root) {
  $$("[data-explain]", root).forEach((b) => (b.onclick = () => {
    const box = $(".exp", b.closest(".finding"));
    box.innerHTML = box.innerHTML ? "" : explainHTML(b.dataset.explain);
  }));
}

// Gas chart: measured points and the fitted curve.
const MODELS = {
  "O(log n)": (n) => Math.log2(Math.max(n, 1)),
  "O(n)": (n) => n,
  "O(n log n)": (n) => n * Math.log2(Math.max(n, 1)),
  "O(n^2)": (n) => n * n,
};

function gasChart(fn) {
  const pts = fn.points || [];
  if (pts.length < 2) return "";
  const W = 340, H = 190, L = 58, R = 12, T = 14, B = 30;
  const maxN = Math.max(...pts.map((p) => p.n)), maxG = Math.max(...pts.map((p) => p.gas)) * 1.12 || 1;
  const x = (n) => L + (n / maxN) * (W - L - R), y = (g) => H - B - (g / maxG) * (H - T - B);
  const m = MODELS[fn.fit?.class];
  let curve = "";
  if (m || fn.fit?.class === "O(1)") {
    const steps = 40, d = [];
    for (let i = 0; i <= steps; i++) {
      const n = (i / steps) * maxN;
      const g = m ? fn.fit.a + fn.fit.b * m(n) : fn.fit.a;
      d.push(`${i ? "L" : "M"}${x(n).toFixed(1)},${y(Math.max(0, g)).toFixed(1)}`);
    }
    curve = `<path class="fit" d="${d.join("")}"/>`;
  }
  const yt = [0, 0.5, 1].map((t) => `<line class="grid" x1="${L}" x2="${W - R}" y1="${y(maxG * t / 1.12)}" y2="${y(maxG * t / 1.12)}"/>
    <text x="${L - 6}" y="${y(maxG * t / 1.12) + 4}" text-anchor="end">${human(maxG * t / 1.12)}</text>`).join("");
  const xt = pts.map((p) => `<text x="${x(p.n)}" y="${H - 10}" text-anchor="middle">${p.n}</text>`).join("");
  const dots = pts.map((p) => `<circle class="pt" r="3.6" cx="${x(p.n)}" cy="${y(p.gas)}"><title>n=${p.n}: ${group(p.gas)} gas, storage ${p.storage >= 0 ? "+" : ""}${p.storage} B</title></circle>`).join("");
  return `<div class="card pad chart"><div class="row"><b class="mono">${esc(fn.name)}</b><span class="cls ${growing(fn.class) ? (fn.class === "O(n^2)" ? "worse" : "bad") : "good"}">${esc(cls(fn.class))}</span>
    <span class="spacer"></span><span class="faint">${fn.crossing ? "transaction" : "query"}</span></div>
    <svg viewBox="0 0 ${W} ${H}" role="img" aria-label="Gas of ${esc(fn.name)} by state size">${yt}
    <line class="axis" x1="${L}" x2="${W - R}" y1="${H - B}" y2="${H - B}"/>${curve}${dots}${xt}</svg>
    <div class="faint">gas per call vs. items in state · R² ${fn.fit?.r2 != null ? fn.fit.r2.toFixed(3) : "—"}</div></div>`;
}

// Minimal markdown for AI reviews and explain cards.
function md(src) {
  const lines = String(src).split("\n");
  let out = "", i = 0;
  const inline = (s) => esc(s).replace(/`([^`]+)`/g, "<code>$1</code>").replace(/\*\*([^*]+)\*\*/g, "<b>$1</b>")
    .replace(/(^|\W)_([^_]+)_(?=\W|$)/g, "$1<i>$2</i>").replace(/\[([^\]]+)\]\((https?:[^)]+)\)/g, '<a href="$2" target="_blank" rel="noopener">$1</a>');
  while (i < lines.length) {
    const l = lines[i];
    if (l.startsWith("```")) {
      const lang = l.slice(3).trim(); const body = [];
      i++;
      while (i < lines.length && !lines[i].startsWith("```")) body.push(lines[i++]);
      i++;
      const code = body.map((b) => {
        const e = esc(b);
        return lang === "diff" ? (b.startsWith("+") ? `<span class="add">${e}</span>` : b.startsWith("-") ? `<span class="del">${e}</span>` : e) : e;
      }).join("\n");
      out += `<pre><code>${code}</code></pre>`;
      continue;
    }
    let m;
    if ((m = l.match(/^(#{1,3})\s+(.*)/))) out += `<h${m[1].length}>${inline(m[2])}</h${m[1].length}>`;
    else if (l.startsWith("> ")) out += `<blockquote>${inline(l.slice(2))}</blockquote>`;
    else if (/^[-*] /.test(l)) {
      out += "<ul>";
      while (i < lines.length && /^[-*] /.test(lines[i])) out += `<li>${inline(lines[i++].slice(2))}</li>`;
      out += "</ul>";
      continue;
    } else if (l.trim()) out += `<p>${inline(l)}</p>`;
    i++;
  }
  return `<div class="md">${out}</div>`;
}

function download(name, text, type) {
  const a = document.createElement("a");
  a.href = URL.createObjectURL(new Blob([text], { type }));
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}

// ---------------------------------------------------------------- audit page

function sourceReady() {
  const s = S.src;
  if (s.mode === "demo") return !!s.demo;
  if (s.mode === "files") return s.files.some((f) => f.name.endsWith(".gno"));
  return /^gno\.land\//.test(s.path.trim());
}

function sourceReq() {
  const s = S.src;
  if (s.mode === "demo") return { source: "demo", demo: s.demo };
  if (s.mode === "files") return { source: "files", files: s.files, pkgpath: s.pkgpath.trim() };
  return { source: "path", path: s.path.trim(), remote: S.net.rpc };
}

function renderAudit() {
  const s = S.src;
  const gasPossible = S.cfg.gno && s.mode !== "path";
  view.innerHTML = `
  <section class="hero-intro">
    <div class="kicker">Pre-deploy assay for Gno.land realms</div>
    <h1>Know what your realm is worth before it goes on chain.</h1>
    <p>21 deterministic rules for logic bugs, state layout and cost, each pinned to a line. Measured gas as the state grows,
    a forecast of when calls stop fitting in a block, and a report you can sign onto the on-chain board.</p>
  </section>
  <div class="grid2 section" style="padding-top:18px">
    <div class="card pad">
      <div class="panel-title"><span class="n">1</span><h2>Source</h2><span class="spacer"></span>
        <div class="seg" role="tablist">
          <button data-mode="demo" class="${s.mode === "demo" ? "on" : ""}">Demos</button>
          <button data-mode="files" class="${s.mode === "files" ? "on" : ""}">Upload</button>
          <button data-mode="path" class="${s.mode === "path" ? "on" : ""}">Deployed</button>
        </div></div>
      <div id="srcBody"></div>
    </div>
    <div class="card pad">
      <div class="panel-title"><span class="n">2</span><h2>Gas measurement</h2></div>
      <label class="chk"><input type="checkbox" id="measure" ${S.measure && gasPossible ? "checked" : ""} ${gasPossible ? "" : "disabled"}>
        <span><b>Measure gas offline</b><br><span class="faint">${!S.cfg.gno ? "The server has no <code>gno</code> binary (v1.8.0) on PATH."
          : s.mode === "path" ? "Deployed realms get the static audit. Upload the source to measure gas."
          : "Generates filetests at each state size and runs <code>gno test</code>. Takes a few seconds."}</span></span></label>
      <div id="benchBox" style="margin-top:14px" class="${S.measure && gasPossible ? "" : "hidden"}">
        <label class="field"><span>Bench config: how to grow the state and what to call</span>
          <textarea id="bench" rows="14" spellcheck="false">${esc(S.bench)}</textarea></label>
        <div class="row" style="margin-top:8px"><button class="btn ghost small" id="suggest" type="button">Suggest from code</button>
          <span class="faint">Placeholders: {i} item index · {n} size · {mid} n/2 · {last} n−1</span></div>
      </div>
      <div style="margin-top:20px" class="row"><button class="btn big" id="run" ${sourceReady() ? "" : "disabled"}>Run assay</button>
        <span class="faint" id="runHint">${sourceReady() ? "" : "Pick a source first."}</span></div>
      <div id="runState" style="margin-top:16px"></div>
    </div>
  </div>`;
  $$("[data-mode]").forEach((b) => (b.onclick = () => { S.src.mode = b.dataset.mode; renderAudit(); }));
  renderSourceBody();
  $("#measure")?.addEventListener("change", (e) => { S.measure = e.target.checked; $("#benchBox").classList.toggle("hidden", !S.measure); });
  $("#bench")?.addEventListener("input", (e) => (S.bench = e.target.value));
  $("#suggest")?.addEventListener("click", suggestBench);
  $("#run").onclick = runAudit;
}

function refreshRun() {
  const ok = sourceReady();
  $("#run").disabled = !ok;
  $("#runHint").textContent = ok ? "" : "Pick a source first.";
}

function renderSourceBody() {
  const box = $("#srcBody"), s = S.src;
  if (s.mode === "demo") {
    box.innerHTML = S.demos.length ? `<p class="muted" style="margin-top:0">Realms shipped with Assayer, each written to trip specific rules.</p>
      <div class="stack">${S.demos.map((d) => `<button class="demo ${s.demo === d.name ? "on" : ""}" data-demo="${esc(d.name)}" style="width:100%">
        <div class="row"><b>${esc(d.name)}</b><span class="spacer"></span>${d.bench ? `<span class="chip">bench config</span>` : ""}</div>
        <span class="muted">${esc(d.summary || "")}</span><span class="faint mono">${esc(d.pkgpath)}</span></button>`).join("")}</div>`
      : `<div class="note">No demos found: start the server from the Assayer repo (or pass <code>-workspace</code>).</div>`;
    $$("[data-demo]", box).forEach((b) => (b.onclick = () => {
      s.demo = b.dataset.demo;
      const d = S.demos.find((x) => x.name === s.demo);
      if (d?.bench) { S.bench = d.bench; const t = $("#bench"); if (t) t.value = S.bench; }
      renderSourceBody(); refreshRun();
    }));
  } else if (s.mode === "files") {
    box.innerHTML = `<div class="drop" id="drop"><b>Drop .gno files or a package folder here</b>
      <div class="faint" style="margin:6px 0 12px">gnomod.toml and README.md are picked up too. Nothing leaves this machine except to your local Assayer server.</div>
      <div class="row" style="justify-content:center"><label class="btn ghost small">Choose files<input type="file" id="pick" multiple accept=".gno,.toml,.md" hidden></label>
      <label class="btn ghost small">Choose folder<input type="file" id="pickDir" webkitdirectory hidden></label>
      <button class="btn ghost small" id="paste" type="button">Paste code</button></div></div>
      <ul class="files">${s.files.map((f, i) => `<li>${esc(f.name)}<button data-rm="${i}" aria-label="Remove ${esc(f.name)}">×</button></li>`).join("")}</ul>
      <label class="field" style="margin-top:14px"><span>Package path (optional; read from gnomod.toml or the package name)</span>
        <input id="pkgpath" placeholder="gno.land/r/you/myrealm" value="${esc(s.pkgpath)}"></label>`;
    const add = async (list) => {
      for (const file of list) {
        const name = file.name;
        if (!/\.gno$|^gnomod\.toml$|^readme\.md$/i.test(name)) continue;
        const body = await file.text();
        s.files = s.files.filter((f) => f.name !== name).concat({ name, body });
      }
      renderSourceBody(); refreshRun();
    };
    $("#pick").onchange = (e) => add(e.target.files);
    $("#pickDir").onchange = (e) => add(e.target.files);
    const drop = $("#drop");
    drop.ondragover = (e) => { e.preventDefault(); drop.classList.add("over"); };
    drop.ondragleave = () => drop.classList.remove("over");
    drop.ondrop = async (e) => {
      e.preventDefault(); drop.classList.remove("over");
      const files = [];
      const walk = async (entry) => {
        if (entry.isFile) files.push(await new Promise((r) => entry.file(r)));
        else if (entry.isDirectory) {
          const rd = entry.createReader();
          const ents = await new Promise((r) => rd.readEntries(r));
          for (const en of ents) await walk(en);
        }
      };
      const items = [...(e.dataTransfer.items || [])].map((it) => it.webkitGetAsEntry?.()).filter(Boolean);
      if (items.length) { for (const it of items) await walk(it); add(files); } else add(e.dataTransfer.files);
    };
    $("#paste").onclick = () => {
      const m = openModal(`<div class="modal-in"><h2>Paste a .gno file</h2>
        <label class="field" style="margin-top:12px"><span>File name</span><input id="pName" value="realm.gno"></label>
        <label class="field" style="margin-top:10px"><span>Code</span><textarea id="pBody" rows="14" spellcheck="false" placeholder="package myrealm&#10;&#10;func Render(path string) string { … }"></textarea></label>
        <div class="row" style="justify-content:flex-end;margin-top:14px"><button class="btn ghost" data-close>Cancel</button><button class="btn" id="pOk">Add file</button></div></div>`);
      $("#pOk").onclick = () => {
        let name = $("#pName").value.trim() || "realm.gno";
        if (!name.endsWith(".gno")) name += ".gno";
        s.files = s.files.filter((f) => f.name !== name).concat({ name, body: $("#pBody").value });
        m.close(); renderSourceBody(); refreshRun();
      };
    };
    $$("[data-rm]", box).forEach((b) => (b.onclick = () => { s.files.splice(+b.dataset.rm, 1); renderSourceBody(); refreshRun(); }));
    $("#pkgpath").oninput = (e) => (s.pkgpath = e.target.value);
  } else {
    box.innerHTML = `<p class="muted" style="margin-top:0">Fetch a deployed package from <b>${esc(S.net.name)}</b> with <code>vm/qfile</code> and audit it.</p>
      <label class="field"><span>Package path</span><input id="path" placeholder="gno.land/r/gnoland/blog" value="${esc(s.path)}"></label>
      <div class="chips" style="margin-top:10px">${(S.net.id === "local"
        ? ["gno.land/r/demo/slowboard", "gno.land/r/demo/leakyvault", "gno.land/r/assayer/board"]
        : ["gno.land/r/gnoland/blog", "gno.land/r/gnoland/home", "gno.land/r/sys/users"]).map((p) => `<button class="chip" data-p="${p}">${p}</button>`).join("")}</div>`;
    $("#path").oninput = (e) => { s.path = e.target.value; refreshRun(); };
    $$("[data-p]", box).forEach((b) => (b.onclick = () => { s.path = b.dataset.p; $("#path").value = s.path; refreshRun(); }));
  }
}

async function suggestBench() {
  if (!sourceReady() || S.src.mode === "path") { toast("Pick a demo or upload files first"); return; }
  try {
    const r = await api("suggest", sourceReq());
    S.bench = r.bench;
    $("#bench").value = S.bench;
    toast("Suggested from the function signatures. Review the setup call.");
  } catch (e) { toast(e.message, 4000); }
}

async function runAudit() {
  const box = $("#runState");
  const gas = S.measure && S.cfg.gno && S.src.mode !== "path" && S.bench.trim();
  const steps = ["Loading source", "Static rules (21)", ...(gas ? ["Generating filetests and running gno test", "Fitting complexity"] : []), "Scoring"];
  box.innerHTML = `<div class="progress">${steps.map((t, i) => `<div class="step ${i === 0 ? "on" : ""}"><span class="spin"></span>${t}</div>`).join("")}</div>`;
  $("#run").disabled = true;
  let k = 0;
  const tick = setInterval(() => {
    const els = $$(".step", box);
    if (k < els.length - 1) { els[k].classList.replace("on", "done") || els[k].classList.add("done"); els[++k].classList.add("on"); }
  }, gas ? 1300 : 350);
  try {
    const req = { ...sourceReq(), bench: gas ? S.bench : "", gas: gas ? "offline" : "none" };
    const r = await api("audit", req);
    clearInterval(tick);
    S.current = { id: r.id, report: r.report, files: r.files || [], markdown: r.markdown, took: r.took };
    pushHistory(r.report);
    location.hash = "#/report";
  } catch (e) {
    clearInterval(tick);
    box.innerHTML = `<div class="err">${esc(e.message)}</div>`;
    $("#run").disabled = false;
  }
}

function pushHistory(rep) {
  const label = `${rep.pkgpath.split("/").pop()} · ${rep.scores.overall}/100 · ${new Date().toLocaleTimeString()}`;
  S.history.unshift({ key: "local:" + Date.now(), label, report: rep, at: Date.now() });
  S.history = S.history.slice(0, 12);
  store.set("history", S.history);
}

// ---------------------------------------------------------------- report page

function renderReport(tab = "findings") {
  const cur = S.current;
  if (!cur) {
    view.innerHTML = `<div class="empty section"><h2>No report yet</h2><p>Run an assay first.</p><a class="btn" href="#/audit">Start an audit</a></div>`;
    return;
  }
  const r = cur.report, c = counts(r.findings);
  const forecasts = (r.funcs || []).filter((f) => !f.error && f.breaksAtN > 0);
  view.innerHTML = `<div class="section">
    <div class="card rep-hero">${hallmark(r.scores.overall)}
      <div><div class="rep-title">${esc(r.pkgpath || r.target)}</div>
        <div class="rep-verdict">${verdictWord(r.scores.overall)}</div>
        <div class="row">${countChips(c)}</div>
        <div class="chips" style="margin-top:12px"><span class="chip mono" title="${esc(r.sourceHash)}">sha256 ${esc(r.sourceHash.slice(0, 12))}</span>
          <span class="chip">${(r.files || []).length} files</span>${cur.took ? `<span class="chip">${esc(cur.took)}</span>` : ""}
          ${r.gas ? `<span class="chip">gas: ${esc(r.gas.mode)}, n ≤ ${Math.max(...r.gas.sizes)}</span>` : ""}</div>
        ${catBlocks(r.scores)}
        <div class="row" style="margin-top:18px">
          <button class="btn" id="submitBtn">Sign onto the board</button>
          <button class="btn ghost" id="reviewBtn">AI review</button>
          <button class="btn ghost" id="cmpBtn">Compare…</button>
          <span class="spacer"></span>
          <button class="btn ghost small" id="dlJson">report.json</button><button class="btn ghost small" id="dlMd">report.md</button>
        </div></div></div>
    ${forecasts.length ? `<div class="stack" style="margin-top:16px">${forecasts.sort((a, b) => a.breaksAtN - b.breaksAtN).map((f) => `<div class="forecast ${f.breaksAtN > f.projectTo ? "far" : f.crossing ? "" : "query"}">
      <div class="big">~${group(f.breaksAtN)}</div><div><b>${esc(f.name)}</b> ${f.crossing ? "can no longer be called" : "can no longer be queried"} after about
      ${group(f.breaksAtN)} items: it is ${esc(cls(f.class))}, ${human(f.gasPerItem)} gas per extra item, limit ${human(f.maxTxGas)} gas.
      ${f.breaksAtN <= f.projectTo ? `<b>Inside your ${group(f.projectTo)}-item forecast.</b>` : `<span class="faint">Beyond the ${group(f.projectTo)}-item forecast.</span>`}</div></div>`).join("")}</div>` : ""}
    <div class="tabs" role="tablist">
      ${[["findings", "Findings", r.findings.length], ["gas", "Gas", (r.funcs || []).length], ["source", "Source", (cur.files || []).length], ["score", "Score", (r.deductions || []).length], ["review", "Review", ""]]
        .map(([k, l, n]) => `<button data-tab="${k}" class="${tab === k ? "on" : ""}">${l}${n !== "" ? `<span class="count">${n}</span>` : ""}</button>`).join("")}
    </div><div id="tabBody"></div></div>`;
  $$("[data-tab]").forEach((b) => (b.onclick = () => renderReport(b.dataset.tab)));
  $("#dlJson").onclick = () => download("report.json", JSON.stringify(r, null, 2), "application/json");
  $("#dlMd").onclick = () => download("report.md", cur.markdown || "", "text/markdown");
  $("#submitBtn").onclick = () => submitDialog(r);
  $("#reviewBtn").onclick = () => renderReport("review");
  $("#cmpBtn").onclick = () => { S.diffPick = { before: null, after: "current" }; location.hash = "#/diff"; };
  const body = $("#tabBody");
  ({ findings: tabFindings, gas: tabGas, source: tabSource, score: tabScore, review: tabReview })[tab](body, cur);
}

function tabFindings(body, cur, filter = { sev: "", cat: "" }) {
  const fs = cur.report.findings.filter((f) => (!filter.sev || f.severity === filter.sev) && (!filter.cat || f.category === filter.cat));
  const c = counts(cur.report.findings);
  body.innerHTML = `<div class="row" style="margin-bottom:12px"><div class="chips">
      <button class="chip ${!filter.sev ? "on" : ""}" data-sev="">All ${cur.report.findings.length}</button>
      ${SEV.filter((s) => c[s]).map((s) => `<button class="chip ${filter.sev === s ? "on" : ""}" data-sev="${s}">${s} ${c[s]}</button>`).join("")}</div>
    <span class="spacer"></span><div class="chips">${CATS.map((k) => `<button class="chip ${filter.cat === k ? "on" : ""}" data-cat="${k}">${CAT_LABEL[k]}</button>`).join("")}</div></div>
    ${fs.length ? `<div class="card" style="overflow:hidden">${fs.map((f) => findingCard(f, cur.files, true)).join("")}</div>`
      : `<div class="card empty"><h2>Clean</h2><p>No findings match.</p></div>`}`;
  $$("[data-sev]", body).forEach((b) => (b.onclick = () => tabFindings(body, cur, { ...filter, sev: b.dataset.sev })));
  $$("[data-cat]", body).forEach((b) => (b.onclick = () => tabFindings(body, cur, { ...filter, cat: filter.cat === b.dataset.cat ? "" : b.dataset.cat })));
  $$("[data-goto]", body).forEach((b) => (b.onclick = () => { const [file, line] = b.dataset.goto.split(":"); renderReport("source"); showSource($("#tabBody"), cur, file, +line); }));
  wireFindings(body);
}

function tabGas(body, cur) {
  const fns = cur.report.funcs || [];
  if (!fns.length) {
    body.innerHTML = `<div class="card empty"><h2>Gas not measured</h2><p>Enable “Measure gas offline” with a bench config on the Audit page.</p>
      ${(cur.report.notes || []).map((n) => `<div class="note" style="margin-top:12px;text-align:left">${esc(n)}</div>`).join("")}</div>`;
    return;
  }
  const g = cur.report.gas || {};
  body.innerHTML = `<div class="card scroll"><table class="tbl"><thead><tr><th>Function</th><th>Kind</th><th>Complexity</th>
    <th class="num">Gas @ n</th><th class="num">Per extra item</th><th class="num">Storage Δ</th><th class="num">Fee @ n</th><th class="num">Breaks at</th></tr></thead><tbody>
    ${fns.map((f) => f.error ? `<tr><td class="mono">${esc(f.name)}</td><td>${f.crossing ? "tx" : "query"}</td><td colspan="6" class="faint">${esc(f.error)}</td></tr>`
      : `<tr><td class="mono">${esc(f.name)}</td><td>${f.crossing ? "tx" : "query"}</td>
      <td><span class="cls ${growing(f.class) ? (f.class === "O(n^2)" ? "worse" : "bad") : "good"}">${esc(cls(f.class))}</span></td>
      <td class="num">${human(f.gasAtMaxN)} @ ${f.maxN}</td><td class="num">${human(f.gasPerItem)}</td><td class="num">${f.storageBytes >= 0 ? "+" : ""}${f.storageBytes} B</td>
      <td class="num">${group(f.feeUgnot)} ugnot</td><td class="num">${f.breaksAtN ? "~" + group(f.breaksAtN) : "—"}</td></tr>`).join("")}
    </tbody></table></div>
    <p class="faint">Offline measurement: generated filetests at n = ${esc((g.sizes || []).join(", "))}; fee at ${g.ugnotPerGas} ugnot/gas + ${g.storagePrice} ugnot/byte;
    forecast to n = ${group(g.projectTo || 0)}, limit ${human(g.maxTxGas || 0)} gas. Chain numbers (gnokey -simulate) include tx overhead and run higher.</p>
    <div class="charts" style="margin-top:14px">${fns.filter((f) => !f.error).map(gasChart).join("")}</div>`;
}

function tabSource(body, cur) { showSource(body, cur, (cur.files[0] || {}).name, 0); }

function showSource(body, cur, file, line) {
  if (!cur.files.length) { body.innerHTML = `<div class="card empty"><p>Source not available.</p></div>`; return; }
  const byLine = {};
  for (const f of cur.report.findings) if (f.file === file && f.category !== "quality") (byLine[f.line] ||= []).push(f);
  const fcount = (n) => cur.report.findings.filter((f) => f.file === n && f.category !== "quality").length;
  const src = cur.files.find((f) => f.name === file) || cur.files[0];
  body.innerHTML = `<div class="src"><div class="src-files">${cur.files.map((f) => `<button data-file="${esc(f.name)}" class="${f.name === src.name ? "on" : ""}">
      <span>${esc(f.name)}</span>${fcount(f.name) ? `<span class="sev high">${fcount(f.name)}</span>` : ""}</button>`).join("")}</div>
    <div class="code" id="codeBox">${src.body.split("\n").map((l, i) => {
      const hits = byLine[i + 1];
      const worst = hits ? hits.sort((a, b) => SEV.indexOf(a.severity) - SEV.indexOf(b.severity))[0].severity : "";
      return `<div class="ln ${hits ? "mark " + worst : ""}" id="L${i + 1}"><span>${i + 1}</span><span>${esc(l)}${hits ? `<span class="tag">◀ ${hits.map((h) => esc(h.rule)).join(", ")}</span>` : ""}</span></div>`;
    }).join("")}</div></div>`;
  $$("[data-file]", body).forEach((b) => (b.onclick = () => showSource(body, cur, b.dataset.file, 0)));
  if (line) {
    const el = $("#L" + line, body);
    if (el) { el.scrollIntoView({ block: "center" }); el.classList.add("flash"); }
  }
}

function tabScore(body, cur) {
  const ds = cur.report.deductions || [];
  body.innerHTML = `<div class="card scroll"><table class="tbl"><thead><tr><th>Category</th><th class="num">Points</th><th>Reason</th></tr></thead><tbody>
    ${ds.map((d) => `<tr><td>${esc(CAT_LABEL[d.category] || d.category)}</td><td class="num">−${d.points}</td><td>${esc(d.reason)}</td></tr>`).join("") || `<tr><td colspan="3" class="faint">No deductions.</td></tr>`}
    </tbody></table></div>
    <div class="note" style="margin-top:14px">Every category starts at 100: critical −25, high −15, medium −8, low −3. Measured cost adds: transactions O(n) −15,
    O(n log n) −20, O(n²) −35; queries O(n) −8, O(n²) −20; forecast past the gas limit −20; storage per call growing with n −15.
    Overall = 0.35·Security + 0.25·State + 0.25·Cost + 0.15·Quality, capped at 49 when any finding is critical. The AI review never changes these numbers.</div>`;
}

async function tabReview(body, cur) {
  if (cur.review) { body.innerHTML = reviewHTML(cur.review); return; }
  body.innerHTML = `<div class="card pad"><div class="row"><span class="spin"></span><span>${S.cfg.ai ? `Asking ${esc(S.cfg.ai)} for a review…` : "Loading explain cards…"}</span></div></div>`;
  try {
    cur.review = await api("review", { id: cur.id });
    body.innerHTML = reviewHTML(cur.review);
  } catch (e) {
    body.innerHTML = `<div class="err">${esc(e.message)}</div>`;
  }
}

function reviewHTML(rv) {
  return `<div class="card pad">${rv.ai ? `<span class="ai-badge">AI-generated · ${esc(rv.review?.model || "")}</span>`
    : ""}
    <div style="margin-top:12px">${md(rv.markdown)}</div></div>`;
}

// ---------------------------------------------------------------- submit

async function submitDialog(rep) {
  let call;
  try { call = await api("submit-args", { report: rep, network: S.net.id }); } catch (e) {
    openModal(`<div class="modal-in"><h2>Can't submit yet</h2><p class="err">${esc(e.message)}</p>
      ${S.net.id === "testnet" ? `<p class="muted">Deploy the board under your address (no name registration needed) with
        <code>scripts/deploy-onyx.sh &lt;your-g1-address&gt; &lt;key&gt;</code>, then restart the server with <code>-testnet-board gno.land/r/&lt;your-g1-address&gt;/board</code>.</p>`
        : S.net.id === "mainnet" ? `<p class="muted">Mainnet is audit-only here. Start the server with <code>-mainnet-board</code> once a board is deployed there.</p>` : ""}
      <div class="row" style="justify-content:flex-end"><button class="btn ghost" data-close>Close</button></div></div>`);
    return;
  }
  const [, , , scores, funcs, findings] = call.args;
  const m = openModal(`<div class="modal-in"><h2>Sign onto the board</h2>
    <p class="muted">Calls <code>${esc(call.pkg_path)}.Submit</code> on <b>${esc(S.net.name)}</b> (${esc(S.net.chainId)}). Every version is kept; one source hash per submitter.</p>
    <div class="chips"><span class="chip">scores ${esc(scores)}</span><span class="chip">${funcs ? funcs.split(";").length : 0} functions</span>
      <span class="chip">${findings ? findings.split(";").length : 0} findings</span><span class="chip mono">${esc(rep.sourceHash.slice(0, 12))}</span></div>
    ${call.warning ? `<div class="warn" style="margin-top:10px">${esc(call.warning)}</div>` : ""}
    <div class="opt"><b>Adena wallet</b><p class="faint" style="margin:4px 0 10px">Signs and broadcasts a MsgCall from your account. Needs a little GNOT for gas and the storage deposit.</p>
      <button class="btn" id="viaAdena">${S.account ? "Sign with " + esc(short(S.account.address, 8)) : "Connect Adena and sign"}</button></div>
    ${S.cfg.devKey && S.net.id === "local" ? `<div class="opt"><b>Local test key</b><p class="faint" style="margin:4px 0 10px">gnodev's public test1 key, held by your local server. Local network only.</p>
      <button class="btn ghost" id="viaDev">Submit with test1</button></div>` : ""}
    <div class="opt"><b>gnokey</b><div class="copy"><pre>${esc(call.gnokey)}</pre><button class="btn ghost small" id="copyCmd">Copy</button></div></div>
    <div id="subState" style="margin-top:12px"></div>
    <div class="row" style="justify-content:flex-end;margin-top:12px"><button class="btn ghost" data-close>Close</button></div></div>`);
  const state = $("#subState", m);
  const done = async (info) => {
    let id = info.id;
    if (!id) { try { const h = await boardAPI(`pkg/${rep.pkgpath}?page=1&size=1`); id = h.items[0]?.id; } catch { /* board lag */ } }
    state.innerHTML = `<div class="banner ok"><b>On chain.</b><span>${info.hash ? `tx <code>${esc(short(info.hash, 10))}</code> · ` : ""}${info.height ? "height " + esc(info.height) + " · " : ""}
      ${id ? `<a href="#/board/report/${esc(id)}">open report #${esc(id)}</a>` : `<a href="#/board">open the board</a>`}
      ${id && S.net.gnoweb ? ` · <a href="${esc(gnowebLink(`:report/${id}`))}" target="_blank" rel="noopener">gnoweb</a>` : ""}</span></div>`;
    $$("a", state).forEach((a) => a.addEventListener("click", () => m.close()));
  };
  $("#copyCmd", m).onclick = () => navigator.clipboard.writeText(call.gnokey).then(() => toast("Copied"));
  $("#viaAdena", m).onclick = async (e) => {
    e.target.disabled = true;
    state.innerHTML = `<div class="row"><span class="spin"></span>Waiting for Adena…</div>`;
    try {
      if (!adena()) { m.close(); openModal(installAdena()); return; }
      if (!S.account) await connectWallet();
      await ensureNetwork(S.net);
      let bal = null;
      for (let i = 0; i < 2 && bal === null; i++) {
        try { bal = await balance(S.net, S.account.address); } catch { await new Promise((r) => setTimeout(r, 600)); }
      }
      if (bal !== null && bal < NEEDED) {
        state.innerHTML = `<div class="warn">This account holds ${gnot(bal)} on ${esc(S.net.name)}; a submission needs about ${gnot(NEEDED)}.
          <div style="margin-top:8px">${fundingHTML(S.net)}</div></div>`;
        wireFunding(state, () => { state.innerHTML = `<div class="note">Funded. Press the button again to sign.</div>`; });
        e.target.disabled = false;
        return;
      }
      state.innerHTML = `<div class="row"><span class="spin"></span>Approve the transaction in Adena…</div>`;
      const res = await adenaCall("DoContract", {
        messages: [{ type: "/vm.m_call", value: { caller: S.account.address, send: "", pkg_path: call.pkg_path, func: call.func, args: call.args } }],
        memo: "assayer",
      });
      if (res.status !== "success") throw new Error(res.message || res.type || "Transaction failed");
      await done({ hash: res.data?.hash, height: res.data?.height });
    } catch (err) {
      state.innerHTML = `<div class="err">${esc(err.message)}</div>`;
      e.target.disabled = false;
    }
  };
  $("#viaDev", m)?.addEventListener("click", async (e) => {
    e.target.disabled = true;
    state.innerHTML = `<div class="row"><span class="spin"></span>Broadcasting with test1…</div>`;
    try { await done(await api("submit-dev", { report: rep, network: S.net.id })); } catch (err) {
      state.innerHTML = `<div class="err">${esc(err.message)}</div>`;
      e.target.disabled = false;
    }
  });
}

// ---------------------------------------------------------------- board

function boardDown(err) {
  return `<div class="card empty"><h2>Board not reachable</h2><p class="muted">${esc(err.message)}</p>
    <p class="faint">${S.net.id === "local"
      ? "Start gnodev with the board: <code>gnodev local gno/p/assayer/pager/v0 gno/r/assayer/board</code>"
      : S.net.id === "mainnet" ? "Mainnet is audit-only until a board is deployed there (<code>-mainnet-board</code>)."
      : "Deploy it under your g1 address with <code>scripts/deploy-onyx.sh</code> (testnet GNOT from faucet.gno.land), then restart the server with <code>-testnet-board</code>."}</p></div>`;
}

async function renderBoard(page = 1) {
  view.innerHTML = `<div class="section"><div class="row"><div><div class="kicker">On chain · ${esc(S.net.name)}</div><h1>Assay board</h1></div></div>
    <div id="boardBody" style="margin-top:20px"><div class="row"><span class="spin"></span> Reading ${esc(S.net.board || "board")}…</div></div></div>`;
  const box = $("#boardBody");
  try {
    const [stats, list] = await Promise.all([boardAPI("stats"), boardAPI(`reports?page=${page}&size=15`)]);
    const pages = Math.max(1, Math.ceil(list.total / list.limit));
    box.innerHTML = `<div class="grid3"><div class="card stat"><div class="faint">Reports</div><div class="v">${stats.reports}</div></div>
      <div class="card stat"><div class="faint">Packages</div><div class="v">${stats.packages}</div></div>
      <div class="card stat"><div class="faint">Board realm</div><div class="mono" style="margin-top:8px;word-break:break-all">${esc(S.net.board)}</div></div></div>
      ${list.items.length ? `<div class="card scroll" style="margin-top:16px"><table class="tbl"><thead><tr><th>#</th><th>Score</th><th>Package</th><th>v</th><th>Findings</th><th>Worst function</th><th class="num">Height</th><th>Submitter</th></tr></thead><tbody>
      ${list.items.map((r) => `<tr style="cursor:pointer" data-id="${r.id}"><td class="mono">${r.id}</td>
        <td><span class="mini" style="border-color:${mark(r.scores.overall)}">${r.scores.overall}</span></td>
        <td><a href="#/board/pkg/${esc(r.pkgpath)}" class="mono">${esc(r.pkgpath)}</a></td><td>${r.version}</td>
        <td>${countChips(r.counts)}</td><td class="mono">${esc(cls(r.worst))}</td><td class="num">${r.height}</td><td class="mono faint">${esc(short(r.submitter, 8))}</td></tr>`).join("")}
      </tbody></table></div>
      <div class="pager"><button class="btn ghost small" id="prev" ${page <= 1 ? "disabled" : ""}>← Newer</button><span class="faint">page ${page} of ${pages}</span>
        <button class="btn ghost small" id="next" ${page >= pages ? "disabled" : ""}>Older →</button></div>`
      : `<div class="card empty" style="margin-top:16px"><h2>No reports yet</h2><p>Run an assay and sign it onto the board.</p><a class="btn" href="#/audit">Start an audit</a></div>`}`;
    $$("tr[data-id]", box).forEach((tr) => tr.addEventListener("click", (e) => { if (e.target.tagName !== "A") location.hash = "#/board/report/" + tr.dataset.id; }));
    $("#prev")?.addEventListener("click", () => renderBoard(page - 1));
    $("#next")?.addEventListener("click", () => renderBoard(page + 1));
  } catch (e) { box.innerHTML = boardDown(e); }
}

// Board reports carry no code lines; convert to the report shape the views use.
function fromBoard(b) {
  return {
    pkgpath: b.pkgpath, target: b.pkgpath, sourceHash: b.sourceHash, tool: b.tool, scores: b.scores,
    funcs: b.funcs || [],
    findings: (b.findings || []).map((f) => ({ ...f, category: (S.rules[f.rule] || {}).Category || "quality" })),
    board: b,
  };
}

async function renderBoardReport(id) {
  view.innerHTML = `<div class="section"><div class="row"><span class="spin"></span> Loading report #${esc(id)}…</div></div>`;
  let b;
  try { b = await boardAPI("report/" + id); } catch (e) { view.innerHTML = `<div class="section">${boardDown(e)}</div>`; return; }
  const rep = fromBoard(b);
  let files = [];
  try {
    const src = await api(`source?path=${encodeURIComponent(b.pkgpath)}&remote=${encodeURIComponent(S.net.rpc)}`);
    if (src.sourceHash === b.sourceHash) files = src.files;
  } catch { /* package not deployed on this network */ }
  const c = counts(rep.findings);
  view.innerHTML = `<div class="section">
    <div class="faint"><a href="#/board">Board</a> / <a href="#/board/pkg/${esc(b.pkgpath)}">${esc(b.pkgpath)}</a> / report ${b.id}</div>
    <div class="card rep-hero" style="margin-top:12px">${hallmark(b.scores.overall)}
      <div><div class="rep-title">${esc(b.pkgpath)} · version ${b.version}</div><div class="rep-verdict">${verdictWord(b.scores.overall)}</div>
      <div class="row">${countChips(c)}</div>
      <div class="chips" style="margin-top:12px"><span class="chip">height ${b.height}</span><span class="chip mono">${esc(b.tool)}</span>
        <span class="chip mono" title="${esc(b.submitter)}">by ${esc(short(b.submitter, 8))}</span><span class="chip mono" title="${esc(b.sourceHash)}">sha256 ${esc(b.sourceHash.slice(0, 12))}</span>
        ${files.length ? `<span class="chip" style="color:var(--ok)">✓ matches deployed source</span>` : ""}</div>
      ${catBlocks(b.scores)}
      <div class="row" style="margin-top:16px"><a class="btn ghost" href="#/board/pkg/${esc(b.pkgpath)}">Version history</a>
        ${S.net.gnoweb ? `<a class="btn ghost" href="${esc(gnowebLink(`:report/${b.id}`))}" target="_blank" rel="noopener">On gnoweb ↗</a>` : ""}
        <button class="btn ghost" id="toDiff">Compare…</button></div></div></div>
    ${b.funcs.length ? `<h2 style="margin:26px 0 12px">Measured cost</h2><div class="card scroll"><table class="tbl"><thead><tr><th>Function</th><th>Complexity</th>
      <th class="num">Gas @ n</th><th class="num">Per extra item</th><th class="num">Storage Δ</th></tr></thead><tbody>
      ${b.funcs.map((f) => `<tr><td class="mono">${esc(f.name)}</td><td><span class="cls ${growing(f.class) ? (f.class === "O(n^2)" ? "worse" : "bad") : "good"}">${esc(cls(f.class))}</span></td>
      <td class="num">${human(f.gasAtMaxN)} @ ${f.maxN}</td><td class="num">${human(f.gasPerItem)}</td><td class="num">${f.storageBytes} B</td></tr>`).join("")}</tbody></table></div>` : ""}
    <h2 style="margin:26px 0 12px">Findings</h2>
    ${rep.findings.length ? `<div class="card" style="overflow:hidden">${rep.findings.map((f) => findingCard(f, files, false)).join("")}</div>` : `<div class="card empty"><p>No findings.</p></div>`}
  </div>`;
  wireFindings(view);
  $("#toDiff").onclick = () => { S.diffPick = { before: null, after: "board:" + b.id }; location.hash = "#/diff"; };
}

async function renderBoardPkg(pkg) {
  view.innerHTML = `<div class="section"><div class="row"><span class="spin"></span> Loading history…</div></div>`;
  let h;
  try { h = await boardAPI(`pkg/${pkg}?page=1&size=30`); } catch (e) { view.innerHTML = `<div class="section">${boardDown(e)}</div>`; return; }
  const vs = h.items.slice().reverse(); // oldest first
  const W = 600, H = 60, pad = 8;
  const xs = (i) => pad + (vs.length === 1 ? (W - 2 * pad) / 2 : (i / (vs.length - 1)) * (W - 2 * pad));
  const ys = (s) => H - pad - (s / 100) * (H - 2 * pad);
  const path = vs.map((v, i) => `${i ? "L" : "M"}${xs(i)},${ys(v.scores.overall)}`).join("");
  const rows = h.items.map((v, idx) => {
    const prev = h.items[idx + 1];
    const deltas = (v.funcs || []).map((f) => {
      const p = prev?.funcs?.find((x) => x.name === f.name);
      if (!p || p.maxN !== f.maxN || !p.gasAtMaxN) return "";
      const pct = ((f.gasAtMaxN - p.gasAtMaxN) * 100) / p.gasAtMaxN;
      if (Math.abs(pct) < 0.05) return "";
      return `<span class="chip ${pct > 0 ? "up" : "down"}">${esc(f.name)} ${pct > 0 ? "▲ +" : "▼ "}${pct.toFixed(1)}%</span>`;
    }).join("");
    return `<tr data-id="${v.id}" style="cursor:pointer"><td>v${v.version}</td><td><span class="mini" style="border-color:${mark(v.scores.overall)}">${v.scores.overall}</span></td>
      <td>${countChips(v.counts)}</td><td><div class="chips">${deltas || '<span class="faint">—</span>'}</div></td><td class="num">${v.height}</td><td class="mono">#${v.id}</td></tr>`;
  }).join("");
  view.innerHTML = `<div class="section"><div class="faint"><a href="#/board">Board</a> / ${esc(pkg)}</div>
    <h1 style="margin-top:8px;word-break:break-all;font-size:clamp(22px,3vw,30px)">${esc(pkg)}</h1>
    <div class="card pad" style="margin-top:16px"><div class="row"><b>Overall score by version</b><span class="spacer"></span><span class="faint">${h.total} versions</span></div>
      <svg class="spark" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="Score trend"><path d="${path}"/>${vs.map((v, i) => `<circle r="4" cx="${xs(i)}" cy="${ys(v.scores.overall)}"><title>v${v.version}: ${v.scores.overall}</title></circle>`).join("")}</svg></div>
    <div class="card scroll" style="margin-top:16px"><table class="tbl"><thead><tr><th>Version</th><th>Score</th><th>Findings</th><th>Gas vs. previous version</th><th class="num">Height</th><th>Report</th></tr></thead>
      <tbody>${rows}</tbody></table></div></div>`;
  $$("tr[data-id]").forEach((tr) => (tr.onclick = () => (location.hash = "#/board/report/" + tr.dataset.id)));
}

// ---------------------------------------------------------------- diff

async function resolvePick(key) {
  if (!key) return null;
  if (key === "current") return S.current?.report || null;
  if (key.startsWith("board:")) return fromBoard(await boardAPI("report/" + key.slice(6)));
  return S.history.find((h) => h.key === key)?.report || null;
}

function renderDiff() {
  const pick = S.diffPick || { before: S.history[1]?.key || null, after: S.history[0]?.key || null };
  const opts = (sel) => `<option value="">Choose…</option>
    ${S.current ? `<option value="current" ${sel === "current" ? "selected" : ""}>Current report · ${esc(S.current.report.pkgpath)}</option>` : ""}
    ${S.history.map((h) => `<option value="${h.key}" ${sel === h.key ? "selected" : ""}>${esc(h.label)}</option>`).join("")}
    <option value="board" ${sel && sel.startsWith("board:") ? "selected" : ""}>Board report by id…</option>`;
  view.innerHTML = `<div class="section"><div class="kicker">Regression check</div><h1>Compare two assays</h1>
    <p class="muted">Before and after a change: score deltas, gas per function at the same n, complexity changes, fixed and new findings.</p>
    <div class="card pad" style="margin-top:18px"><div class="grid2" style="grid-template-columns:1fr 1fr">
      <label class="field"><span>Before</span><select class="input" id="pB">${opts(pick.before)}</select><input id="pBid" class="${pick.before?.startsWith("board:") ? "" : "hidden"}" placeholder="report id" value="${pick.before?.startsWith("board:") ? pick.before.slice(6) : ""}" style="margin-top:8px"></label>
      <label class="field"><span>After</span><select class="input" id="pA">${opts(pick.after)}</select><input id="pAid" class="${pick.after?.startsWith("board:") ? "" : "hidden"}" placeholder="report id" value="${pick.after?.startsWith("board:") ? pick.after.slice(6) : ""}" style="margin-top:8px"></label>
    </div><div class="row" style="margin-top:14px"><label class="field" style="width:200px"><span>Allowed gas increase (%)</span><input id="maxPct" value="10"></label>
      <span class="spacer"></span><button class="btn" id="doDiff">Compare</button></div></div>
    <div id="diffOut" style="margin-top:18px"></div></div>`;
  for (const [sel, idIn] of [["#pB", "#pBid"], ["#pA", "#pAid"]]) $(sel).onchange = (e) => $(idIn).classList.toggle("hidden", e.target.value !== "board");
  const key = (sel, idIn) => ($(sel).value === "board" ? ($(idIn).value.trim() ? "board:" + $(idIn).value.trim() : "") : $(sel).value);
  $("#doDiff").onclick = async () => {
    const out = $("#diffOut");
    out.innerHTML = `<div class="row"><span class="spin"></span> Comparing…</div>`;
    try {
      const [o, n] = await Promise.all([resolvePick(key("#pB", "#pBid")), resolvePick(key("#pA", "#pAid"))]);
      if (!o || !n) throw new Error("Choose both reports.");
      const d = await api("diff", { old: o, new: n, maxPct: parseFloat($("#maxPct").value) || 10 });
      out.innerHTML = diffHTML(o, n, d);
    } catch (e) { out.innerHTML = `<div class="err">${esc(e.message)}</div>`; }
  };
  if (pick.before && pick.after) $("#doDiff").click();
  S.diffPick = null;
}

function diffHTML(o, n, d) {
  const dl = (a, b) => { const x = b - a; return `<span class="${x > 0 ? "down" : x < 0 ? "up" : "faint"}">${x > 0 ? "▲ +" + x : x < 0 ? "▼ " + x : "="}</span>`; };
  let oldSum = 0, newSum = 0;
  const maxG = Math.max(1, ...d.funcs.map((f) => Math.max(f.oldGas || 0, f.newGas || 0)));
  const bar = (g, color) => `<div class="bar" style="height:8px;margin:3px 0"><i style="width:${Math.max(1, (Math.log10(g + 1) / Math.log10(maxG + 1)) * 100)}%;background:${color}"></i></div>`;
  const rows = d.funcs.map((f) => {
    if (!f.note) { oldSum += f.oldGas; newSum += f.newGas; }
    const change = f.note ? `<span class="faint">${esc(f.note)}</span>` : `<b class="${f.pct > 0.05 ? "up" : f.pct < -0.05 ? "down" : "faint"}">${f.pct > 0.05 ? "▲ +" : f.pct < -0.05 ? "▼ " : ""}${Math.abs(f.pct) < 0.05 ? "=" : f.pct.toFixed(1) + "%"}</b>`;
    const clsCell = f.oldClass && f.oldClass !== f.newClass ? `${esc(cls(f.oldClass))} → <span class="cls">${esc(cls(f.newClass))}</span>` : `<span class="cls">${esc(cls(f.newClass || f.oldClass))}</span>`;
    return `<tr><td class="mono">${esc(f.name)}</td><td>${clsCell}</td><td style="min-width:160px">${f.oldGas ? bar(f.oldGas, "var(--ink-3)") : ""}${f.newGas ? bar(f.newGas, "var(--gold)") : ""}</td>
      <td class="num">${f.oldGas ? human(f.oldGas) : "—"}</td><td class="num">${f.newGas ? human(f.newGas) : "—"}</td><td class="num">${change}</td></tr>`;
  }).join("");
  const totalPct = oldSum ? ((newSum - oldSum) * 100) / oldSum : 0;
  return `${d.regressions.length ? `<div class="banner bad"><b>✕ ${d.regressions.length} regression${d.regressions.length > 1 ? "s" : ""}</b><span>${d.regressions.map(esc).join(" · ")}</span></div>`
    : `<div class="banner ok"><b>✓ No regression</b><span>Safe to merge by these checks.</span></div>`}
    <div class="grid3" style="grid-template-columns:repeat(5,minmax(0,1fr));margin-top:14px">${["overall", ...CATS].map((k) => `<div class="card stat"><div class="faint">${k === "overall" ? "Overall" : CAT_LABEL[k]}</div>
      <div class="delta">${o.scores[k]} → ${n.scores[k]}</div><div>${dl(o.scores[k], n.scores[k])}</div></div>`).join("")}</div>
    ${d.funcs.length ? `<div class="card scroll" style="margin-top:14px"><table class="tbl"><thead><tr><th>Function</th><th>Complexity</th><th>Gas (log scale)</th><th class="num">Before</th><th class="num">After</th><th class="num">Δ</th></tr></thead>
      <tbody>${rows}${oldSum ? `<tr><td><b>Total</b></td><td></td><td></td><td class="num">${human(oldSum)}</td><td class="num">${human(newSum)}</td><td class="num"><b class="${totalPct > 0 ? "up" : "down"}">${totalPct > 0 ? "▲ +" : "▼ "}${totalPct.toFixed(1)}%</b></td></tr>` : ""}</tbody></table></div>` : ""}
    <div class="grid2" style="grid-template-columns:1fr 1fr;margin-top:14px">
      <div class="card pad"><h3>Fixed · ${d.goneFindings?.length || 0}</h3>${(d.goneFindings || []).map((f) => `<div style="margin-top:8px">${sevBadge(f.severity)} <span class="mono">${esc(f.rule)}</span> <span class="faint">${esc(f.file)}:${f.line}</span></div>`).join("") || '<p class="faint">None.</p>'}</div>
      <div class="card pad"><h3>New · ${d.newFindings?.length || 0}</h3>${(d.newFindings || []).map((f) => `<div style="margin-top:8px">${sevBadge(f.severity)} <span class="mono">${esc(f.rule)}</span> <span class="faint">${esc(f.file)}:${f.line}</span></div>`).join("") || '<p class="faint">None.</p>'}</div></div>`;
}

// ---------------------------------------------------------------- rules

function renderRules(sel) {
  const list = Object.values(S.rules);
  view.innerHTML = `<div class="section"><div class="kicker">Deterministic, line-cited</div><h1>The 21 rules</h1>
    <p class="muted">Same source, same findings, every time. Click a rule for the risk, the attacker's view and the fix.</p>
    <input id="rq" placeholder="Search rules: underflow, avl, Render, owner…" style="margin-top:14px;max-width:420px">
    <div id="rulesOut"></div></div>`;
  const draw = (q = "") => {
    const ql = q.toLowerCase();
    $("#rulesOut").innerHTML = CATS.map((cat) => {
      const rs = list.filter((r) => r.Category === cat && (!ql || (r.ID + r.Title + r.Risk + r.Fix).toLowerCase().includes(ql)));
      if (!rs.length) return "";
      return `<h2 style="margin:28px 0 12px">${CAT_LABEL[cat]}</h2><div class="rulegrid">${rs.map((r) => `<button class="card rulecard" data-rule="${r.ID}">
        <div class="row"><span class="id">${r.ID}</span><span class="spacer"></span>${sevBadge(r.Severity)}</div>
        <h3 style="margin-top:8px">${esc(r.Title)}</h3><div class="exp">${sel === r.ID ? explainHTML(r.ID) : ""}</div></button>`).join("")}</div>`;
    }).join("") || `<div class="empty"><p>No rule matches.</p></div>`;
    $$("[data-rule]").forEach((b) => (b.onclick = () => { const e = $(".exp", b); e.innerHTML = e.innerHTML ? "" : explainHTML(b.dataset.rule); }));
  };
  $("#rq").oninput = (e) => draw(e.target.value);
  draw();
  if (sel) $(`[data-rule="${sel}"]`)?.scrollIntoView({ block: "center" });
}

// ---------------------------------------------------------------- router

function route() {
  const h = decodeURIComponent(location.hash.replace(/^#\/?/, "")) || "audit";
  const [top] = h.split("/");
  $$("#nav a").forEach((a) => a.classList.toggle("on", a.dataset.route === top));
  window.scrollTo(0, 0);
  if (top === "audit") renderAudit();
  else if (top === "report") renderReport();
  else if (top === "board") {
    if (h.startsWith("board/report/")) renderBoardReport(h.slice("board/report/".length));
    else if (h.startsWith("board/pkg/")) renderBoardPkg(h.slice("board/pkg/".length));
    else renderBoard();
  } else if (top === "diff") renderDiff();
  else if (top === "rules") renderRules(h.split("/")[1]);
  else renderAudit();
}

async function init() {
  try {
    const [cfg, rules, demos] = await Promise.all([api("config"), api("rules"), api("demos")]);
    S.cfg = cfg;
    for (const r of rules) S.rules[r.ID] = r;
    S.demos = demos || [];
  } catch (e) {
    view.innerHTML = `<div class="empty section"><h2>Assayer server not reachable</h2><p class="muted">${esc(e.message)}</p>
      <p>Start it with <code>assayer serve</code> and open the address it prints.</p></div>`;
    return;
  }
  $("#ver").textContent = "v" + S.cfg.version;
  $("#envInfo").textContent = [S.cfg.gno ? "gno ✓" : "gno ✗ (no offline gas)", S.cfg.ai ? "AI: " + S.cfg.ai : "AI: explain cards only"].join(" · ");
  const sel = $("#netSel");
  sel.innerHTML = S.cfg.networks.map((n) => `<option value="${esc(n.id)}">${esc(n.name)}</option>`).join("");
  const saved = store.get("net", S.cfg.networks[0]?.id);
  S.net = S.cfg.networks.find((n) => n.id === saved) || S.cfg.networks[0];
  sel.value = S.net.id;
  sel.onchange = () => { S.net = S.cfg.networks.find((n) => n.id === sel.value); store.set("net", S.net.id); pingNet(); route(); };
  S.history = store.get("history", []);
  if (S.demos[1] && !S.src.demo) { S.src.demo = S.demos[1].name; S.bench = S.demos[1].bench || ""; }
  $("#walletBtn").onclick = async () => {
    try {
      if (!S.account) { await connectWallet(); if (!S.account) return; toast("Connected " + short(S.account.address, 8)); }
      walletModal();
    } catch (e) { toast(e.message, 4000); }
  };
  if (adena()) {
    try {
      adena().On?.("changedAccount", (addr) => { if (S.account) { S.account.address = addr; renderWallet(); } });
      adena().On?.("changedNetwork", (net) => { if (S.account) { S.account.chainId = net; renderWallet(); } });
    } catch { /* older extension */ }
  }
  pingNet();
  window.addEventListener("hashchange", route);
  route();
}

init();
