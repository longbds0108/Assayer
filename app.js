// Assayer dApp. Talks to `assayer serve` (/api/*) for audits, to the chain RPC
// for the board and balances, and to the Adena wallet for signing.

import { mountLanding } from "./landing.js";

const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];
const esc = (v) => String(v ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const view = $("#view");

const SEV = ["critical", "high", "medium", "low", "info"];
const SEV_LETTER = { critical: "C", high: "H", medium: "M", low: "L", info: "i" };
const CATS = ["security", "state", "cost", "quality"];
const CAT = { security: ["Security", "S"], state: ["State", "T"], cost: ["Cost", "C"], quality: ["Quality", "Q"] };
const SIMPLE = new Set(["string", "int", "int64", "int32", "uint", "uint64", "uint32", "bool", "address"]);
const NEEDED = 3e6; // ugnot: ~1 GNOT gas fee headroom + ~2 GNOT storage deposit for one Submit

const S = {
  cfg: null, net: null, rules: {}, demos: [],
  current: null, // { id, report, files, markdown, took, review, gasAsked }
  history: [], account: null,
  src: { mode: "demo", demo: "", files: [], pkgpath: "", path: "" },
  measure: true, bench: null, funcs: [], funcsKey: "",
  diffPick: null,
};

// ---------------------------------------------------------------- storage & format

const store = {
  get(k, d) { try { const v = localStorage.getItem("assayer:" + k); return v ? JSON.parse(v) : d; } catch { return d; } },
  set(k, v) { try { localStorage.setItem("assayer:" + k, JSON.stringify(v)); } catch { /* full or blocked: the page still works */ } },
};

function human(g) {
  const a = Math.abs(g), t = (x, d) => String(+x.toFixed(d));
  if (a >= 1e9) return t(g / 1e9, 2) + "B";
  if (a >= 1e6) return t(g / 1e6, 2) + "M";
  if (a >= 1e3) return t(g / 1e3, 1) + "k";
  return String(Math.round(g));
}
const group = (n) => Number(n).toLocaleString("en-US");
const cls = (c) => String(c || "?").replace("^2", "²");
const short = (s, n = 10) => (s && s.length > n + 6 ? s.slice(0, n) + "…" + s.slice(-4) : s || "");
const band = (s) => (s < 50 ? "var(--fail)" : s < 80 ? "var(--warn)" : "var(--pass)");
// Code already on chain gets a verdict about the code, not about deploying it.
const verdictText = (s, deployed) => deployed
  ? (s < 50 ? "Unsafe as deployed" : s < 80 ? "Needs fixes" : "Looks good")
  : (s < 50 ? "Not safe to deploy" : s < 80 ? "Fix before deploying" : "Ready to deploy");
const growing = (c) => ["O(n)", "O(n log n)", "O(n^2)"].includes(c);
const clsTone = (c) => (c === "O(n^2)" ? "worse" : growing(c) ? "bad" : "good");
const gnot = (u) => (u / 1e6).toLocaleString("en-US", { maximumFractionDigits: 2 }) + " GNOT";
const sevRank = (s) => SEV.indexOf(s);

function toast(msg, ms = 2800) {
  const t = $("#toast");
  t.textContent = msg;
  t.classList.add("show");
  clearTimeout(toast.h);
  toast.h = setTimeout(() => t.classList.remove("show"), ms);
}

// ---------------------------------------------------------------- api & chain

// WEB is the hosted build: the Go server runs in this page as WebAssembly
// (cmd/assayer-web) and api() calls it directly instead of over HTTP.
const WEB = !!window.ASSAYER_WEB;
let wasmLoad = null;
function wasmReady() {
  if (window.assayerReady) return Promise.resolve();
  wasmLoad ??= (async () => {
    const go = new window.Go();
    const res = await fetch("assayer.wasm.gz");
    if (!res.ok) throw new Error(`Could not load the analyzer (${res.status}).`);
    // Some hosts send .gz with Content-Encoding: gzip and the browser has
    // already unpacked it; only gunzip what still starts with the gzip magic.
    let bytes = await res.arrayBuffer();
    const head = new Uint8Array(bytes, 0, 2);
    if (head[0] === 0x1f && head[1] === 0x8b) {
      bytes = await new Response(new Blob([bytes]).stream().pipeThrough(new DecompressionStream("gzip"))).arrayBuffer();
    }
    const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
    const ready = new Promise((ok) => (window.onAssayerReady = ok));
    go.run(instance);
    await ready;
  })();
  return wasmLoad;
}

async function api(path, body) {
  let status, text;
  if (WEB) {
    await wasmReady();
    const r = await window.assayerFetch(body === undefined ? "GET" : "POST", "/api/" + path, body === undefined ? undefined : JSON.stringify(body));
    status = r.status; text = r.body;
  } else {
    const res = await fetch("/api/" + path, body === undefined ? {} : {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
    });
    status = res.status; text = await res.text();
  }
  let data;
  try { data = JSON.parse(text); } catch { throw new Error(`The server answered ${status} without data.`); }
  if (status >= 400 || (data && data.error)) throw new Error(data.error || `HTTP ${status}`);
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

async function balance(net, addr) {
  const raw = (await abci(net, "bank/balances/" + addr)).replace(/"/g, "");
  const m = raw.match(/(\d+)ugnot/);
  return m ? Number(m[1]) : 0;
}

// curBoard is the board the board pages read: the open-results board, or the
// commit-reveal (sealed) board when one is set up and selected.
const curBoard = (net = S.net) => (S.sealed && net.sealedBoard ? net.sealedBoard : net.board);

async function boardAPI(route) {
  if (!curBoard()) throw new Error("No board is set up for this network.");
  const data = JSON.parse(await abci(S.net, "vm/qrender", curBoard() + ":api/" + route));
  if (data.error) throw new Error(data.error === "not found" ? "Not found on the board." : data.error);
  return data;
}

async function pingNet() {
  const dot = $("#netDot");
  dot.className = "dot";
  try {
    const r = await fetch(rpcURL(S.net.rpc) + "/status", { signal: AbortSignal.timeout(4000) });
    dot.className = "dot " + (r.ok ? "up" : "down");
    dot.title = r.ok ? `${S.net.name} is reachable` : `${S.net.name} is not answering`;
  } catch { dot.className = "dot down"; dot.title = `${S.net.name} is not answering`; }
}

const gnowebLink = (suffix, net = S.net) => net.gnoweb + curBoard(net).replace(/^gno\.land/, "") + suffix;

// ---------------------------------------------------------------- modal

function openModal(html) {
  const m = $("#modal");
  $("#modalBody").innerHTML = html;
  $$("[data-close]", m).forEach((b) => (b.onclick = () => m.close()));
  if (!m.open) m.showModal();
  return m;
}
$("#modal").addEventListener("click", (e) => { if (e.target.id === "modal") e.target.close(); });

// ---------------------------------------------------------------- wallet (Adena)

const adena = () => window.adena;
async function adenaCall(fn, ...args) {
  try { return await adena()[fn](...args); } catch (e) { return { status: "failure", message: e?.message || String(e) }; }
}

async function connectWallet() {
  if (!adena()) { openModal(installAdena()); return null; }
  const c = await adenaCall("AddEstablish", "Assayer");
  if (c.status !== "success" && c.type !== "ALREADY_CONNECTED") throw new Error(c.message || "The wallet refused the connection.");
  const acc = await adenaCall("GetAccount");
  if (acc.status !== "success") throw new Error(acc.message || "Could not read the wallet account.");
  S.account = { address: acc.data.address, chainId: acc.data.chainId || acc.data.chain_id };
  renderWallet();
  return S.account;
}

async function ensureNetwork(net) {
  if (!S.account || S.account.chainId === net.chainId) return;
  let r = await adenaCall("SwitchNetwork", net.chainId);
  if (r.status !== "success" && r.type !== "REDUNDANT_CHANGE_REQUEST") {
    const add = await adenaCall("AddNetwork", { chainId: net.chainId, chainName: net.name, rpcUrl: rpcURL(net.rpc) });
    if (add.status !== "success" && add.type !== "NETWORK_ALREADY_EXISTS") throw new Error(add.message || "Adena did not add the network.");
    r = await adenaCall("SwitchNetwork", net.chainId);
    if (r.status !== "success") throw new Error(r.message || `Switch Adena to ${net.chainId} and try again.`);
  }
  S.account.chainId = net.chainId;
  renderWallet();
}

function renderWallet() {
  const b = $("#walletBtn");
  b.querySelector("span").textContent = S.account ? short(S.account.address, 8) : "CONNECT WALLET";
  b.title = S.account ? `${S.account.address} on ${S.account.chainId}` : "Connect the Adena wallet";
}

function installAdena() {
  return `<div class="modal-in"><h2 id="modalTitle">Install Adena to publish</h2>
    <p class="muted">Assayer signs board submissions with <a href="https://adena.app/" target="_blank" rel="noopener">Adena</a>, the Gno.land browser wallet.
    Install it, then reload this page.</p>
    <p class="muted">Audits, gas measurement and comparisons work without a wallet. The publish dialog also gives you the <code>gnokey</code> command${S.cfg.devKey ? ", and on the local network a test key" : ""}.</p>
    <div class="row" style="justify-content:flex-end"><button class="btn quiet" data-close>Close</button>
    <a class="btn" href="https://adena.app/" target="_blank" rel="noopener">Get Adena</a></div></div>`;
}

function fundingHTML(net) {
  if (net.id === "local") {
    return S.cfg.devKey
      ? `<button class="btn quiet sm" data-fund>Send 10,000 local GNOT to this wallet</button>`
      : `<p class="small">Restart gnodev with <code>-add-account ${esc(S.account?.address || "g1…")}=10000000000ugnot</code>, or start the server with <code>-dev-key test1</code>.</p>`;
  }
  if (net.faucet) return `<a class="btn quiet sm" href="${esc(net.faucet)}" target="_blank" rel="noopener">Get testnet GNOT from the faucet</a>`;
  return `<p class="small">Mainnet has no faucet.</p>`;
}

function wireFunding(root, after) {
  $$("[data-fund]", root).forEach((b) => (b.onclick = async () => {
    b.disabled = true;
    try {
      await api("fund-dev", { address: S.account.address, network: S.net.id });
      toast("Sent 10,000 GNOT on the local network");
      after && after();
    } catch (e) { toast(e.message, 5000); b.disabled = false; }
  }));
}

function walletModal() {
  const a = S.account, net = S.net;
  const m = openModal(`<div class="modal-in"><h2 id="modalTitle">Wallet</h2>
    <dl class="facts"><div><dt>Address</dt><dd><code>${esc(a.address)}</code></dd></div>
      <div><dt>Adena network</dt><dd>${esc(a.chainId || "unknown")}</dd></div>
      <div><dt>Balance on ${esc(net.name)}</dt><dd id="balVal">reading…</dd></div></dl>
    ${a.chainId && a.chainId !== net.chainId ? `<div class="msg warn">Adena is on <b>${esc(a.chainId)}</b>, the app on <b>${esc(net.chainId)}</b>.
      <button class="link" id="switchNet">Switch Adena to ${esc(net.chainId)}</button></div>` : ""}
    <div class="opt"><b>Funding</b><p class="small">Publishing a report pays a gas fee (at least 1 ugnot per 1,000 gas) and locks a storage
      deposit of 100 ugnot per byte. Keep about 3 GNOT.</p><div>${fundingHTML(net)}</div></div>
    <div class="row" style="justify-content:flex-end"><button class="btn quiet" data-close>Close</button></div></div>`);
  const refresh = async () => {
    try { $("#balVal", m).textContent = gnot(await balance(net, a.address)); } catch { $("#balVal", m).textContent = "unavailable"; }
  };
  refresh();
  wireFunding(m, () => setTimeout(refresh, 1500));
  $("#switchNet", m)?.addEventListener("click", async () => {
    try { await ensureNetwork(net); walletModal(); } catch (e) { toast(e.message, 5000); }
  });
}

// ---------------------------------------------------------------- hallmarks (signature element)

const SHIELD = "M4 4H68V48C68 66 52 78 36 82C20 78 4 66 4 48Z";
const SHIELD_IN = "M9 9H63V47C63 62 50 72 36 76C22 72 9 62 9 47Z";
const LOZ = "M34 3H86L117 34V86L86 117H34L3 86V34Z";
const LOZ_IN = "M37 9H83L111 37V83L83 111H37L9 83V37Z";

function hallmarks(scores, animate = false, compact = false) {
  const anim = (i) => (animate ? ` class="mark stamp-in" style="animation-delay:${i * 70}ms"` : ` class="mark"`);
  const [ow, sw, sh] = compact ? [92, 54, 64] : [120, 72, 86];
  const overall = `<div${anim(0)}><svg width="${ow}" height="${ow}" viewBox="0 0 120 120" role="img" aria-label="Overall ${scores.overall} of 100">
      <path class="plate" d="${LOZ}"/><path class="edge" d="${LOZ}"/><path class="edge-in" d="${LOZ_IN}"/>
      <text class="big" x="60" y="76" text-anchor="middle" fill="${band(scores.overall)}">${scores.overall}</text>
      <text class="of" x="60" y="97" text-anchor="middle">of 100</text></svg><span class="name">Overall</span></div>`;
  const cats = CATS.map((k, i) => `<div${anim(i + 1)}><svg width="${sw}" height="${sh}" viewBox="0 0 72 86" role="img" aria-label="${CAT[k][0]} ${scores[k]} of 100">
      <path class="plate" d="${SHIELD}"/><path class="edge" d="${SHIELD}"/><path class="edge-in" d="${SHIELD_IN}"/>
      <text class="letter" x="36" y="28" text-anchor="middle">${CAT[k][1]}</text>
      <text class="num" x="36" y="62" text-anchor="middle" fill="${band(scores[k])}">${scores[k]}</text></svg>
      <span class="name">${CAT[k][0]}</span></div>`).join("");
  return `<div class="marks${compact ? " compact" : ""}">${overall}${cats}</div>`;
}

const miniMark = (s) => `<span class="mini"><svg viewBox="0 0 120 120" role="img" aria-label="Score ${s}"><path d="${LOZ}" fill="var(--plate-2)" stroke="var(--ink)" stroke-width="6"/>
  <text x="60" y="80" text-anchor="middle" style="font:800 56px var(--display)" fill="${band(s)}">${s}</text></svg></span>`;

const sevMark = (s) => `<svg class="sevmark" viewBox="0 0 72 86" role="img" aria-label="${esc(s)}"><path d="${SHIELD}" fill="var(--${s === "critical" ? "crit" : s === "high" ? "high" : s === "medium" ? "med" : s === "low" ? "low" : "info"})"/>
  <text x="36" y="56" text-anchor="middle" style="font:800 40px var(--display)" fill="#fff">${SEV_LETTER[s] || "?"}</text></svg>`;

function counts(findings) {
  const c = {};
  for (const f of findings || []) c[f.severity] = (c[f.severity] || 0) + 1;
  return c;
}
const sevColor = { critical: "var(--crit)", high: "var(--high)", medium: "var(--med)", low: "var(--low)", info: "var(--info)" };
function countsLine(c) {
  const parts = SEV.filter((s) => c[s]).map((s) => `<span><i style="background:${sevColor[s]}"></i>${c[s]} ${s}</span>`);
  return `<div class="counts">${parts.length ? parts.join("") : "<span>No findings</span>"}</div>`;
}
// Page hero in the home page's display style (IDagent PageHero): small kicker,
// huge tight headline, lede, optional aside, optional breadcrumbs.
function pageHero(kicker, title, lede = "", aside = "", crumbs = "") {
  return `<section class="page-hero">
    <div class="page-hero__copy">${crumbs ? `<div class="crumbs">${crumbs}</div>` : ""}<p class="sp-label">${kicker}</p>
      <h1>${title}</h1>${lede ? `<div class="lede">${lede}</div>` : ""}</div>
    ${aside ? `<div class="page-hero__aside">${aside}</div>` : ""}</section>`;
}

// netBadge names the network a page reads, with a link to the same page on
// the other network that has a board.
function netBadge() {
  const other = S.cfg.networks.find((n) => n.id !== S.net.id && n.board && n.id !== "local");
  const route = location.hash.replace(/\?.*$/, "") || "#/";
  const kind = { mainnet: "MAINNET", testnet: "TESTNET", local: "LOCAL" }[S.net.id] || "";
  const keep = S.sealed && other?.sealedBoard ? "&board=sealed" : "";
  return `<span class="net-line"><span class="net-badge net-${esc(S.net.id)}"><i></i>${kind} · ${esc(S.net.chainId.toUpperCase())}${S.sealed && S.net.sealedBoard ? " · SEALED" : ""}</span>${other
    ? `<a class="net-switch" href="${esc(route)}?net=${esc(other.id)}${keep}">View on ${esc(other.name)}</a>` : ""}</span>`;
}

// Section heading: title on the left, violet kicker on the right (IDagent SectionHead).
const sectionHead = (title, kicker = "", note = "") => `<div class="section-head"><div><h2>${title}</h2>${note ? `<p>${note}</p>` : ""}</div>${kicker ? `<span class="sp-label accent">${kicker}</span>` : ""}</div>`;

// Row of stat cells divided by hairlines (IDagent StatStrip).
const statStrip = (items) => `<dl class="stat-strip" style="grid-template-columns:repeat(${items.length},minmax(0,1fr))">${items.map(([k, v, tone]) => `<div><dt class="sp-label">${k}</dt><dd${tone ? ` style="color:${tone}"` : ""}>${v}</dd></div>`).join("")}</dl>`;

const splitBtn = (label, attrs) => `<button class="btn split" ${attrs}><span>${label}</span><span class="ico" aria-hidden="true">↗</span></button>`;
const shortName = (p) => String(p || "").split("/").pop();

const countsText = (c) => SEV.filter((s) => c[s]).map((s) => `${c[s]} ${s}`).join(", ") || "no findings";

// ---------------------------------------------------------------- findings

// Rule findings are advisory; their confidence comes from the held-out
// evaluation (docs/EVALUATION.md). Measured gas needs no grade.
function confOf(id) { return (S.rules[id] || {}).Confidence || { level: "unmeasured" }; }
function confText(c) {
  if (c.level === "fact") return "Check of fact";
  if (c.level === "unmeasured") return "Advisory · confidence not measured";
  return `Advisory · ${c.level} confidence`;
}
function confTitle(c) {
  if (c.level === "fact") return "A quality check: true or false by inspection, not a judgement.";
  const seen = c.judged ? `${c.right} of ${c.judged} findings of this rule were right on held-out sample ${c.sample}` : "This rule had no findings on the held-out sample";
  return `${seen}. Static rules read the code and can be wrong; measured gas is the authoritative result.`;
}
function confChip(id) { const c = confOf(id); return `<span class="conf ${esc(c.level)}" title="${esc(confTitle(c))}">${confText(c)}</span>`; }

function explainHTML(id) {
  const r = S.rules[id];
  if (!r) return "";
  return `<div class="card-explain"><p><b>Risk.</b> ${esc(r.Risk)}</p>
    ${r.Attacker ? `<p><b>How it gets abused.</b> ${esc(r.Attacker)}</p>` : ""}
    <p><b>Check.</b> ${esc(r.Check)}</p><p><b>Fix.</b> ${esc(r.Fix)}</p>
    ${r.Example ? `<pre><code>${esc(r.Example)}</code></pre>` : ""}</div>`;
}

function context(files, f, n = 3) {
  const file = (files || []).find((x) => x.name === f.file);
  if (!file) return "";
  const lines = file.body.split("\n");
  let out = "";
  for (let i = Math.max(1, f.line - n); i <= Math.min(lines.length, f.line + n); i++) {
    out += `<div class="${i === f.line ? "hit" : ""}"><span>${i}</span><span>${esc(lines[i - 1])}</span></div>`;
  }
  return `<div class="ctx">${out}</div>`;
}

function entry(f, files, withSource) {
  const r = S.rules[f.rule] || {};
  const pkgLevel = f.category === "quality" && !f.code;
  const proof = f.verdict ? `<div class="proof ${f.verdict.startsWith("confirmed") ? "ok" : "fp"}">${f.verdict.startsWith("confirmed")
    ? "Confirmed by measurement:" : "Measurement disagrees:"} ${esc(f.verdict.replace(/^(confirmed|possible false positive):\s*(measured\s*)?/, ""))}</div>` : "";
  return `<li class="entry" data-sev="${esc(f.severity)}" data-cat="${esc(f.category)}">${sevMark(f.severity)}<div>
    <div class="top-line"><span class="title">${esc(r.Title || f.rule)}</span><span class="rid">${esc(f.rule)}</span>${confChip(f.rule)}
      ${pkgLevel ? "" : `<span class="loc">${esc(f.file)}:${f.line}</span>`}</div>
    ${f.message ? `<p class="what">${esc(f.message)}${f.note ? ` (${esc(f.note)})` : ""}</p>` : ""}
    ${!pkgLevel && f.code ? `<div class="line1"><b>${f.line}</b>${esc(f.code)}</div>` : ""}
    ${proof}
    <div class="more"><button class="link" data-more data-label="${pkgLevel ? "the fix" : "context and fix"}">Show ${pkgLevel ? "the fix" : "context and fix"}</button>
      ${withSource && !pkgLevel && files?.some((x) => x.name === f.file) ? `<button class="link" data-goto="${esc(f.file)}:${f.line}">Open in source</button>` : ""}</div>
    <div class="exp" hidden>${pkgLevel ? "" : context(files, f)}${explainHTML(f.rule)}</div></div></li>`;
}

const sortFindings = (fs) => fs.slice().sort((a, b) => sevRank(a.severity) - sevRank(b.severity) || CATS.indexOf(a.category) - CATS.indexOf(b.category) || a.line - b.line);

function wireEntries(root) {
  $$("[data-more]", root).forEach((b) => (b.onclick = () => {
    const box = $(".exp", b.closest(".entry"));
    box.hidden = !box.hidden;
    b.textContent = (box.hidden ? "Show " : "Hide ") + b.dataset.label;
  }));
}

// ---------------------------------------------------------------- charts & markdown

const MODELS = {
  "O(log n)": (n) => Math.log2(Math.max(n, 1)), "O(n)": (n) => n,
  "O(n log n)": (n) => n * Math.log2(Math.max(n, 1)), "O(n^2)": (n) => n * n,
};

function gasChart(fn) {
  const pts = fn.points || [];
  if (pts.length < 2) return "";
  const W = 340, H = 180, L = 58, R = 10, T = 10, B = 28;
  const maxN = Math.max(...pts.map((p) => p.n)), top = Math.max(...pts.map((p) => p.gas)) * 1.12 || 1;
  const x = (n) => L + (n / maxN) * (W - L - R), y = (g) => H - B - (g / top) * (H - T - B);
  const m = MODELS[fn.fit?.class];
  let curve = "";
  if (m || fn.fit?.class === "O(1)") {
    const d = [];
    for (let i = 0; i <= 40; i++) {
      const n = (i / 40) * maxN, g = m ? fn.fit.a + fn.fit.b * m(n) : fn.fit.a;
      d.push(`${i ? "L" : "M"}${x(n).toFixed(1)},${y(Math.max(0, g)).toFixed(1)}`);
    }
    curve = `<path class="fit" d="${d.join("")}"/>`;
  }
  const yt = [0, 0.5, 1].map((t) => { const g = (top * t) / 1.12; return `<line class="grid" x1="${L}" x2="${W - R}" y1="${y(g)}" y2="${y(g)}"/><text x="${L - 6}" y="${y(g) + 4}" text-anchor="end">${human(g)}</text>`; }).join("");
  const xt = pts.map((p) => `<text x="${x(p.n)}" y="${H - 8}" text-anchor="middle">${p.n}</text>`).join("");
  const dots = pts.map((p) => `<circle class="pt" r="3.8" cx="${x(p.n)}" cy="${y(p.gas)}"><title>${p.n} items: ${group(p.gas)} gas</title></circle>`).join("");
  return `<figure class="chart" style="margin:0"><div class="row"><b class="code-font">${esc(fn.name)}</b><span class="cls ${clsTone(fn.class)}">${esc(cls(fn.class))}</span>
    <span class="spacer"></span><span class="small">${fn.crossing ? "transaction" : "query"}</span></div>
    <svg viewBox="0 0 ${W} ${H}" role="img" aria-label="Gas of ${esc(fn.name)} as the state grows">${yt}<line class="axis" x1="${L}" x2="${W - R}" y1="${H - B}" y2="${H - B}"/>${curve}${dots}${xt}</svg>
    <figcaption class="small">Gas per call by items in state. Line: fitted ${esc(cls(fn.fit?.class))}${fn.fit?.r2 != null ? `, R² ${fn.fit.r2.toFixed(3)}` : ""}.</figcaption></figure>`;
}

function md(src) {
  const lines = String(src).split("\n");
  let out = "", i = 0;
  const inline = (s) => esc(s).replace(/`([^`]+)`/g, "<code>$1</code>").replace(/\*\*([^*]+)\*\*/g, "<b>$1</b>")
    .replace(/\[([^\]]+)\]\((https?:[^)]+)\)/g, '<a href="$2" target="_blank" rel="noopener">$1</a>');
  while (i < lines.length) {
    const l = lines[i];
    if (l.startsWith("```")) {
      const lang = l.slice(3).trim(), body = [];
      for (i++; i < lines.length && !lines[i].startsWith("```"); i++) body.push(lines[i]);
      i++;
      out += `<pre><code>${body.map((b) => { const e = esc(b); return lang === "diff" ? (b.startsWith("+") ? `<span class="add">${e}</span>` : b.startsWith("-") ? `<span class="del">${e}</span>` : e) : e; }).join("\n")}</code></pre>`;
      continue;
    }
    let m;
    if ((m = l.match(/^(#{1,3})\s+(.*)/))) out += `<h${m[1].length + 1}>${inline(m[2])}</h${m[1].length + 1}>`;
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
  return /^gno\.land\/[rp]\//.test(s.path.trim());
}

function sourceReq() {
  const s = S.src;
  if (s.mode === "demo") return { source: "demo", demo: s.demo };
  if (s.mode === "files") return { source: "files", files: s.files, pkgpath: s.pkgpath.trim() };
  return { source: "path", path: s.path.trim(), remote: S.net.rpc };
}

// In the hosted build only the examples carry gas (measured when the site was built).
const gasPossible = () => (S.cfg.gno || (S.cfg.web && S.src.mode === "demo")) && S.src.mode !== "path" && sourceReady();

function renderAudit() {
  view.innerHTML = `<div class="page">
    ${S.cfg.web
      ? pageHero("AUDIT · GNO 1.8 · IN YOUR BROWSER", "Audit<br>a realm",
        "Pick an example, add your own files, or read a deployed realm from the chain. In the browser the 21 rules run on any code. The examples also carry the gas that <code>gno test</code> measured when this site was built; measuring your own code needs the local app.")
      : pageHero("AUDIT · GNO 1.8 · GAS MEASURED OFFLINE", "Audit<br>a realm",
        "Pick an example, add your own files, or read a deployed realm from the chain. Each finding comes with its line; gas is measured by running the code on this machine with <code>gno test</code>.")}
    <div class="audit-grid">
      <div class="sheet steps">
        <section class="step"><div class="step-head"><span class="step-no">01</span><h3>Choose the code</h3></div>
          <div class="picker" role="tablist" aria-label="Source">
            ${[["demo", "Examples"], ["files", "Your files"], ["path", "Deployed realm"]].map(([k, l]) => `<button role="tab" data-mode="${k}" aria-selected="${S.src.mode === k}">${l}</button>`).join("")}
          </div><div id="srcBody"></div></section>
        <section class="step"><div class="step-head"><span class="step-no">02</span><h3>Measure gas</h3><span class="sp-label">optional</span></div><div id="gasBody"></div></section>
        <section class="step"><div class="step-head"><span class="step-no">03</span><h3>Run</h3></div>
          <div class="row">${splitBtn("Run audit", 'id="run"')}<span class="small" id="runHint"></span></div>
          <div id="runState"></div></section>
      </div>
      <aside class="sheet get">
        <div class="card-head"><h3>What you get</h3></div>
        <ol class="get-list">
          <li class="sp-rule"><span class="sp-label">01</span><b>Findings on their line</b><p>21 rules for logic bugs, state layout, cost and quality. Each shows the code line, the risk and the fix.</p></li>
          <li class="sp-rule"><span class="sp-label">02</span><b>Gas as the state grows</b><p>Each call measured at five state sizes, fitted from O(1) to O(n²), with the size where it stops fitting in a block.</p></li>
          <li class="sp-rule"><span class="sp-label">03</span><b>Five scores</b><p>Overall, security, state, cost and quality, from fixed deductions. The same code always gets the same score.</p></li>
          <li class="sp-rule"><span class="sp-label">04</span><b>A record on chain</b><p>Publish the report to the board with Adena. Each new audit of a package adds a version.</p></li>
        </ol>
      </aside>
    </div></div>`;
  $$("[data-mode]").forEach((b) => (b.onclick = () => { S.src.mode = b.dataset.mode; renderAudit(); }));
  renderSourceBody();
  renderGasBody();
  refreshRun();
  $("#run").onclick = runAudit;
}

function refreshRun() {
  const ok = sourceReady();
  $("#run").disabled = !ok;
  $("#runHint").textContent = ok ? "" : S.src.mode === "path" ? "Enter a path that starts with gno.land/r/ or gno.land/p/." : "Choose the code first.";
}

function sourceChanged() {
  refreshRun();
  S.funcsLoad = loadFuncs();
}

function renderSourceBody() {
  const box = $("#srcBody"), s = S.src;
  if (s.mode === "demo") {
    box.innerHTML = S.demos.length ? S.demos.map((d) => `<button class="choice" data-demo="${esc(d.name)}" aria-pressed="${s.demo === d.name}">
        <span class="radio"></span><b>${esc(d.name)}</b><span class="d">${esc(d.summary || d.pkgpath)}</span></button>`).join("")
      : `<div class="msg note">No examples found. Start the server from the Assayer repository, or pass <code>-workspace</code>.</div>`;
    $$("[data-demo]", box).forEach((b) => (b.onclick = () => { if (s.demo === b.dataset.demo) return; s.demo = b.dataset.demo; S.bench = null; S.funcsKey = ""; renderSourceBody(); sourceChanged(); }));
  } else if (s.mode === "files") {
    box.innerHTML = `<div class="drop" id="drop"><b>Drop .gno files or a package folder</b>
      <p class="small" style="margin:6px 0 12px">gnomod.toml and README.md are read too. Files go only to the Assayer server on this machine.</p>
      <div class="row" style="justify-content:center"><label class="btn quiet sm">Choose files<input type="file" id="pick" multiple accept=".gno,.toml,.md" hidden></label>
      <label class="btn quiet sm">Choose folder<input type="file" id="pickDir" webkitdirectory hidden></label>
      <button class="btn quiet sm" id="paste" type="button">Paste code</button></div></div>
      ${s.files.length ? `<ul class="files">${s.files.map((f, i) => `<li>${esc(f.name)}<button data-rm="${i}" aria-label="Remove ${esc(f.name)}">×</button></li>`).join("")}</ul>` : ""}
      <p class="small" id="skipped"></p>
      <label class="field" style="margin-top:14px"><span>Package path</span><input id="pkgpath" placeholder="gno.land/r/you/myrealm" value="${esc(s.pkgpath)}">
        <span class="hint">Leave empty to use gnomod.toml, or gno.land/r/demo/&lt;package name&gt;.</span></label>`;
    const add = async (list) => {
      const skipped = [];
      for (const file of list) {
        if (!/\.gno$|^gnomod\.toml$|^readme\.md$/i.test(file.name)) { skipped.push(file.name); continue; }
        const body = await file.text();
        s.files = s.files.filter((f) => f.name !== file.name).concat({ name: file.name, body });
      }
      renderSourceBody(); sourceChanged();
      if (skipped.length) $("#skipped").textContent = `Skipped ${skipped.length} other file${skipped.length > 1 ? "s" : ""}: ${skipped.slice(0, 4).join(", ")}${skipped.length > 4 ? "…" : ""}`;
    };
    $("#pick").onchange = (e) => add(e.target.files);
    $("#pickDir").onchange = (e) => add(e.target.files);
    const drop = $("#drop");
    drop.ondragover = (e) => { e.preventDefault(); drop.classList.add("over"); };
    drop.ondragleave = () => drop.classList.remove("over");
    drop.ondrop = async (e) => {
      e.preventDefault(); drop.classList.remove("over");
      const files = [];
      const walk = async (en) => {
        if (en.isFile) files.push(await new Promise((r) => en.file(r)));
        else if (en.isDirectory) { const ents = await new Promise((r) => en.createReader().readEntries(r)); for (const x of ents) await walk(x); }
      };
      const items = [...(e.dataTransfer.items || [])].map((it) => it.webkitGetAsEntry?.()).filter(Boolean);
      if (items.length) { for (const it of items) await walk(it); add(files); } else add(e.dataTransfer.files);
    };
    $("#paste").onclick = () => {
      const m = openModal(`<div class="modal-in"><h2 id="modalTitle">Paste a .gno file</h2>
        <label class="field"><span>File name</span><input id="pName" value="realm.gno"></label>
        <label class="field"><span>Code</span><textarea id="pBody" rows="14" spellcheck="false" placeholder="package myrealm"></textarea></label>
        <div class="row" style="justify-content:flex-end"><button class="btn quiet" data-close>Cancel</button><button class="btn" id="pOk">Add file</button></div></div>`);
      $("#pOk").onclick = () => {
        let name = $("#pName").value.trim() || "realm.gno";
        if (!name.endsWith(".gno")) name += ".gno";
        s.files = s.files.filter((f) => f.name !== name).concat({ name, body: $("#pBody").value });
        m.close(); renderSourceBody(); sourceChanged();
      };
    };
    $$("[data-rm]", box).forEach((b) => (b.onclick = () => { s.files.splice(+b.dataset.rm, 1); renderSourceBody(); sourceChanged(); }));
    $("#pkgpath").oninput = (e) => (s.pkgpath = e.target.value);
  } else {
    // Demos deployed next to this network's board (same namespace), then well-known realms.
    const ns = S.net.board ? S.net.board.split("/")[2] : "";
    const demos = S.net.id !== "local" && ns && ns !== "assayer" ? ["slowboard", "leakyvault", "fastboard"].map((d) => `gno.land/r/${ns}/${d}`) : [];
    const samples = S.net.id === "local" ? ["gno.land/r/demo/slowboard", "gno.land/r/demo/leakyvault", "gno.land/r/assayer/board"]
      : S.net.id === "mainnet" ? [...demos, "gno.land/r/gnoland/blog", "gno.land/r/demo/profile"]
      : [...demos, "gno.land/r/gnoland/blog", "gno.land/r/gnoland/home"];
    box.innerHTML = `<label class="field"><span>Package path on ${esc(S.net.name)}</span><input id="path" placeholder="gno.land/r/gnoland/blog" value="${esc(s.path)}">
      <span class="hint">The code is read from the chain. Change the network at the top right.</span></label>
      <div class="suggest">${samples.map((p) => `<button data-p="${p}">${p}</button>`).join("")}</div>`;
    $("#path").oninput = (e) => { s.path = e.target.value; refreshRun(); };
    $$("[data-p]", box).forEach((b) => (b.onclick = () => { s.path = b.dataset.p; $("#path").value = s.path; refreshRun(); }));
  }
  renderGasBody();
}

// --- gas: a form over the bench config, JSON for experts

async function loadFuncs() {
  if (S.src.mode === "path" || !sourceReady()) { S.funcs = []; renderGasBody(); return; }
  const key = JSON.stringify(sourceReq());
  if (key === S.funcsKey) return;
  S.funcsKey = key;
  try {
    const r = await api("suggest", sourceReq());
    if (key !== S.funcsKey) return;
    S.funcs = r.funcs || [];
    const demo = S.src.mode === "demo" && S.demos.find((d) => d.name === S.src.demo);
    S.bench = demo?.bench ? JSON.parse(demo.bench) : r.bench ? JSON.parse(r.bench) : null;
  } catch (e) {
    S.funcs = []; S.bench = null;
    toast(e.message, 5000);
  }
  renderGasBody();
}

const argDefault = (t, setup) => (t === "string" ? (setup ? "item {i}" : "bench {n}") : t === "bool" ? "true" : t === "address" ? "g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5" : setup ? "{i}" : "{mid}");

function renderGasBody() {
  const box = $("#gasBody");
  if (!box) return;
  if (S.cfg.web && S.src.mode === "files") { box.innerHTML = `<p class="small">In the browser, Assayer runs the 21 rules on your files. Gas is measured with <code>gno test</code>, which needs the local app: <code>make serve</code> (see the README). The examples above include the gas measured when this site was built.</p>`; return; }
  if (!S.cfg.gno && !S.cfg.web) { box.innerHTML = `<p class="small">Gas measurement needs the <code>gno</code> 1.8 binary on the server's PATH.</p>`; return; }
  if (S.src.mode === "path") { box.innerHTML = `<p class="small">Deployed realms get the static audit. To measure gas, choose “Your files” and add the source.</p>`; return; }
  if (!sourceReady()) { box.innerHTML = `<p class="small">Choose the code first.</p>`; return; }
  const simple = S.funcs.filter((f) => f.params.every((p) => SIMPLE.has(p)));
  const setups = simple.filter((f) => f.crossing);
  if (S.cfg.web && S.src.mode === "demo") {
    // The hosted build cannot run gno: it shows the gas measured at build time.
    box.innerHTML = `<label class="switch"><input type="checkbox" id="measure" ${S.measure ? "checked" : ""}>
      <span><b>Include the gas measured for this example</b><br><span class="small">Measured with <code>gno test</code> at 10 to 400 items when this site was built, not now in your browser. The numbers are deterministic: <code>assayer audit</code> on your machine prints the same ones. To measure your own code or change the workload, run the local app (<a href="#/docs/cli">Docs</a>).</span></span></label>`;
    $("#measure").onchange = (e) => { S.measure = e.target.checked; };
    return;
  }
  box.innerHTML = `<label class="switch"><input type="checkbox" id="measure" ${S.measure ? "checked" : ""}>
      <span><b>Measure gas as the state grows</b><br><span class="small">Runs each function at several state sizes with <code>gno test</code> and forecasts when calls stop fitting in a block. Takes a few seconds.</span></span></label>
    <div id="benchForm" ${S.measure ? "" : "hidden"}></div>`;
  $("#measure").onchange = (e) => { S.measure = e.target.checked; $("#benchForm").hidden = !S.measure; };
  const form = $("#benchForm");
  if (!S.funcs.length) { form.innerHTML = `<p class="small" style="margin-top:12px">Reading the functions…</p>`; return; }
  if (!setups.length) { form.innerHTML = `<div class="msg note" style="margin-top:12px">No exported function that takes <code>cur realm</code> and simple arguments, so there is no way to grow the state. Gas will not be measured.</div>`; return; }
  const b = S.bench || { sizes: [10, 50, 100, 200, 400], setup: { func: setups[0].name, args: setups[0].params.map((t) => argDefault(t, true)) }, calls: [] };
  S.bench = b;
  const setupFn = setups.find((f) => f.name === b.setup.func) || setups[0];
  const call = (name) => b.calls.find((c) => c.func === name);
  const renderCall = b.calls.find((c) => c.render !== undefined);
  const argInputs = (fn, vals, attr) => fn.params.length ? `<div class="args">${fn.params.map((t, i) => `<input ${attr}="${i}" aria-label="${esc(fn.name)} argument ${i + 1} (${esc(t)})" placeholder="${esc(t)}" value="${esc(vals?.[i] ?? argDefault(t, false))}">`).join("")}</div>` : "";
  form.innerHTML = `<div class="bench">
    <label class="field"><span>Grow the state by calling</span>
      <select class="input" id="setupFn">${setups.map((f) => `<option ${f.name === setupFn.name ? "selected" : ""}>${esc(f.name)}</option>`).join("")}</select>
      ${setupFn.params.length ? `<div class="args wide">${setupFn.params.map((t, i) => `<input data-sarg="${i}" aria-label="${esc(setupFn.name)} argument ${i + 1} (${esc(t)})" placeholder="${esc(t)}" value="${esc(b.setup.args?.[i] ?? argDefault(t, true))}">`).join("")}</div>` : ""}
      <span class="hint">Called once per item. {i} is the item number.</span></label>
    <label class="field"><span>State sizes</span><input id="sizes" value="${esc((b.sizes || []).join(", "))}">
      <span class="hint">At least three, increasing. Each size is measured from a fresh state.</span></label>
    <div><div style="font-weight:600;font-size:14px;margin-bottom:4px">Measure these calls</div>
      ${simple.filter((f) => f.name !== "Render").map((f) => `<div class="fnrow" data-fn="${esc(f.name)}">
        <input type="checkbox" ${call(f.name) ? "checked" : ""} aria-label="Measure ${esc(f.name)}">
        <span class="sig">${esc(f.name)}(<em>${f.params.map(esc).join(", ")}</em>)<span class="tag">${f.crossing ? "transaction" : "query"}</span></span>
        ${argInputs(f, call(f.name)?.args, "data-arg")}</div>`).join("")}
      ${S.funcs.some((f) => f.name === "Render") ? `<div class="fnrow" data-fn="Render"><input type="checkbox" ${renderCall ? "checked" : ""} aria-label="Measure Render">
        <span class="sig">Render(<em>path</em>)<span class="tag">page</span></span><div class="args"><input data-rpath placeholder="path" value="${esc(renderCall?.render ?? "")}" aria-label="Render path"></div></div>` : ""}
      <p class="hint">{n} is the state size, {mid} is n/2, {last} is n−1.</p></div>
    <details class="adv"><summary>Edit as JSON</summary><textarea id="benchJson" rows="12" spellcheck="false">${esc(JSON.stringify(b, null, 2))}</textarea>
      <p class="hint" id="jsonState">Changes apply when you leave the box.</p></details></div>`;
  const sync = () => {
    const fn = setups.find((f) => f.name === $("#setupFn").value);
    const next = {
      ...b,
      sizes: $("#sizes").value.split(/[,\s]+/).filter(Boolean).map(Number),
      setup: { ...b.setup, func: fn.name, args: $$("[data-sarg]", form).map((i) => i.value) },
      calls: [],
    };
    for (const row of $$(".fnrow[data-fn]", form)) {
      if (!$("input[type=checkbox]", row).checked) continue;
      if (row.dataset.fn === "Render") next.calls.push({ render: $("[data-rpath]", row).value });
      else {
        const f = S.funcs.find((x) => x.name === row.dataset.fn);
        next.calls.push({ func: f.name, args: $$("[data-arg]", row).map((i) => i.value), ...(f.crossing ? {} : { query: true }) });
      }
    }
    S.bench = next;
    $("#benchJson").value = JSON.stringify(next, null, 2);
  };
  $("#setupFn").onchange = () => {
    const fn = setups.find((f) => f.name === $("#setupFn").value);
    S.bench = { ...b, setup: { func: fn.name, args: fn.params.map((t) => argDefault(t, true)) } };
    renderGasBody();
  };
  form.addEventListener("input", (e) => { if (e.target.id !== "benchJson") sync(); });
  form.addEventListener("change", (e) => { if (e.target.type === "checkbox") sync(); });
  $("#benchJson").onchange = (e) => {
    try { S.bench = JSON.parse(e.target.value); renderGasBody(); $("#benchForm details").open = true; }
    catch (err) { $("#jsonState").textContent = "Not valid JSON: " + err.message; }
  };
}

async function runAudit() {
  const box = $("#runState");
  if (S.funcsLoad) await S.funcsLoad; // the bench config may still be loading
  const gas = S.measure && gasPossible() && S.bench && S.bench.calls?.length;
  const steps = ["Reading the source", "Checking 21 rules", ...(gas ? (S.cfg.web ? ["Loading the gas measured when this site was built"] : ["Measuring gas at each state size", "Fitting the cost curves"]) : []), "Scoring"];
  box.innerHTML = `<div class="progress" aria-live="polite">${steps.map((t, i) => `<div class="pstep ${i === 0 ? "on" : ""}"><span class="spin"></span>${t}</div>`).join("")}</div>`;
  $("#run").disabled = true;
  let k = 0;
  const tick = setInterval(() => {
    const els = $$(".pstep", box);
    if (k < els.length - 1) { els[k].classList.remove("on"); els[k].classList.add("done"); els[++k].classList.add("on"); }
  }, gas ? 1300 : 300);
  try {
    const r = await api("audit", { ...sourceReq(), bench: gas ? JSON.stringify(S.bench) : "", gas: gas ? "offline" : "none" });
    clearInterval(tick);
    S.current = { id: r.id, report: r.report, files: r.files || [], markdown: r.markdown, took: r.took, gasAsked: !!gas };
    store.set("current", S.current);
    pushHistory(r.report);
    location.hash = "#/report";
  } catch (e) {
    clearInterval(tick);
    box.innerHTML = `<div class="msg err" style="margin-top:14px">${esc(e.message)}</div>`;
    $("#run").disabled = false;
  }
}

function pushHistory(rep) {
  const label = `${rep.pkgpath.split("/").pop()}, ${rep.scores.overall}/100, ${new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}`;
  S.history.unshift({ key: "local:" + Date.now(), label, report: rep, at: Date.now() });
  S.history = S.history.slice(0, 10);
  store.set("history", S.history);
}

// ---------------------------------------------------------------- report

function reportHeader(r, { facts, actions, animate, sub, deployed, kicker }) {
  const c = counts(r.findings);
  return `${pageHero(kicker || "REPORT", verdictText(r.scores.overall, deployed), countsLine(c), hallmarks(r.scores, animate), sub)}
    <div class="sheet facts-sheet"><div class="sheet-in"><dl class="facts">${facts.map(([k, v]) => `<div><dt>${k}</dt><dd>${v}</dd></div>`).join("")}</dl>
    ${actions ? `<div class="actions">${actions}</div>` : ""}</div></div>`;
}

function renderReport(tab) {
  const cur = S.current;
  if (!cur) {
    view.innerHTML = `<div class="page">${pageHero("REPORT", "No report<br>yet", "Run an audit and its stamped result shows up here: scores, findings on their lines, and the measured gas.")}
      <div class="sheet empty" style="margin-top:32px"><p>Nothing audited in this browser yet.</p><a class="btn" href="#/audit">Start an audit</a></div></div>`;
    return;
  }
  const r = cur.report;
  tab ||= (r.funcs || []).some((f) => !f.error) ? "gas" : "findings"; // measured gas is the primary result
  const gasFailed = (r.notes || []).find((n) => n.startsWith("gas measurement failed"));
  const forecasts = (r.funcs || []).filter((f) => !f.error && f.breaksAtN > 0).sort((a, b) => a.breaksAtN - b.breaksAtN);
  const facts = [
    ["Package", `<code>${esc(r.pkgpath || r.target)}</code>`],
    ["Source sha256", `<code title="${esc(r.sourceHash)}">${esc(r.sourceHash.slice(0, 16))}…</code>`],
    ["Files", esc((r.files || []).join(", "))],
    ["Gas", r.gas
      ? ((r.notes || []).some((n) => n.includes("when this site was built")) ? `measured with gno test when this site was built, up to ${Math.max(...r.gas.sizes)} items` : `measured offline up to ${Math.max(...r.gas.sizes)} items`)
      : (S.cfg.web ? "not measured: the browser runs the rules only" : "not measured")],
  ];
  view.innerHTML = `<div class="page">
    ${reportHeader(r, { facts, kicker: `AUDIT REPORT · ${esc(shortName(r.pkgpath || r.target)).toUpperCase()}`, deployed: !!r.remote, animate: !renderReport.seen?.has(cur.id), actions: `${splitBtn("Publish to board", 'id="pubBtn"')}
      <button class="btn line" id="reviewBtn">AI review</button><button class="btn quiet" id="cmpBtn">Compare with another audit</button>
      <span class="spacer"></span><button class="btn quiet sm" id="dlJson">Download JSON</button><button class="btn quiet sm" id="dlMd">Download Markdown</button>` })}
    ${gasFailed ? `<div class="msg warn" style="margin-top:16px"><b>Gas was not measured.</b> ${esc(gasFailed.replace(/^gas measurement failed:\s*/, ""))}
      <button class="link" id="fixBench">Edit the gas settings</button></div>` : ""}
    ${forecasts.length ? `<div class="sheet" style="margin-top:16px"><div class="sheet-in"><div class="card-head flat"><h3>When calls stop fitting in a block</h3><span class="sp-label accent">FORECAST · EXTRAPOLATED</span></div>
      <div class="forecasts" style="margin-top:10px">${forecasts.map((f) => `<div class="fc ${f.breaksAtN <= f.projectTo ? "risk" : "far"}">
        <div class="n">~${group(f.breaksAtN)}</div><div><b>${esc(f.name)}</b> would no longer ${f.crossing ? "be callable" : "answer a query"} after about ${group(f.breaksAtN)} items.
        <span class="small">Estimated: measured up to ${group(f.maxN)} items, then extrapolated with the fitted curve; it depends on the workload (seed data, arguments) and the ${human(f.maxTxGas)} gas limit.</span>
        It is ${esc(cls(f.class))}: ${human(f.gasPerItem)} more gas for each item, against a limit of ${human(f.maxTxGas)}.
        ${f.breaksAtN <= f.projectTo ? `<b>That is within the ${group(f.projectTo)} items you plan for.</b>` : `<span class="small">Beyond the ${group(f.projectTo)} items you plan for.</span>`}</div></div>`).join("")}</div></div></div>` : ""}
    <div class="tabs" role="tablist" aria-label="Report sections">
      ${[["gas", "Measured gas", (r.funcs || []).length || ""], ["findings", "Advisory findings", r.findings?.length ?? 0], ["source", "Source", ""], ["score", "How it is scored", ""], ["repro", "Reproduce", ""], ["review", "AI review", ""]]
        .map(([k, l, n]) => `<button role="tab" data-tab="${k}" aria-selected="${tab === k}">${l}${n !== "" ? `<span class="c">${n}</span>` : ""}</button>`).join("")}
    </div><div class="panel" id="tabBody" role="tabpanel"></div></div>`;
  (renderReport.seen ||= new Set()).add(cur.id);
  $$("[data-tab]").forEach((b) => (b.onclick = () => renderReport(b.dataset.tab)));
  $("#dlJson").onclick = () => download("report.json", JSON.stringify(r, null, 2), "application/json");
  $("#dlMd").onclick = () => download("report.md", cur.markdown || "", "text/markdown");
  $("#pubBtn").onclick = () => publishDialog(r);
  $("#reviewBtn").onclick = () => renderReport("review");
  $("#cmpBtn").onclick = () => { S.diffPick = { before: null, after: "current" }; location.hash = "#/diff"; };
  $("#fixBench")?.addEventListener("click", () => (location.hash = "#/audit"));
  ({ findings: tabFindings, gas: tabGas, source: tabSource, score: tabScore, repro: tabRepro, review: tabReview })[tab]($("#tabBody"), cur);
}

function tabFindings(body, cur, filter = "") {
  const all = sortFindings(cur.report.findings ?? []);
  const c = counts(all);
  const fs = all.filter((f) => !filter || f.severity === filter || f.category === filter);
  const measured = (cur.report.funcs || []).some((f) => !f.error);
  body.innerHTML = `<p class="advisory-note">These findings are <b>advisory</b>. Static rules read the code and can be wrong, so each one shows how often its rule was right on held-out realms by other builders (<a href="#/docs/accuracy">how accurate it is</a>).
      ${measured ? "The measured gas is the authoritative result." : "Measure gas for the authoritative result."}</p>
    <div class="filters" role="group" aria-label="Filter findings">
      <button aria-pressed="${!filter}" data-f="">All ${all.length}</button>
      ${SEV.filter((s) => c[s]).map((s) => `<button aria-pressed="${filter === s}" data-f="${s}">${s[0].toUpperCase() + s.slice(1)} ${c[s]}</button>`).join("")}
      ${CATS.filter((k) => all.some((f) => f.category === k)).map((k) => `<button aria-pressed="${filter === k}" data-f="${k}">${CAT[k][0]}</button>`).join("")}</div>
    ${fs.length ? `<div class="sheet"><ul class="ledger">${fs.map((f) => entry(f, cur.files, true)).join("")}</ul></div>`
      : `<div class="sheet empty"><h2>No findings</h2>${filter ? "<p>No findings match this filter.</p>" : ""}</div>`}`;
  $$("[data-f]", body).forEach((b) => (b.onclick = () => tabFindings(body, cur, b.dataset.f)));
  $$("[data-goto]", body).forEach((b) => (b.onclick = () => { const [file, line] = b.dataset.goto.split(":"); renderReport("source"); showSource($("#tabBody"), cur, file, +line); }));
  wireEntries(body);
}

function tabGas(body, cur) {
  const fns = cur.report.funcs || [];
  if (!fns.length) {
    body.innerHTML = `<div class="sheet empty"><h2>Gas was not measured</h2><p>Turn on “Measure gas as the state grows” on the Audit page and run it again.</p>
      <a class="btn line" href="#/audit">Back to the audit</a></div>`;
    return;
  }
  const g = cur.report.gas || {};
  body.innerHTML = `<div class="sheet"><div class="sheet-in"><div class="card-head flat"><h3>Measured gas</h3><span class="sp-label accent">AUTHORITATIVE · MEASURED, NOT INFERRED</span></div>
    <p class="small" style="margin:6px 0 0">Each function ran at growing state sizes with <code>gno test</code>. A re-run with the same gno version, engine and workload gives the same gas to the unit.</p></div>
    <div class="scroll"><table class="tbl"><thead><tr><th>Function</th><th>Kind</th><th>Grows as</th>
    <th class="num">Gas at ${Math.max(...(g.sizes || [0]))} items</th><th class="num">Per extra item</th><th class="num">Storage per call</th><th class="num">Fee</th><th class="num">Stops fitting after</th></tr></thead><tbody>
    ${fns.map((f) => f.error ? `<tr><td class="code-font">${esc(f.name)}</td><td>${f.crossing ? "transaction" : "query"}</td><td colspan="6" class="small">Not measured: ${esc(f.error)}</td></tr>`
      : `<tr><td class="code-font">${esc(f.name)}</td><td>${f.crossing ? "transaction" : "query"}</td><td><span class="cls ${clsTone(f.class)}">${esc(cls(f.class))}</span></td>
      <td class="num">${human(f.gasAtMaxN)}</td><td class="num">${human(f.gasPerItem)}</td><td class="num">${f.storageBytes >= 0 ? "+" : ""}${group(f.storageBytes)} B</td>
      <td class="num">${gnot(f.feeUgnot)}</td><td class="num">${f.breaksAtN ? group(f.breaksAtN) + " items" : "never"}</td></tr>`).join("")}
    </tbody></table></div>
    <div class="charts">${fns.filter((f) => !f.error).map(gasChart).join("")}</div>
    <p class="small sheet-in">Measured offline with generated filetests at ${esc((g.sizes || []).join(", "))} items. Fees use ${g.ugnotPerGas} ugnot per gas plus ${g.storagePrice} ugnot per stored byte;
    the limit is ${human(g.maxTxGas || 0)} gas per block. On a real node the numbers run higher (transaction overhead), the curve shape stays.</p></div>`;
}

function tabSource(body, cur) { showSource(body, cur, (cur.files[0] || {}).name, 0); }

// The bench file to re-run a report: the published workload plus the package path.
function benchJSON(pkgpath, workload) {
  if (!workload) return "";
  const w = typeof workload === "string" ? JSON.parse(workload) : workload;
  return JSON.stringify({ pkgpath, ...w }, null, 2) + "\n";
}

const TOLERANCE = `Gas from <code>gno test</code> is deterministic: the same gno version, engine and workload give the same gas to the unit,
  so two runs are compared with zero tolerance (<code>assayer verify</code> checks the exact bytes). With another gno version or engine the numbers can move;
  compare the class instead. Forecasts are fitted on the sizes above; <code>assayer gas -config bench.json -check 800,1200</code> measures beyond them and prints the forecast error.`;

function envFacts(e, g) {
  return [
    ["Assayer", esc(e.assayer || "?")],
    ["Engine", `<code title="sha256 of the rule, scoring and measurement code">${esc(e.engine || "?")}</code>`],
    ["gno", g ? esc(e.gno || "unknown") : "not used (static only)"],
    ["Commit", e.commit ? `<code>${esc(e.commit)}</code>` : "unknown"],
    ["Mode", g ? `${esc(g.mode)} · gno test` : "static only"],
    ["State sizes", g ? esc((g.sizes || []).join(", ")) : "—"],
  ].map(([k, v]) => `<div><dt>${k}</dt><dd>${v}</dd></div>`).join("");
}

function rawGasTable(fns) {
  const rows = fns.filter((f) => !f.error && f.points?.length);
  if (!rows.length) return "";
  return `<div class="scroll"><table class="tbl"><thead><tr><th>Function</th><th class="num">State size n</th><th class="num">Gas</th><th class="num">Storage Δ</th></tr></thead><tbody>
    ${rows.map((f) => f.points.map((p, i) => `<tr><td class="code-font">${i ? "" : esc(f.name)}</td><td class="num">${group(p.n)}</td><td class="num">${group(p.gas)}</td>
      <td class="num">${p.storage >= 0 ? "+" : ""}${group(p.storage)} B</td></tr>`).join("")).join("")}</tbody></table></div>`;
}

function tabRepro(body, cur) {
  const r = cur.report, e = r.env || {}, g = r.gas;
  const target = r.remote ? r.pkgpath : "<your package dir>";
  const cmd = g ? `assayer audit ${target} -gas offline -config bench.json` : `assayer audit ${target}`;
  body.innerHTML = `<div class="sheet"><div class="sheet-in">
      <div class="card-head flat"><h3>Run it again, get the same numbers</h3><span class="sp-label accent">REPRODUCE</span></div>
      <dl class="facts env-facts">${envFacts(e, g)}</dl>
      <pre class="cmd"><code>${esc(cmd)}</code></pre>
      <div class="actions">${r.workload ? `<button class="btn" id="dlBench">Download bench.json</button>` : ""}<button class="btn line" id="copyRun">Copy command</button></div>
      <p class="small" style="margin-top:14px">${TOLERANCE}</p></div>
    ${g ? `<div class="sheet-in" style="border-top:1px solid var(--rule)"><div class="card-head flat"><h3>Raw gas at each state size</h3><span class="sp-label">WHAT THE CURVES ARE FITTED ON</span></div></div>${rawGasTable(r.funcs || [])}` : ""}</div>`;
  $("#dlBench", body)?.addEventListener("click", () => download("bench.json", benchJSON(r.pkgpath, r.workload), "application/json"));
  $("#copyRun", body).onclick = () => navigator.clipboard.writeText(cmd).then(() => toast("Command copied"));
}

function showSource(body, cur, file, line) {
  if (!cur.files.length) { body.innerHTML = `<div class="sheet empty"><p>The source is not available for this report.</p></div>`; return; }
  const findings = cur.report.findings ?? [];
  const byLine = {};
  for (const f of findings) if (f.file === file && f.code) (byLine[f.line] ||= []).push(f);
  const nFor = (n) => findings.filter((f) => f.file === n && f.code).length;
  const src = cur.files.find((f) => f.name === file) || cur.files[0];
  body.innerHTML = `<div class="src"><div class="src-files">${cur.files.map((f) => `<button data-file="${esc(f.name)}" aria-pressed="${f.name === src.name}">
      <span>${esc(f.name)}</span>${nFor(f.name) ? `<span>${nFor(f.name)}</span>` : ""}</button>`).join("")}</div>
    <div class="code">${src.body.split("\n").map((l, i) => {
      const hits = byLine[i + 1];
      const worst = hits ? hits.slice().sort((a, b) => sevRank(a.severity) - sevRank(b.severity))[0].severity : "";
      return `<div class="ln ${hits ? "mark-" + worst : ""}" id="L${i + 1}"><span>${i + 1}</span><span>${esc(l)}${hits ? `<span class="tag2">${hits.map((h) => esc(h.rule)).join(", ")}</span>` : ""}</span></div>`;
    }).join("")}</div></div>`;
  $$("[data-file]", body).forEach((b) => (b.onclick = () => showSource(body, cur, b.dataset.file, 0)));
  if (line) { const el = $("#L" + line, body); if (el) { el.scrollIntoView({ block: "center" }); el.classList.add("flash"); } }
}

function tabScore(body, cur) {
  const ds = cur.report.deductions || [];
  body.innerHTML = `<div class="sheet"><div class="scroll"><table class="tbl"><thead><tr><th>Category</th><th class="num">Points</th><th>Why</th></tr></thead><tbody>
    ${ds.map((d) => `<tr><td>${esc(CAT[d.category]?.[0] || d.category)}</td><td class="num">−${d.points}</td><td>${esc(d.reason)}</td></tr>`).join("") || `<tr><td colspan="3">No deductions.</td></tr>`}
    </tbody></table></div>
    <div class="sheet-in md" style="border-top:1px solid var(--rule)"><p>Each category starts at 100. A finding costs 25 (critical), 15 (high), 8 (medium) or 3 (low) points.
    Measured cost adds: a transaction that grows O(n) costs 15, O(n log n) 20, O(n²) 35; a query or page 8 (O(n)) or 20 (O(n²)); a forecast past the block limit
    within your planned size 20; storage per call that grows with the state 15.</p>
    <p>Overall = 35% Security + 25% State + 25% Cost + 15% Quality, and at most 49 when any finding is critical. The AI review never changes these numbers.</p></div></div>`;
}

async function tabReview(body, cur) {
  if (cur.review) { body.innerHTML = reviewHTML(cur.review); return; }
  body.innerHTML = `<div class="sheet sheet-in"><div class="row"><span class="spin"></span>${S.cfg.ai ? `Asking ${esc(S.cfg.ai)} for a review. This can take a minute.` : "Loading the rule explanations…"}</div></div>`;
  try {
    cur.review = await api("review", { id: cur.id });
    store.set("current", cur);
    body.innerHTML = reviewHTML(cur.review);
  } catch (e) {
    body.innerHTML = `<div class="msg err">${esc(e.message.includes("expired") ? "This report is older than the server's memory. Run the audit again to get an AI review." : e.message)}</div>`;
  }
}

function reviewHTML(rv) {
  return `<div class="sheet sheet-in">${rv.ai ? `<span class="ai-badge">AI-generated by ${esc(rv.review?.model || "")}</span>`
    : `<div class="msg note">The server has no ANTHROPIC_API_KEY or GROQ_API_KEY, so this shows the rule explanations instead of an AI review.</div>`}
    <div style="margin-top:14px">${md(rv.markdown)}</div></div>`;
}

// ---------------------------------------------------------------- publish

async function publishDialog(rep) {
  const net = S.net;
  let call;
  try { call = await api("submit-args", { report: rep, network: net.id }); } catch (e) {
    openModal(`<div class="modal-in"><h2 id="modalTitle">This network has no board yet</h2>
      <p class="muted">${net.id === "mainnet" ? "Mainnet is audit-only here. Start the server with <code>-mainnet-board</code> once a board is deployed there."
        : `Deploy the board under your address with <code>scripts/deploy-onyx.sh</code>, then start the server with <code>-testnet-board gno.land/r/&lt;your-address&gt;/board</code>.`}</p>
      <p class="small">${esc(e.message)}</p><div class="row" style="justify-content:flex-end"><button class="btn quiet" data-close>Close</button></div></div>`);
    return;
  }
  const [, , , scores, funcs, findings] = call.args;
  const m = openModal(`<div class="modal-in"><h2 id="modalTitle">Publish to the board</h2>
    <p class="muted">Stores this report on <b>${esc(net.name)}</b> in <code>${esc(call.pkg_path)}</code>. Every version stays on chain; each wallet can publish a given source once.</p>
    <dl class="facts"><div><dt>Scores</dt><dd>${esc(scores.split(",").join(" · "))}</dd></div><div><dt>Functions</dt><dd>${funcs ? funcs.split(";").length : 0}</dd></div>
      <div><dt>Findings</dt><dd>${findings ? findings.split(";").length : 0}</dd></div><div><dt>Cost</dt><dd>about 3 GNOT</dd></div></dl>
    ${call.warning ? `<div class="msg warn">${esc(call.warning)}</div>` : ""}
    <div class="opt"><b>With Adena</b><p class="small">Your wallet signs and sends the transaction.</p>
      <div><button class="btn" id="viaAdena">${S.account ? "Publish from " + esc(short(S.account.address, 8)) : "Connect wallet and publish"}</button></div></div>
    ${S.cfg.devKey && net.id === "local" ? `<div class="opt"><b>With the local test key</b><p class="small">gnodev's public test1 key, held by your Assayer server. Local network only.</p>
      <div><button class="btn line" id="viaDev">Publish with test1</button></div></div>` : ""}
    <details class="adv"><summary>Publish from the command line</summary><div class="copy" style="margin-top:8px"><pre>${esc(call.gnokey)}</pre><button class="btn quiet sm" id="copyCmd">Copy</button></div></details>
    <div id="pubState" aria-live="polite"></div>
    <div class="row" style="justify-content:flex-end"><button class="btn quiet" data-close>Close</button></div></div>`);
  const state = $("#pubState", m);
  const showResult = ({ id, height, hash }, confirmed) => {
    const reportID = /^[1-9]\d*$/.test(id) ? id : null;
    const title = confirmed ? "Published to the board." : "Transaction submitted.";
    const detail = confirmed ? (height ? `Block ${esc(height)}. ` : "") : "Check the board once the transaction is confirmed. ";
    state.innerHTML = `<div class="msg ${confirmed ? "ok" : "note"}"><b>${title}</b> ${detail}
      ${reportID ? `<a href="#/board/report/${esc(reportID)}">Open report ${esc(reportID)}</a>` : `<a href="#/board">Open the board</a>`}
      ${reportID && net.gnoweb ? ` or <a href="${esc(gnowebLink(`:report/${reportID}`, net))}" target="_blank" rel="noopener">view it on gnoweb</a>.` : ""}
      ${!confirmed && hash ? `<div class="small" style="overflow-wrap:anywhere">Transaction <code>${esc(hash)}</code></div>` : ""}</div>`;
    $$("a[href^='#']", state).forEach((a) => a.addEventListener("click", () => m.close()));
  };
  $("#copyCmd", m).onclick = () => navigator.clipboard.writeText(call.gnokey).then(() => toast("Command copied"));
  $("#viaAdena", m).onclick = async (e) => {
    e.target.disabled = true;
    state.innerHTML = `<div class="row"><span class="spin"></span>Waiting for Adena…</div>`;
    try {
      if (!adena()) { m.close(); openModal(installAdena()); return; }
      if (!S.account) await connectWallet();
      await ensureNetwork(net);
      let bal = null;
      for (let i = 0; i < 2 && bal === null; i++) {
        try { bal = await balance(net, S.account.address); } catch { await new Promise((r) => setTimeout(r, 600)); }
      }
      if (bal !== null && bal < NEEDED) {
        state.innerHTML = `<div class="msg warn">This wallet holds ${gnot(bal)} on ${esc(net.name)}. Publishing needs about ${gnot(NEEDED)}.
          <div style="margin-top:10px">${fundingHTML(net)}</div></div>`;
        wireFunding(state, () => { state.innerHTML = `<div class="msg ok">Funded. Press “Publish” again.</div>`; });
        e.target.disabled = false;
        return;
      }
      state.innerHTML = `<div class="row"><span class="spin"></span>Approve the transaction in Adena.</div>`;
      const res = await adenaCall("DoContract", {
        messages: [{ type: "/vm.m_call", value: { caller: S.account.address, send: "", pkg_path: call.pkg_path, func: call.func, args: call.args } }],
        memo: "assayer",
      });
      if (res.status !== "success") throw new Error(res.message || res.type || "The transaction failed.");
      showResult({ hash: res.data?.hash }, false);
    } catch (err) {
      state.innerHTML = `<div class="msg err">${esc(err.message)}</div>`;
      e.target.disabled = false;
    }
  };
  $("#viaDev", m)?.addEventListener("click", async (e) => {
    e.target.disabled = true;
    state.innerHTML = `<div class="row"><span class="spin"></span>Publishing with test1…</div>`;
    try { showResult(await api("submit-dev", { report: rep, network: net.id }), true); } catch (err) {
      state.innerHTML = `<div class="msg err">${esc(err.message)}</div>`;
      e.target.disabled = false;
    }
  });
}

// ---------------------------------------------------------------- board

function boardDown(err) {
  // The node answers InvalidPkgPath when no package lives at the board's path.
  if (/InvalidPkgPath|InvalidPackage/.test(err.message)) {
    const other = S.cfg.networks.find((n) => n.id !== S.net.id && n.board && n.id !== "local");
    return `<div class="sheet empty"><h2>No board on ${esc(S.net.name)} yet</h2>
      <p>${S.net.id === "mainnet"
        ? `Mainnet reviews every new package before it can be called. The board at <code>${esc(S.net.board)}</code> answers once its review enables it: <a href="https://gpas.gno.land/?path=${esc(S.net.board)}" target="_blank" rel="noopener">review status ↗</a>.`
        : `Nothing is deployed at <code>${esc(S.net.board)}</code> on ${esc(S.net.chainId)}.`}</p>
      ${other ? `<p><a class="btn line" href="#/board?net=${esc(other.id)}">Open the board on ${esc(other.name)}</a></p>` : ""}</div>`;
  }
  return `<div class="sheet empty"><h2>The board can't be read</h2><p>${esc(err.message)}</p>
    <p class="small">${S.net.id === "local" ? "Start gnodev with the board: <code>make chain</code>."
      : S.net.id === "mainnet" ? "Mainnet is audit-only until a board is deployed there."
      : "Deploy a board with <code>scripts/deploy-onyx.sh</code> and start the server with <code>-testnet-board</code>."}</p></div>`;
}

// boardSwitch picks between the open-results board and the sealed one, on
// networks that have both.
function boardSwitch() {
  if (!S.net.sealedBoard) return "";
  const opt = (sealed, label, note) => `<a class="board-opt${!!S.sealed === sealed ? " on" : ""}" href="#/board?board=${sealed ? "sealed" : "open"}"
    ${!!S.sealed === sealed ? 'aria-current="page"' : ""}><b>${label}</b><span>${note}</span></a>`;
  return `<nav class="board-switch" aria-label="Which board">${opt(false, "Open results", "Result public on submit. Attestations show agreement only.")}
    ${opt(true, "Sealed results", "Result hidden while other wallets attest blind, then revealed.")}</nav>`;
}

// sealedState describes a commit-reveal report that is not revealed yet.
const SEALED_STATE = {
  open: ["Sealed", "open for attestations until block"],
  reveal: ["Waiting for the reveal", "the submitter must reveal by block"],
  unrevealed: ["Never revealed", "not revealed by block"],
};
const isSealedReport = (r) => r.state && r.state !== "revealed";
const sealedLine = (r) => { const [t, why] = SEALED_STATE[r.state] || ["", ""]; return `${t}: ${why} ${group(r.state === "open" ? r.openUntil : r.revealBy)}`; };

async function renderBoard(page = 1) {
  view.innerHTML = `<div class="page">${pageHero(`ON CHAIN · ${esc(S.net.name).toUpperCase()} · LIVE`, "Audits<br>on the record",
    `Every audit published on ${esc(S.net.name)}, newest first. A new audit of a package adds a version; nothing is overwritten.`, "", netBadge())}
    ${boardSwitch()}
    <div id="boardBody" class="after-hero"><div class="row"><span class="spin"></span>Reading the board…</div></div></div>`;
  const box = $("#boardBody"), seq = S.routeSeq;
  try {
    const [stats, list] = await Promise.all([boardAPI("stats"), boardAPI(`reports?page=${page}&size=12`)]);
    if (stale(seq)) return;
    const pages = Math.max(1, Math.ceil(list.total / list.limit));
    const scoreCells = (sc) => CATS.map((k) => `<div><dt class="sp-label">${CAT[k][1]}</dt><dd style="color:${band(sc[k])}">${sc[k]}</dd></div>`).join("");
    box.innerHTML = `${statStrip([["Reports", stats.reports], ["Packages", stats.packages], ["Network", esc(S.net.chainId)],
        ["Board realm", S.net.gnoweb ? `<a href="${esc(gnowebLink(""))}" target="_blank" rel="noopener">${esc(curBoard().split("/").slice(-2).join("/"))} ↗</a>` : esc(curBoard().split("/").slice(-2).join("/"))]])}
      ${list.items.length ? `<div class="cards-grid">${list.items.map((r) => isSealedReport(r) ? `<a class="sheet sp-rule report-card sealed" href="#/board/report/${r.id}">
          <div class="rc-top"><span class="sp-label">#${String(r.id).padStart(3, "0")}</span><span class="sp-label rc-status"><i></i>VERSION ${r.version}</span></div>
          <div class="rc-id"><div class="rc-names"><p class="rc-name">${esc(shortName(r.pkgpath))}</p><p class="rc-path">${esc(r.pkgpath)}</p></div></div>
          <p class="rc-verdict">${esc(sealedLine(r))}.</p>
          <p class="rc-who">Reported by <code>${esc(short(r.submitter, 8))}</code> · ${r.sealed} sealed attestation${r.sealed === 1 ? "" : "s"}</p></a>`
        : `<a class="sheet sp-rule report-card" href="#/board/report/${r.id}">
          <div class="rc-top"><span class="sp-label">#${String(r.id).padStart(3, "0")}</span><span class="sp-label rc-status"><i></i>VERSION ${r.version}</span></div>
          <div class="rc-id">${miniMark(r.scores.overall)}<div class="rc-names"><p class="rc-name">${esc(shortName(r.pkgpath))}</p><p class="rc-path">${esc(r.pkgpath)}</p></div></div>
          <p class="rc-verdict">${verdictText(r.scores.overall)}. ${SEV.some((s) => r.counts[s]) ? esc(countsText(r.counts)) + "." : "No findings."}</p>
          <p class="rc-slow">Slowest call: ${esc(cls(r.worst))}</p>
          <p class="rc-who">Reported by <code>${esc(short(r.submitter, 8))}</code> · ${r.confirmations ? `<span class="ok">attested by ${r.confirmations} other wallet${r.confirmations > 1 ? "s" : ""}</span>` : "no attestations yet"}</p>
          <dl class="rc-scores">${scoreCells(r.scores)}</dl></a>`).join("")}</div>
        ${pages > 1 ? `<div class="pager"><button class="btn quiet sm" id="prev" ${page <= 1 ? "disabled" : ""}>Newer</button><span class="sp-label">Page ${page} of ${pages}</span>
          <button class="btn quiet sm" id="next" ${page >= pages ? "disabled" : ""}>Older</button></div>` : ""}`
      : `<div class="sheet empty"><p>No audits published yet. Run an audit, then use “Publish to board” on the report.</p><a class="btn" href="#/audit">Start an audit</a></div>`}`;
    $("#prev")?.addEventListener("click", () => renderBoard(page - 1));
    $("#next")?.addEventListener("click", () => renderBoard(page + 1));
  } catch (e) { box.innerHTML = boardDown(e); }
}

function fromBoard(b) {
  return {
    pkgpath: b.pkgpath, target: b.pkgpath, sourceHash: b.sourceHash, tool: b.tool, scores: b.scores, funcs: b.funcs || [],
    findings: (b.findings || []).map((f) => ({ ...f, category: (S.rules[f.rule] || {}).Category || "quality" })),
  };
}

async function renderBoardReport(id) {
  view.innerHTML = `<div class="page"><div class="row"><span class="spin"></span>Loading report ${esc(id)}…</div></div>`;
  const seq = S.routeSeq;
  let b;
  try { b = await boardAPI("report/" + id); } catch (e) { if (!stale(seq)) view.innerHTML = `<div class="page">${boardDown(e)}</div>`; return; }
  if (stale(seq)) return;
  if (isSealedReport(b)) { renderSealedReport(b); return; }
  const rep = fromBoard(b);
  let files = [], deployed = "absent";
  try {
    const src = await api(`source?path=${encodeURIComponent(b.pkgpath)}&remote=${encodeURIComponent(S.net.rpc)}`);
    if (stale(seq)) return;
    deployed = src.sourceHash === b.sourceHash ? "match" : "differs";
    if (deployed === "match") files = src.files;
  } catch { /* not deployed on this network */ }
  const srcState = { match: `<span class="ok">Source matches the deployed code</span>`, differs: `<span class="warn-t">Differs from the deployed code</span> (audited before deploy, or another version)`,
    absent: "Not deployed on this network" }[deployed];
  const facts = [
    ["Package", `<a href="#/board/pkg/${esc(b.pkgpath)}"><code>${esc(b.pkgpath)}</code></a>, version ${b.version}`],
    ["Source", `${srcState}<br><code title="${esc(b.sourceHash)}">sha256 ${esc(b.sourceHash.slice(0, 16))}…</code>`],
    ["Results published by", `wallet <code title="${esc(b.submitter)}">${esc(short(b.submitter, 8))}</code>, ${b.height ? "block " + group(b.height) : "local chain"}`],
    ["Attestations", b.state ? `${b.confirmations ? `<span class="ok">Attested</span> by ${b.confirmations} other wallet${b.confirmations > 1 ? "s" : ""} that committed to this result before it was revealed.` : "No other wallet attested it before the reveal."}${b.sealed ? ` ${b.sealed} sealed attestation${b.sealed > 1 ? "s" : ""} not opened yet.` : ""} <span class="small">${SEALED_NOTE}</span>`
      : `${b.confirmations ? `<span class="ok">Attested</span> by ${b.confirmations} other wallet${b.confirmations > 1 ? "s" : ""} with the same result hash.` : "No other wallet has attested it yet."} <span class="small">${ATTEST_NOTE}</span>`],
    ["Tool", esc(b.tool)],
  ];
  view.innerHTML = `<div class="page">
    ${reportHeader(rep, { facts, deployed: files.length > 0, animate: true, kicker: `BOARD REPORT ${b.id} · ${esc(shortName(b.pkgpath)).toUpperCase()} · VERSION ${b.version}`, sub: `<a href="#/board">Board</a> / report ${b.id} ${netBadge()}`,
      actions: `<a class="btn line" href="#/board/pkg/${esc(b.pkgpath)}">All versions</a><button class="btn quiet" id="toDiff">Compare</button>
        ${S.net.gnoweb ? `<a class="btn quiet" href="${esc(gnowebLink(`:report/${b.id}`))}" target="_blank" rel="noopener">View on gnoweb</a>` : ""}` })}
    ${b.funcs.length ? `${sectionHead("Measured gas", "AUTHORITATIVE · GAS AT THE LARGEST SIZE")}<div class="sheet"><div class="scroll"><table class="tbl"><thead><tr><th>Function</th><th>Grows as</th>
      <th class="num">Gas at n</th><th class="num">Per extra item</th><th class="num">Storage per call</th></tr></thead><tbody>
      ${b.funcs.map((f) => `<tr><td class="code-font">${esc(f.name)}</td><td><span class="cls ${clsTone(f.class)}">${esc(cls(f.class))}</span></td>
      <td class="num">${human(f.gasAtMaxN)} at ${f.maxN}</td><td class="num">${human(f.gasPerItem)}</td><td class="num">${group(f.storageBytes)} B</td></tr>`).join("")}</tbody></table></div></div>` : ""}
    ${sectionHead("Advisory findings", `${rep.findings.length} ON THE BOARD`, "Static rules read the code and can be wrong; each finding shows its rule's confidence from the held-out evaluation.")}
    ${rep.findings.length ? `<div class="sheet"><ul class="ledger">${sortFindings(rep.findings).map((f) => entry(f, files, false)).join("")}</ul></div>` : `<div class="sheet empty"><p>No findings.</p></div>`}
    ${sectionHead("Reproduce", "RE-RUN IT YOURSELF", "Same source, same engine, same workload: the result must match byte for byte.")}
    <div class="sheet"><div class="sheet-in">
      <p class="small" style="margin:0 0 4px">One command fetches the deployed code, builds the engine this report names, installs gno 1.8 if needed, and compares the result byte for byte (about a minute):</p>
      <pre class="cmd"><code>${esc(reproCmd(b.id))}</code></pre>
      <div class="actions">${S.cfg.web || b.state ? "" : splitBtn("Re-run on this machine", 'id="rerunBtn"')}${b.workload ? `<button class="btn line" id="dlBench">Download bench.json</button>` : ""}
        <button class="btn quiet" id="copyVerify">Copy command</button></div>
      <div id="rerunOut" aria-live="polite"><p class="small" style="margin-top:14px">Add your <code>gnokey</code> key name after the report number to record the matching re-run on chain (<code>board.Confirm</code>). The board counts it only from a wallet other than the publisher's, and only when the result is identical.${S.cfg.web ? " Re-running needs gno, so it runs on your machine, not in the browser." : ""}</p></div>
      <p class="small" style="margin-top:14px">${b.workload ? TOLERANCE : "No gas workload was published with this report, so only the findings and the static scores can be re-run."}</p></div></div></div>`;
  wireEntries(view);
  $("#dlBench")?.addEventListener("click", () => download("bench.json", benchJSON(b.pkgpath, b.workload), "application/json"));
  $("#copyVerify").onclick = () => navigator.clipboard.writeText(reproCmd(b.id)).then(() => toast("Command copied"));
  $("#rerunBtn")?.addEventListener("click", () => rerunReport(b));
  $("#toDiff").onclick = () => { S.diffPick = { before: null, after: "board:" + b.id }; location.hash = "#/diff"; };
}

// renderSealedReport is a commit-reveal report before its result is public:
// what is known (package, source, tool, workload) and the attestation window.
function renderSealedReport(b) {
  const cmd = `assayer attest ${b.id} -board ${curBoard()}${S.net.id === "testnet" ? " -net onyx" : S.net.id === "mainnet" ? " -net mainnet" : ""} -key <your key> -exec`;
  view.innerHTML = `<div class="page">${pageHero(`BOARD REPORT ${b.id} · ${esc(shortName(b.pkgpath)).toUpperCase()} · VERSION ${b.version}`, esc(shortName(b.pkgpath)),
      `${esc(sealedLine(b))}. The scores, gas and findings are hidden until the submitter reveals them.`, "", `<a href="#/board">Board</a> / report ${b.id} ${netBadge()}`)}
    <div class="after-hero">${statStrip([["Attest until", "block " + group(b.openUntil)], ["Reveal by", "block " + group(b.revealBy)], ["Sealed attestations", b.sealed], ["Version", b.version]])}</div>
    <div class="sheet"><div class="sheet-in">
      <p><b>Package</b> <a href="#/board/pkg/${esc(b.pkgpath)}"><code>${esc(b.pkgpath)}</code></a>, version ${b.version}<br>
      <b>Source</b> <code title="${esc(b.sourceHash)}">sha256 ${esc(b.sourceHash.slice(0, 16))}…</code><br>
      <b>Reported by</b> <code title="${esc(b.submitter)}">${esc(short(b.submitter, 8))}</code>, block ${group(b.height)}<br>
      <b>Tool</b> <code>${esc(b.tool)}</code><br>
      <b>Commitment</b> <code title="${esc(b.resultCommit || "")}">${esc((b.resultCommit || "").slice(0, 16))}…</code></p>
      ${b.state === "open" ? `<p class="small" style="margin-top:16px">Re-run the audit on the same source and attest it from your own wallet. Your attestation is a hash of the result and your address, so nobody can copy it, and it counts only if it matches what the submitter reveals.</p>
        <pre class="cmd"><code>${esc(cmd)}</code></pre><div class="actions"><button class="btn quiet" id="copyAttest">Copy command</button>${b.workload ? `<button class="btn line" id="dlBench">Download bench.json</button>` : ""}</div>` : ""}
      ${b.state === "unrevealed" ? `<div class="msg err">The submitter did not reveal this result in time. Treat it as withdrawn.</div>` : ""}
      <p class="small" style="margin-top:14px">${SEALED_NOTE}</p></div></div></div>`;
  $("#copyAttest")?.addEventListener("click", () => navigator.clipboard.writeText(cmd).then(() => toast("Command copied")));
  $("#dlBench")?.addEventListener("click", () => download("bench.json", benchJSON(b.pkgpath, b.workload), "application/json"));
}

// SEALED_NOTE says what an attestation on the commit-reveal board shows.
const SEALED_NOTE = "On the sealed board each attestation was sent before the result was public and names its wallet, so it shows that wallet had the result already. It does not show that the wallets are independent of each other or of the submitter.";

// ATTEST_NOTE says what an attestation on assayer2 does and does not show.
const ATTEST_NOTE = "On this board the result is public once submitted, so an attestation shows that another wallet sent the same result, not that it re-ran the audit.";

// reproCmd is the one-liner that re-runs a board report with the engine it
// names (scripts/reproduce.sh). The Assayer board has the same path on the
// testnet and on mainnet; mainnet is named by its RPC and chain ID, and other
// boards are passed through ASSAYER_BOARD.
const ASSAYER_BOARD = "gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board";
function reproCmd(id) {
  const env = [];
  if (S.net.id === "mainnet") env.push(`ASSAYER_REMOTE=${S.net.rpc}`, `ASSAYER_CHAINID=${S.net.chainId}`);
  if (curBoard() && curBoard() !== ASSAYER_BOARD) env.push(`ASSAYER_BOARD=${curBoard()}`);
  return `git clone https://github.com/longbds0108/Assayer && cd Assayer\n${env.map((e) => e + " ").join("")}scripts/reproduce.sh ${id}`;
}

// rerunReport re-runs a board report on the server and, when it reproduces,
// offers the on-chain confirmation from the connected wallet.
async function rerunReport(b) {
  const out = $("#rerunOut"), btn = $("#rerunBtn");
  btn.disabled = true;
  out.innerHTML = `<div class="row" style="margin-top:14px"><span class="spin"></span>Fetching the deployed code and re-running the audit${b.workload ? " with the published workload (gas takes up to a minute)" : ""}…</div>`;
  let v;
  try { v = await api("verify", { network: S.net.id, id: b.id }); } catch (e) { out.innerHTML = `<div class="msg err">${esc(e.message)}</div>`; btn.disabled = false; return; }
  btn.disabled = false;
  const r = v.result;
  if (!r) { out.innerHTML = `<div class="msg err">${esc(v.problem || "The re-run failed.")}</div>`; return; }
  const yn = (ok, yes, no) => ok ? `<span class="ok">${yes}</span>` : `<span class="bad-t">${no}</span>`;
  const rows = [
    ["Source", r.deployedHash ? yn(r.sourceMatches, "the deployed code hashes to the report's source", "the deployed code is different") : "not deployed on this network"],
    ["Engine", yn(r.engineMatches, "same engine as the report", "different engine: " + esc(r.rerunTool || "?"))],
    ["Scores", r.rerunTool ? yn(r.scoresSame, "identical", "different") : "—"],
    ["Findings", r.rerunTool ? yn(r.findingsSame, "identical", "different") : "—"],
    ...(r.funcs || []).map((f) => [`Gas · ${esc(f.name)}`, yn(f.same, `identical: ${group(f.published)} (${esc(cls(f.class))})`, `published ${group(f.published)}, re-run ${group(f.rerun)}`)]),
  ];
  out.innerHTML = `<div class="msg ${r.reproduced ? "ok" : "warn"}" style="margin-top:14px">${r.reproduced
      ? `<b>Reproduced.</b> The re-run gives the identical result (sha256 <code>${esc(r.resultHash.slice(0, 16))}…</code>).`
      : `<b>Not reproduced.</b> ${esc(v.problem || "The re-run gives a different result.")}`}</div>
    <dl class="facts verify-facts">${rows.map(([k, val]) => `<div><dt>${k}</dt><dd>${val}</dd></div>`).join("")}</dl>
    ${(r.notes || []).map((n) => `<p class="small">${esc(n)}</p>`).join("")}
    ${v.confirm ? `<div class="actions">${splitBtn("Attest on chain", 'id="confirmBtn"')}<button class="btn quiet" id="copyConfirm">Copy gnokey command</button></div>
      <p class="small">Attesting records your wallet against report ${b.id} (<code>board.Confirm</code>). The board accepts it only if your result hashes to the same bytes, and never from the wallet that published it. ${ATTEST_NOTE}</p>
      <div id="confirmState"></div>` : ""}`;
  if (!v.confirm) return;
  $("#copyConfirm").onclick = () => navigator.clipboard.writeText(v.confirm.gnokey).then(() => toast("Command copied"));
  $("#confirmBtn").onclick = async (e) => {
    const st = $("#confirmState");
    if (!S.account) { await connectWallet(); if (!S.account) return; }
    if (S.account.address === b.submitter) { st.innerHTML = `<div class="msg warn">This wallet published the report, so it cannot attest it. Attest from another wallet.</div>`; return; }
    e.target.disabled = true;
    st.innerHTML = `<div class="row"><span class="spin"></span>Approve the transaction in Adena.</div>`;
    try {
      await ensureNetwork(S.net);
      const res = await adenaCall("DoContract", {
        messages: [{ type: "/vm.m_call", value: { caller: S.account.address, send: "", pkg_path: v.confirm.pkg_path, func: "Confirm", args: v.confirm.args } }],
        memo: "assayer verify",
      });
      if (res.status !== "success") throw new Error(res.message || res.type || "The transaction failed.");
      st.innerHTML = `<div class="msg ok">Attested on chain. Report ${b.id} now counts your wallet.</div>`;
      toast("Attested");
    } catch (err) { st.innerHTML = `<div class="msg err">${esc(err.message)}</div>`; e.target.disabled = false; }
  };
}

async function renderBoardPkg(pkg) {
  view.innerHTML = `<div class="page"><div class="row"><span class="spin"></span>Loading versions…</div></div>`;
  const seq = S.routeSeq;
  let h;
  try { h = await boardAPI(`pkg/${pkg}?page=1&size=30`); } catch (e) { if (!stale(seq)) view.innerHTML = `<div class="page">${boardDown(e)}</div>`; return; }
  if (stale(seq)) return;
  const vs = h.items.filter((v) => !isSealedReport(v)).reverse();
  const W = 600, H = 70, pad = 10;
  const xs = (i) => pad + (vs.length === 1 ? (W - 2 * pad) / 2 : (i / (vs.length - 1)) * (W - 2 * pad));
  const ys = (s) => H - pad - (s / 100) * (H - 2 * pad);
  const rows = h.items.map((v, idx) => {
    const prev = h.items[idx + 1];
    const deltas = (v.funcs || []).map((f) => {
      const p = prev?.funcs?.find((x) => x.name === f.name);
      if (!p || p.maxN !== f.maxN || !p.gasAtMaxN) return "";
      const pct = ((f.gasAtMaxN - p.gasAtMaxN) * 100) / p.gasAtMaxN;
      if (Math.abs(pct) < 0.05) return "";
      return `<span class="${pct > 0 ? "up" : "down"}">${esc(f.name)} ${pct > 0 ? "▲ +" : "▼ "}${pct.toFixed(1)}%</span>`;
    }).filter(Boolean).join(", ");
    if (isSealedReport(v)) return `<tr class="click" data-id="${v.id}"><td>—</td><td>Version ${v.version}</td><td>${esc(SEALED_STATE[v.state]?.[0] || "")}</td><td></td><td class="num">${v.height ? group(v.height) : "—"}</td></tr>`;
    return `<tr class="click" data-id="${v.id}"><td>${miniMark(v.scores.overall)}</td><td>Version ${v.version}</td><td>${esc(countsText(v.counts))}</td>
      <td>${deltas || '<span class="small">no change</span>'}</td><td class="num">${v.height ? group(v.height) : "—"}</td></tr>`;
  }).join("");
  view.innerHTML = `<div class="page">${pageHero(`PACKAGE · ${h.total} VERSION${h.total === 1 ? "" : "S"}`, esc(shortName(pkg)), `<code>${esc(pkg)}</code>`, "", `<a href="#/board">Board</a> / package ${netBadge()}`)}
    <div class="sheet after-hero"><div class="sheet-in"><div class="card-head flat"><h3>Overall score by version</h3><span class="sp-label accent">TREND</span></div>
      <svg class="spark" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="Score by version"><path d="${vs.map((v, i) => `${i ? "L" : "M"}${xs(i)},${ys(v.scores.overall)}`).join("")}"/>
      ${vs.map((v, i) => `<circle r="4.5" cx="${xs(i)}" cy="${ys(v.scores.overall)}"><title>Version ${v.version}: ${v.scores.overall}</title></circle>`).join("")}</svg></div>
      <div class="scroll" style="border-top:1px solid var(--rule)"><table class="tbl"><thead><tr><th>Score</th><th>Version</th><th>Findings</th><th>Gas against the previous version</th><th class="num">Block</th></tr></thead>
      <tbody>${rows}</tbody></table></div></div></div>`;
  $$("tr[data-id]").forEach((tr) => (tr.onclick = () => (location.hash = "#/board/report/" + tr.dataset.id)));
}

// ---------------------------------------------------------------- compare

async function resolvePick(key) {
  if (!key) return null;
  if (key === "current") return S.current?.report || null;
  if (key.startsWith("board:")) return fromBoard(await boardAPI("report/" + key.slice(6)));
  return S.history.find((h) => h.key === key)?.report || null;
}

function renderDiff() {
  const pick = S.diffPick || { before: S.history[1]?.key || null, after: S.history[0]?.key || null };
  const opts = (sel) => `<option value="">Choose an audit</option>
    ${S.current ? `<option value="current" ${sel === "current" ? "selected" : ""}>Current report: ${esc(S.current.report.pkgpath)}</option>` : ""}
    ${S.history.map((h) => `<option value="${h.key}" ${sel === h.key ? "selected" : ""}>${esc(h.label)}</option>`).join("")}
    <option value="board" ${sel?.startsWith("board:") ? "selected" : ""}>A report on the board, by number</option>`;
  const idIn = (name, sel) => `<input id="${name}" class="${sel?.startsWith("board:") ? "" : "hidden"}" placeholder="Report number" value="${sel?.startsWith("board:") ? sel.slice(6) : ""}" style="margin-top:8px">`;
  view.innerHTML = `<div class="page">${pageHero("COMPARE · BEFORE AND AFTER", "Compare<br>two audits",
      "Put two audits side by side, for example before and after a fix: scores, gas per function, and which findings were fixed or introduced.")}
    <div class="sheet after-hero"><div class="sheet-in" style="display:grid;gap:16px">
      <div class="split" style="grid-template-columns:1fr 1fr;gap:16px">
        <label class="field"><span>Before</span><select class="input" id="pB">${opts(pick.before)}</select>${idIn("pBid", pick.before)}</label>
        <label class="field"><span>After</span><select class="input" id="pA">${opts(pick.after)}</select>${idIn("pAid", pick.after)}</label></div>
      <div class="row" style="align-items:flex-end"><label class="field" style="width:240px"><span>Allowed gas increase per function</span><input id="maxPct" value="10"><span class="hint">Percent. More counts as a regression.</span></label>
        <span class="spacer"></span><button class="btn" id="doDiff">Compare</button></div></div></div>
    <div id="diffOut" style="margin-top:18px"></div></div>`;
  for (const [sel, idSel] of [["#pB", "#pBid"], ["#pA", "#pAid"]]) $(sel).onchange = (e) => $(idSel).classList.toggle("hidden", e.target.value !== "board");
  const key = (sel, idSel) => ($(sel).value === "board" ? ($(idSel).value.trim() ? "board:" + $(idSel).value.trim() : "") : $(sel).value);
  $("#doDiff").onclick = async () => {
    const out = $("#diffOut");
    out.innerHTML = `<div class="row"><span class="spin"></span>Comparing…</div>`;
    try {
      const [o, n] = await Promise.all([resolvePick(key("#pB", "#pBid")), resolvePick(key("#pA", "#pAid"))]);
      if (!o || !n) throw new Error("Choose both audits.");
      out.innerHTML = diffHTML(o, n, await api("diff", { old: o, new: n, maxPct: parseFloat($("#maxPct").value) || 10 }));
    } catch (e) { out.innerHTML = `<div class="msg err">${esc(e.message)}</div>`; }
  };
  if (pick.before && pick.after) $("#doDiff").click();
  S.diffPick = null;
}

function diffHTML(o, n, d) {
  const dl = (a, b) => { const x = b - a; return x > 0 ? `<span class="down">▲ +${x}</span>` : x < 0 ? `<span class="up">▼ ${x}</span>` : `<span class="small">no change</span>`; };
  let oldSum = 0, newSum = 0;
  const maxG = Math.max(1, ...d.funcs.map((f) => Math.max(f.oldGas || 0, f.newGas || 0)));
  const bar = (g, c) => `<div class="bar2"><i style="width:${Math.max(1, (Math.log10(g + 1) / Math.log10(maxG + 1)) * 100)}%;background:${c}"></i></div>`;
  const rows = d.funcs.map((f) => {
    if (!f.note) { oldSum += f.oldGas; newSum += f.newGas; }
    const change = f.note ? `<span class="small">${esc(f.note)}</span>` : Math.abs(f.pct) < 0.05 ? "no change"
      : `<b class="${f.pct > 0 ? "up" : "down"}">${f.pct > 0 ? "▲ +" : "▼ "}${f.pct.toFixed(1)}%</b>`;
    const c = f.oldClass && f.oldClass !== f.newClass ? `${esc(cls(f.oldClass))} to <span class="cls ${clsTone(f.newClass)}">${esc(cls(f.newClass))}</span>` : `<span class="cls ${clsTone(f.newClass || f.oldClass)}">${esc(cls(f.newClass || f.oldClass))}</span>`;
    return `<tr><td class="code-font">${esc(f.name)}</td><td>${c}</td><td style="min-width:150px">${f.oldGas ? bar(f.oldGas, "var(--steel-2)") : ""}${f.newGas ? bar(f.newGas, "var(--stamp)") : ""}</td>
      <td class="num">${f.oldGas ? human(f.oldGas) : "none"}</td><td class="num">${f.newGas ? human(f.newGas) : "none"}</td><td class="num">${change}</td></tr>`;
  }).join("");
  const total = oldSum ? ((newSum - oldSum) * 100) / oldSum : 0;
  const list = (fs) => fs.length ? `<ul class="ledger">${fs.map((f) => `<li class="entry" style="padding:10px 18px">${sevMark(f.severity)}<div><b>${esc((S.rules[f.rule] || {}).Title || f.rule)}</b> <span class="small">${esc(f.rule)}, ${esc(f.file)}:${f.line}</span></div></li>`).join("")}</ul>` : `<p class="small sheet-in">None.</p>`;
  return `${d.regressions.length ? `<div class="msg err"><b>${d.regressions.length} regression${d.regressions.length > 1 ? "s" : ""}.</b> ${d.regressions.map(esc).join("; ")}.</div>`
      : `<div class="msg ok"><b>No regression.</b> Nothing got slower beyond the allowance, no new high or critical finding, and the score did not drop.</div>`}
    <div class="sheet" style="margin-top:16px"><div class="delta-grid" style="border-top:0">${["overall", ...CATS].map((k) => `<div><div class="small">${k === "overall" ? "Overall" : CAT[k][0]}</div>
      <div class="v">${o.scores[k]} to ${n.scores[k]}</div>${dl(o.scores[k], n.scores[k])}</div>`).join("")}</div>
    ${d.funcs.length ? `<div class="scroll" style="border-top:1px solid var(--rule)"><table class="tbl"><thead><tr><th>Function</th><th>Grows as</th><th>Gas, log scale</th><th class="num">Before</th><th class="num">After</th><th class="num">Change</th></tr></thead>
      <tbody>${rows}${oldSum ? `<tr><td><b>Total</b></td><td></td><td></td><td class="num">${human(oldSum)}</td><td class="num">${human(newSum)}</td><td class="num"><b class="${total > 0 ? "up" : "down"}">${total > 0 ? "▲ +" : "▼ "}${total.toFixed(1)}%</b></td></tr>` : ""}</tbody></table></div>` : ""}</div>
    <div class="split" style="grid-template-columns:1fr 1fr;gap:16px;margin-top:16px">
      <div class="sheet"><div class="sheet-in" style="padding-bottom:6px"><h3>Fixed: ${d.goneFindings?.length || 0}</h3></div>${list(d.goneFindings || [])}</div>
      <div class="sheet"><div class="sheet-in" style="padding-bottom:6px"><h3>New: ${d.newFindings?.length || 0}</h3></div>${list(d.newFindings || [])}</div></div>`;
}

// ---------------------------------------------------------------- rules

function renderRules(sel) {
  const list = Object.values(S.rules);
  view.innerHTML = `<div class="page">${pageHero("RULES · 21 DETERMINISTIC CHECKS", "One rule<br>one line",
      "The same code always gives the same findings, and each finding is tied to a line. Open a rule for the risk, how it gets abused, what to check and the fix.")}
    <label class="field after-hero" style="max-width:460px"><span class="sr">Search rules</span><input id="rq" placeholder="Search: balance, avl, Render, owner…"></label>
    <div id="rulesOut"></div></div>`;
  const draw = (q = "") => {
    const ql = q.toLowerCase();
    $("#rulesOut").innerHTML = CATS.map((cat) => {
      const rs = list.filter((r) => r.Category === cat && (!ql || (r.ID + r.Title + r.Risk + r.Fix).toLowerCase().includes(ql)));
      if (!rs.length) return "";
      return `${sectionHead(CAT[cat][0], `${rs.length} RULE${rs.length === 1 ? "" : "S"}`)}<div class="sheet"><ul class="rule-list">${rs.map((r) => `<li><details ${sel === r.ID ? "open" : ""} id="rule-${r.ID}">
        <summary>${sevMark(r.Severity)}<span class="rid">${r.ID}</span><span class="t">${esc(r.Title)}</span><span class="small sevname">${esc(r.Severity)}</span></summary>
        <p class="conf-line">${confChip(r.ID)} <span class="small">${esc(confTitle(confOf(r.ID)))}</span></p>
        <div class="body">${explainHTML(r.ID)}</div></details></li>`).join("")}</ul></div>`;
    }).join("") || `<div class="sheet empty" style="margin-top:20px"><p>No rule matches “${esc(q)}”.</p></div>`;
  };
  $("#rq").oninput = (e) => draw(e.target.value);
  draw();
  if (sel) $("#rule-" + sel)?.scrollIntoView({ block: "center" });
}

// ---------------------------------------------------------------- docs

// The documentation, inside the app: what the README and docs/*.md say,
// written for someone using the dApp.
const DOCS = [
  ["start", "Start here", () => `
    <p>Assayer tests a Gno realm before you deploy it. It reads the code, checks it against 21 rules, measures how gas grows as the realm's state grows, and gives one score out of 100. You can publish the result to an on-chain board, where anyone can re-run it.</p>
    <ol>
      <li><b>Audit.</b> On <a href="#/audit">Audit</a>, pick an example, drop in your <code>.gno</code> files, or paste the path of a deployed realm.</li>
      <li><b>Read the report.</b> The verdict, the findings pinned to their lines, the gas curves and what each point of the score is for.</li>
      <li><b>Publish.</b> Connect Adena and sign the report onto the <a href="#/board">board</a>. Compare versions of a package as it improves.</li>
    </ol>
    <p>Try <b>slowboard</b> first: a guestbook written to be expensive. Its <code>TopAuthor</code> query is measured O(n²) and stops fitting in a block at about 1,273 posts.</p>
    <p><a href="#/health">Realm health</a> shows the same audit run on popular realms deployed on Onyx: how each measured call grows, where it would stop fitting in a block, and the top advisory findings.</p>`],
  ["audit", "Run an audit", () => `
    <p>Three ways to give Assayer code:</p>
    <ul>
      <li><b>Examples.</b> <code>leakyvault</code> (security bugs), <code>slowboard</code> (state and cost problems) and <code>fastboard</code> (slowboard fixed, same API).</li>
      <li><b>Your files.</b> Drop <code>.gno</code> files or a package folder. <code>gnomod.toml</code> sets the package path; a README and tests count toward the quality score.</li>
      <li><b>A deployed realm.</b> A path such as <code>gno.land/r/&lt;address&gt;/&lt;name&gt;</code>. The code is read from the chain, byte for byte, and its hash is shown so you can tell it is the deployed version.</li>
    </ul>
    <p>${S.cfg?.web
      ? "This page runs Assayer in your browser (WebAssembly). The rules run on any code you give it. Gas is measured with <code>gno test</code>, which needs the local app; the examples carry the gas measured when this site was built."
      : "Gas is measured on examples and on your files, with <code>gno test</code> on this machine. Deployed realms get the static audit."}</p>`],
  ["report", "Read a report", () => `
    <p>The verdict on top comes from the overall score: below 50 is <i>not safe to deploy</i>, below 80 <i>fix before deploying</i>, otherwise <i>ready</i>. Any critical finding caps the score at 49.</p>
    <ul>
      <li><b>Findings</b>: each with its rule, severity, file and line, the line of code, and an explain card: the risk, how an attacker uses it, what to check, the fix. A finding the gas measurement backs is marked <i>confirmed</i>; one the measurement contradicts is marked <i>possible false positive</i>.</li>
      <li><b>Gas</b>: gas per call at every state size, the fitted complexity, the cost per extra item, the fee, and the size where the call would no longer fit in a block.</li>
      <li><b>Source</b>: the code with every finding on its line.</li>
      <li><b>How it is scored</b>: every point deducted and why.</li>
      <li><b>Reproduce</b>: the engine version, the gno version, the workload and the raw gas per size: everything needed to get the same numbers again.</li>
      <li><b>AI review</b>: an optional explanation and suggested fixes. It never changes the score or the findings.</li>
    </ul>`],
  ["rules", "How the rules decide", () => `
    <p>Every rule is deterministic: the same code always gives the same findings. The <a href="#/rules">Rules</a> page lists all 21 with their explain cards.</p>
    <ul>
      <li><b>Security (AS-S)</b>: coins sent or minted where the caller picks the recipient or amount without a caller check, balances that can go negative, deposits credited from an argument, block data used as randomness, admin setters anyone can call.</li>
      <li><b>State (AS-T)</b>: package-level slices and maps are re-saved whole on every write, while an <code>avl.Tree</code> saves only the nodes that changed; strings and slices stored with no length limit.</li>
      <li><b>Cost (AS-G)</b>: loops over a whole collection, <code>Render</code> pages that list everything, loops nested over state (O(n²)), strings built with <code>+=</code> in loops that grow with state.</li>
      <li><b>Quality (AS-Q)</b>: tests, README, doc comments, <code>gno lint</code>.</li>
    </ul>
    <p>Bounded patterns are left alone: fixed arrays and constant lists, slices trimmed to a constant length, loops in <code>init</code>, loops that stop after a constant count, length checks in a helper or an imported validator, payouts to addresses stored in state.</p>`],
  ["gas", "Gas and forecasts", () => `
    <p>A bench config says how to grow the state and what to measure:</p>
    <pre class="cmd"><code>${esc(`{
  "sizes": [10, 50, 100, 200, 400],
  "setup": { "func": "AddPost", "args": ["post {i}"] },
  "calls": [
    { "func": "Like", "args": ["{mid}"] },
    { "func": "TopAuthor", "args": [], "query": true },
    { "render": "" }
  ]
}`)}</code></pre>
    <p>For each size, Assayer writes filetests that build the state and make one call, runs <code>gno test</code> and takes the difference. Gno saves realm state at the end of every crossing call, so the cost of re-saving a slice is included. The numbers are deterministic for a given gno version, engine and workload.</p>
    <p>Each call's gas is fitted to O(1), O(log n), O(n), O(n log n) or O(n²); the simpler model wins when two fit almost equally well. The fit gives the cost per extra item and the first size whose call passes the block limit (3B gas on Onyx).</p>
    <p><b>A forecast is a lower bound on risk.</b> It extrapolates from the sizes measured. <code>assayer gas -check 800,1600</code> measures further with the same workload: on slowboard the forecast held to 0.2%, on another team's realm it was too low by up to 76% because the curve was still steepening.</p>`],
  ["score", "Scoring", () => `
    <p>Each category starts at 100. A finding costs 25 (critical), 15 (high), 8 (medium) or 3 (low). Measured cost adds deductions: a transaction that grows O(n) costs 15, O(n log n) 20, O(n²) 35; a query or page 8 (O(n)), 14 (O(n log n)) or 20 (O(n²)); a forecast past the block limit within the planned size 20; storage per call that grows with the state 15.</p>
    <p>Overall = 35% Security + 25% State + 25% Cost + 15% Quality, at most 49 when any finding is critical.</p>`],
  ["board", "The on-chain board", () => `
    <p>The board is a Gno realm that stores every published report, versioned per package, with the source hash, the scores, the gas per function, the findings, the engine and gno versions, and the gas workload. ${(S.cfg?.networks || []).filter((n) => n.board && n.id !== "local").map((n) => `On ${esc(n.name)} (<code>${esc(n.chainId)}</code>) it lives at <code>${esc(n.board)}</code>.`).join(" ")}</p>
    <ul>
      <li><b>Publishing</b> is one <code>Submit</code> call signed with Adena. On the testnet it costs about 3 GNOT: the gas fee and the storage deposit for the report. The publish dialog simulates the call before you sign.</li>
      <li><b>A score is a claim</b> by the wallet that published it. The board records who published it and fingerprints the result; it does not re-run the audit.</li>
      <li><b>Attested by N other wallets</b> counts wallets that sent <code>board.Confirm</code> with a result hashing to the same bytes (<code>assayer verify &lt;id&gt; -confirm</code> re-runs first, then sends it). It never counts the submitter. ${ATTEST_NOTE}</li>
      <li><b>Realms that act on a score</b> call <code>ScoreBy(pkg, submitter)</code>, which also returns the attestation count.</li>
    </ul>
    <p>Each board report shows whether the deployed code still hashes to the reported source.</p>`],
  ["accuracy", "How accurate it is", () => `
    <p>Thirty-five realms deployed by other builders were audited and every security, state and cost finding was read against the code. On the newest held-out sample (14 realms, read only after the engine was frozen), the current engine is right on 56 of 70 findings (80%). On the same realms the two previous engines were right on 71% and 68%. On the previous held-out sample, engine 0.4 was right on 37%: precision depends on the code being read.</p>
    <p>That is why rule findings are labelled <b>advisory</b>. Measured gas is a measurement, and it is the authoritative result.</p>
    <p>A high score is not a security audit. Assayer finds known patterns; it does not prove a realm is safe.</p>`],
  ["cli", "Command line", () => `
    <p>The same engine runs as a command-line tool, with gas measurement on your own code, re-runs of board reports and a local chain:</p>
    <pre class="cmd"><code>${esc(`git clone https://github.com/longbds0108/Assayer && cd Assayer
make build
./bin/assayer audit ./myrealm -config bench.json   # rules, gas, score
./bin/assayer lint ./myrealm -fail-on high         # rules only, for CI
./bin/assayer diff old/report.json new/report.json # regression check
./bin/assayer verify 4                             # re-run a board report
make chain ADENA=g1… && make serve                 # this app on a local gnodev`)}</code></pre>
    <p>Gas measurement needs <code>gno</code> v1.8.0 on the PATH. <code>assayer mcp</code> exposes the audit to coding agents.</p>`],
];

function renderDocs(sel) {
  view.innerHTML = `<div class="page">${pageHero("DOCS", "How Assayer<br>works", "What each part of the app does, how the checks decide, and how far to trust the numbers.")}
    <div class="docs after-hero">
      <nav class="docs-toc" aria-label="Contents">${DOCS.map(([id, t]) => `<a href="#/docs/${id}" data-doc="${id}">${t}</a>`).join("")}</nav>
      <div class="docs-body">${DOCS.map(([id, t, body]) => `<section class="sheet docs-sec" id="doc-${id}"><div class="sheet-in md"><h2>${t}</h2>${body()}</div></section>`).join("")}</div>
    </div></div>`;
  const links = $$("[data-doc]", view);
  const mark = (id) => links.forEach((a) => a.classList.toggle("is-on", a.dataset.doc === id));
  const go = (id, smooth) => {
    const el = $("#doc-" + id);
    if (!el) return;
    el.scrollIntoView({ behavior: smooth && !matchMedia("(prefers-reduced-motion: reduce)").matches ? "smooth" : "auto", block: "start" });
    mark(id);
  };
  links.forEach((a) => (a.onclick = (e) => { e.preventDefault(); history.replaceState(null, "", "#/docs/" + a.dataset.doc); go(a.dataset.doc, true); }));
  const spy = new IntersectionObserver((es) => {
    const vis = es.filter((x) => x.isIntersecting).sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)[0];
    if (vis) mark(vis.target.id.slice(4));
  }, { rootMargin: "-120px 0px -60% 0px" });
  $$(".docs-sec", view).forEach((s) => spy.observe(s));
  S.landingCleanup = () => spy.disconnect();
  if (sel) requestAnimationFrame(() => go(sel, false)); else mark(DOCS[0][0]);
}

// ---------------------------------------------------------------- deployed code

// renderCode shows a deployed package's files, read from the chain.
async function renderCode(pkg) {
  const net = S.net;
  view.innerHTML = `<div class="page"><div class="row"><span class="spin"></span>Reading the code from ${esc(net.name)}…</div></div>`;
  const seq = S.routeSeq;
  let src;
  try { src = await api(`source?path=${encodeURIComponent(pkg)}&remote=${encodeURIComponent(net.rpc)}`); }
  catch (e) { if (!stale(seq)) view.innerHTML = `<div class="page"><div class="sheet empty"><h2>Could not read ${esc(pkg)}</h2><p>${esc(e.message)}</p></div></div>`; return; }
  if (stale(seq)) return;
  const files = src.files || [];
  const parts = pkg.split("/");
  const name = /^v\d+$/.test(parts.at(-1)) && parts.length > 4 ? parts.at(-2) : parts.at(-1); // pager/v0 -> pager
  view.innerHTML = `<div class="page">${pageHero(`DEPLOYED ON ${esc(net.chainId.toUpperCase())} · ${files.length} FILE${files.length === 1 ? "" : "S"}`, esc(name),
      `<code>${esc(pkg)}</code><br><span class="small">sha256 ${esc(src.sourceHash || "")}</span>`, "", `<a href="#/board">Board</a> / code`)}
    <div class="actions after-hero">${splitBtn("Audit this realm", 'id="auditThis"')}</div>
    <div id="codeOut" style="margin-top:24px"></div></div>`;
  showSource($("#codeOut"), { files, report: { findings: [] } }, (files[0] || {}).name, 0);
  $("#auditThis").onclick = () => { S.src.mode = "path"; S.src.path = pkg; location.hash = "#/audit"; };
}

// #/try/<example> runs that example with gas and opens its report on the
// Gas tab: the README's two-minute tour links here.
async function tryDemo(name) {
  const d = S.demos.find((x) => x.name === name);
  history.replaceState(null, "", "#/audit");
  if (!d) { route(); return; }
  Object.assign(S.src, { mode: "demo", demo: d.name });
  S.bench = null; S.funcsKey = ""; S.measure = true;
  route(); // renders the audit page with the example selected
  sourceChanged();
  await runAudit();
}

// ---------------------------------------------------------------- realm health

// health.json is written by scripts/audit-batch.sh: popular realms fetched
// from Onyx and audited with the current engine. Everything on these pages
// comes from those reports; a realm without a workload says why, and a curve
// that does not fit its points well is flagged instead of forecast.
const NOISY_R2 = 0.9;
const isNoisy = (f) => f.class !== "O(1)" && (f.fit?.r2 ?? 1) < NOISY_R2;
const healthSlug = (p) => p.replace(/^gno\.land\/r\//, "").replace(/\//g, "_");
const healthName = (p) => p.replace(/^gno\.land\/r\//, "");
const CLASS_ORDER = ["O(1)", "O(log n)", "O(n)", "O(n log n)", "O(n^2)"];

async function loadHealth() {
  if (S.health) return S.health;
  const res = await fetch("health.json", { cache: "no-cache" });
  if (!res.ok) throw new Error(`health.json: HTTP ${res.status}`);
  return (S.health = await res.json());
}

// The call a measured row stands for, from the workload in the report.
function healthCall(rep, i) {
  const f = rep.funcs[i], c = (rep.workload?.calls || [])[i];
  if (!c) return "";
  if (f.render && c.render != null) return `Render(${JSON.stringify(c.render)})`;
  if (c.func !== f.name) return "";
  const who = c.query ? "query" : c.caller === "fresh" ? "a new caller" : c.caller === "first" ? "an existing caller" : "";
  return `${c.func}(${(c.args || []).map((a) => JSON.stringify(a)).join(", ")})${who ? ` · ${who}` : ""}`;
}

function healthSummary(x) {
  const fns = (x.report.funcs || []).filter((f) => !f.error);
  if (!x.measured) return { growth: "", breaks: "" };
  const rank = (f) => CLASS_ORDER.indexOf(f.class);
  const steady = fns.filter((f) => !isNoisy(f));
  const worst = steady.slice().sort((a, b) => rank(b) - rank(a))[0];
  // A noisy fit with a faster class is shown too, flagged, never hidden.
  const noisyWorse = fns.filter((f) => isNoisy(f) && (!worst || rank(f) > rank(worst))).sort((a, b) => rank(b) - rank(a))[0];
  const first = steady.filter((f) => f.breaksAtN > 0).sort((a, b) => a.breaksAtN - b.breaksAtN)[0];
  const noisyBreak = fns.some((f) => isNoisy(f) && f.breaksAtN > 0);
  const growthOf = (f) => `<span class="cls ${clsTone(f.class)}">${esc(cls(f.class))}</span> <span class="small code-font">${esc(f.name)}</span>`;
  return {
    growth: (worst ? growthOf(worst) : "") + (noisyWorse ? `<div class="noisy-line">${growthOf(noisyWorse)} <span class="noisy" title="R² ${noisyWorse.fit.r2.toFixed(3)} is below ${NOISY_R2}">noisy fit</span></div>` : ""),
    breaks: first ? `~${group(first.breaksAtN)} items <span class="small code-font">${esc(first.name)}</span>`
      : noisyBreak ? `<span class="small">Uncertain: only noisy fits reach the limit</span>` : `<span class="small">No measured call reaches it</span>`,
  };
}

async function renderHealth(slug) {
  view.innerHTML = `<div class="page"><div class="row" style="padding:80px 0"><span class="spin"></span>Loading the realm reports…</div></div>`;
  const seq = S.routeSeq;
  let h;
  try { h = await loadHealth(); }
  catch (e) { if (!stale(seq)) view.innerHTML = `<div class="page"><div class="sheet empty"><h2>The realm reports did not load</h2><p>${esc(e.message)}</p></div></div>`; return; }
  if (stale(seq)) return;
  if (slug) {
    const x = h.realms.find((r) => healthSlug(r.path) === slug);
    if (x) return renderHealthRealm(h, x);
  }
  const measured = h.realms.filter((x) => x.measured).length;
  const generated = h.realms.map((x) => x.report.generated).filter(Boolean).sort().at(-1) || "";
  view.innerHTML = `<div class="page">${pageHero(`REALM HEALTH · ${h.realms.length} REALMS ON ONYX${mainNet() ? " · CHECKED ON MAINNET" : ""}`, "Realm<br>health",
      `Popular realms deployed on Onyx, fetched byte for byte and audited with engine ${esc(h.engine)}. Gas was measured for ${measured} of them, where a workload could be written; the others say why not. Nothing on this page is estimated by hand.`,
      statStrip([["Realms", h.realms.length], ["Gas measured", measured], ["Engine", `<code>${esc(h.engine)}</code>`]]))}
    <div class="sheet" style="margin-top:32px"><div class="scroll"><table class="tbl health-tbl"><thead><tr><th>Realm</th><th class="num">Score</th><th>Gas</th>
      <th>Fastest-growing call</th><th>First to stop fitting in a block</th><th>Advisory findings</th>${mainNet() ? "<th>On mainnet</th>" : ""}</tr></thead><tbody>
      ${h.realms.map((x) => { const s = healthSummary(x), r = x.report; return `<tr class="click" data-health="${esc(healthSlug(x.path))}" tabindex="0">
        <td><a class="code-font" href="#/health/${esc(healthSlug(x.path))}">${esc(healthName(x.path))}</a></td>
        <td class="num" style="color:${band(r.scores.overall)}">${r.scores.overall}</td>
        ${x.measured ? `<td data-label="Gas">Measured</td><td data-label="Fastest-growing call">${s.growth}</td><td data-label="First to stop fitting">${s.breaks}</td>`
          : `<td colspan="3" class="why" data-label="Gas"><b>Not measured</b><span class="small">: ${esc(x.why)}</span></td>`}
        <td class="small" data-label="Advisory findings">${esc(countsText(counts(r.findings || [])))}</td>
        ${mainNet() ? `<td class="small mn-cell" data-label="On mainnet" data-mn="${esc(x.path)}"><span class="spin sm"></span>checking</td>` : ""}</tr>`; }).join("")}
    </tbody></table></div></div>
    <div class="sheet" style="margin-top:16px"><div class="sheet-in">
      <div class="card-head flat"><h3>How these were made</h3><span class="sp-label">RE-RUN IT YOURSELF</span></div>
      <p class="small" style="margin:8px 0 0">Each realm was fetched from <code>${esc(h.remote)}</code> and audited with assayer ${esc(h.tool)}${h.gno ? `, gas measured with gno ${esc(h.gno)}` : ""}${generated ? ` (last run ${esc(generated.slice(0, 10))})` : ""}.
        A realm marked <b>Not measured</b> has no workload yet, for the reason given. The block limit is the ${human(3e9)} gas a transaction may use.
        A fit with R² below ${NOISY_R2} is called noisy: the points do not follow one curve closely, so this page shows the raw points rather than a forecast.</p>
      <pre class="cmd"><code>scripts/audit-batch.sh</code></pre>
      ${mainNet() ? `<p class="small"><b>On mainnet</b> is checked live when this page opens: the app fetches each realm from <code>${esc(mainNet().rpc)}</code>, hashes the files the same way, and says whether mainnet runs the bytes that were audited. Where it does, the report applies to mainnet as is; <code>scripts/publish-health.sh mainnet</code> prints the commands that publish those reports to the mainnet board.</p>` : ""}
      <p class="small">The script, the realm list and the workloads are in <code>scripts/</code> of the Assayer repository; the reports it wrote are in <code>docs/health/</code>.</p></div></div></div>`;
  checkMainnet(h, seq);
  $$("[data-health]").forEach((tr) => {
    const go = () => (location.hash = "#/health/" + tr.dataset.health);
    tr.onclick = (e) => { if (!e.target.closest("a")) go(); };
    tr.onkeydown = (e) => { if (e.key === "Enter") go(); };
  });
}

// mainNet is the mainnet network when it is configured with a board.
const mainNet = () => S.cfg.networks.find((n) => n.id === "mainnet" && n.board);

// checkMainnet fills the "On mainnet" column: are the audited bytes the ones
// mainnet runs, and is there a report for the realm on the mainnet board?
async function checkMainnet(h, seq) {
  const net = mainNet();
  if (!net) return;
  await Promise.all(h.realms.map(async (x) => {
    let html;
    try {
      const src = await api(`source?path=${encodeURIComponent(x.path)}&remote=${encodeURIComponent(net.rpc)}`);
      if (src.sourceHash !== x.report.sourceHash) html = `<span class="warn-t">Other bytes</span> <span title="${esc(src.sourceHash)}">(${esc(src.sourceHash.slice(0, 8))}…): this report is about the Onyx code</span>`;
      else {
        html = `<span class="ok">Same bytes</span>`;
        try {
          const v = JSON.parse(await abci(net, "vm/qrender", `${net.board}:api/pkg/${x.path}?page=1&size=1`));
          const id = v.items?.[0]?.id;
          if (id) html += ` · <a href="#/board/report/${id}?net=mainnet">board report ${id}</a>`;
        } catch { /* no report on the mainnet board yet */ }
      }
    } catch { html = `<span class="small">Not deployed</span>`; }
    if (stale(seq)) return;
    const cell = document.querySelector(`[data-mn="${CSS.escape(x.path)}"]`);
    if (cell) cell.innerHTML = html;
  }));
}

function renderHealthRealm(h, x) {
  const r = x.report, fns = r.funcs || [];
  const top = sortFindings(r.findings || []).slice(0, 5);
  const noisy = fns.filter((f) => !f.error && isNoisy(f));
  const facts = [
    ["Package", `<code>${esc(r.pkgpath)}</code>`],
    ["Source sha256", `<code title="${esc(r.sourceHash)}">${esc(r.sourceHash.slice(0, 16))}…</code>`],
    ["Files", esc((r.files || []).join(", "))],
    ["Gas", x.measured ? `measured with gno test up to ${Math.max(...r.gas.sizes)} items (workload <code>scripts/batch/${esc(x.bench)}</code>)` : `<b>not measured</b>: ${esc(x.why)}`],
  ];
  view.innerHTML = `<div class="page">
    ${reportHeader(r, { facts, deployed: true, kicker: `REALM HEALTH · ${esc(healthName(x.path)).toUpperCase()}`, sub: `<a href="#/health">Realm health</a> / ${esc(healthName(x.path))}`,
      actions: `${splitBtn("Open the full report", 'id="openFull"')}<a class="btn line" href="#/code/${esc(r.pkgpath)}?net=testnet">Read the deployed code</a>
        <span class="spacer"></span><button class="btn quiet sm" id="dlJson">Download JSON</button>` })}
    <div class="sheet" style="margin-top:16px"><div class="sheet-in"><div class="card-head flat"><h3>Measured gas per call</h3><span class="sp-label accent">${x.measured ? "AUTHORITATIVE · MEASURED, NOT INFERRED" : "NOT MEASURED"}</span></div>
      ${x.measured ? `<p class="small" style="margin:6px 0 0">Each call ran at ${esc(r.gas.sizes.join(", "))} items in state. “Stops fitting” extrapolates the fitted curve to the ${human(r.gas.maxTxGas)} gas limit.</p>`
        : `<p style="margin:8px 0 0">No workload was written for this realm, so there is no gas, growth class or block-limit forecast for it. Reason: ${esc(x.why)}.</p>`}</div>
      ${x.measured ? `<div class="scroll"><table class="tbl"><thead><tr><th>Function</th><th>Call measured</th><th>Grows as</th><th class="num">Gas at ${Math.max(...r.gas.sizes)}</th>
        <th class="num">Per extra item</th><th class="num">Stops fitting after</th><th class="num">Fit R²</th></tr></thead><tbody>
        ${fns.map((f, i) => f.error ? `<tr><td class="code-font">${esc(f.name)}</td><td colspan="6" class="small">Not measured: ${esc(f.error)}</td></tr>`
          : `<tr><td class="code-font">${esc(f.name)}</td><td class="small code-font">${esc(healthCall(r, i))}</td>
          <td><span class="cls ${clsTone(f.class)}">${esc(cls(f.class))}</span>${isNoisy(f) ? ` <span class="noisy" title="R² ${f.fit.r2.toFixed(3)} is below ${NOISY_R2}">noisy fit</span>` : ""}</td>
          <td class="num">${human(f.gasAtMaxN)}</td><td class="num">${human(f.gasPerItem)}</td>
          <td class="num">${f.breaksAtN ? (isNoisy(f) ? `<span class="small">uncertain (~${group(f.breaksAtN)})</span>` : `~${group(f.breaksAtN)} items`) : "never"}</td>
          <td class="num">${f.fit ? f.fit.r2.toFixed(3) : ""}</td></tr>`).join("")}
        </tbody></table></div>
        ${noisy.length ? `<div class="sheet-in" style="border-top:1px solid var(--rule)"><p class="small" style="margin:0"><b>Noisy fits.</b> ${noisy.map((f) => esc(f.name)).filter((v, i, a) => a.indexOf(v) === i).join(", ")}:
          the gas did not rise steadily with the state (R² below ${NOISY_R2}), so the class is a best guess and the forecast is not shown as a result. These are the raw points.</p></div>${rawGasTable(noisy)}` : ""}
        <div class="charts">${fns.filter((f) => !f.error).map(gasChart).join("")}</div>` : ""}</div>
    <div class="sheet" style="margin-top:16px"><div class="sheet-in"><div class="card-head flat"><h3>Top advisory findings</h3><span class="sp-label">${top.length} OF ${(r.findings || []).length}</span></div>
      <p class="advisory-note" style="margin:8px 0 0">Static rules read the code and can be wrong; each finding shows how often its rule was right on held-out realms. ${x.measured ? "The measured gas above is the authoritative result." : ""}</p></div>
      ${top.length ? `<ul class="ledger">${top.map((f) => entry(f, [], false)).join("")}</ul>` : `<div class="sheet-in"><p>No findings.</p></div>`}</div>
    <div class="sheet" style="margin-top:16px"><div class="sheet-in"><div class="card-head flat"><h3>Run it again</h3><span class="sp-label">REPRODUCE</span></div>
      <pre class="cmd"><code>${esc(`assayer fetch ${r.pkgpath} ws -remote ${h.remote}\nassayer audit ws/${r.target}${x.bench ? ` -config scripts/batch/${x.bench}` : ""}`)}</code></pre>
      <p class="small">Source sha256 <code>${esc(r.sourceHash)}</code>. ${TOLERANCE}</p></div></div></div>`;
  wireEntries(view);
  $("#dlJson").onclick = () => download(`${healthSlug(x.path)}.json`, JSON.stringify(r, null, 2), "application/json");
  $("#openFull").onclick = () => {
    S.current = { id: "health:" + healthSlug(x.path) + ":" + r.sourceHash.slice(0, 12), report: r, files: [], markdown: x.markdown || "", took: 0, gasAsked: x.measured };
    store.set("current", S.current);
    location.hash = "#/report";
  };
}

// ---------------------------------------------------------------- router & init

// homeNet is the network the home page and the footer describe: mainnet once
// a board is set up there, else the testnet's board, else the selected network.
const homeNet = () => S.cfg.networks.find((n) => n.id === "mainnet" && n.board && n.live !== false)
  || S.cfg.networks.find((n) => n.id === "testnet" && n.board) || S.net;

// useNet switches the selected network (a link may name one with ?net=<id>).
function useNet(id) {
  const n = S.cfg.networks.find((x) => x.id === id);
  if (!n || n === S.net) return;
  S.net = n;
  if (!n.sealedBoard) S.sealed = false;
  $("#netSel").value = n.id;
  store.set(NET_KEY, n.id);
  pingNet();
}

// The home page reads its counters from homeNet's board.
function renderHome() {
  const net = homeNet();
  S.landingCleanup = mountLanding(view, {
    netName: net.name,
    chainId: net.chainId,
    netKind: { mainnet: "MAINNET", testnet: "TESTNET", local: "LOCAL" }[net.id] || "",
    gnoweb: net.gnoweb || "",
    boardPath: net.board || "",
    boardNamespace: net.board && net.id !== "local" ? net.board.split("/")[2] : "",
    stats: async () => (net.board ? JSON.parse(await abci(net, "vm/qrender", net.board + ":api/stats")) : null),
  });
}

// routeSeq changes on every navigation. An async page checks it after each
// await, so data that arrives after the user has moved on is dropped instead
// of overwriting the page they are on.
const stale = (seq) => seq !== S.routeSeq;

function route() {
  S.routeSeq = (S.routeSeq || 0) + 1;
  S.landingCleanup?.();
  S.landingCleanup = null;
  let h = decodeURIComponent(location.hash.replace(/^#\/?/, "")) || "home";
  const qi = h.indexOf("?");
  if (qi >= 0) {
    const q = new URLSearchParams(h.slice(qi + 1));
    if (q.get("net")) useNet(q.get("net"));
    if (q.get("board")) S.sealed = q.get("board") === "sealed" && !!S.net.sealedBoard;
    h = h.slice(0, qi) || "home";
  }
  const [top] = h.split("/");
  document.body.classList.toggle("landing", top === "home");
  const links = $$("#nav a");
  const idx = links.findIndex((a) => a.dataset.route === top);
  links.forEach((a, i) => { a.classList.toggle("is-active", i === idx); if (i === idx) a.setAttribute("aria-current", "page"); else a.removeAttribute("aria-current"); });
  $("#nav").style.setProperty("--sp-nav-index", String(Math.max(idx, 0)));
  $("#nav .sp-nav__pill").classList.toggle("is-hidden", idx < 0);
  $("#demoBanner").classList.toggle("hidden", top === "home" || S.net.id !== "local");
  window.scrollTo(0, 0);
  if (top === "home") renderHome();
  else if (top === "report") renderReport();
  else if (top === "board") {
    if (h.startsWith("board/report/")) renderBoardReport(h.slice(13));
    else if (h.startsWith("board/pkg/")) renderBoardPkg(h.slice(10));
    else renderBoard();
  } else if (top === "diff") renderDiff();
  else if (top === "health") renderHealth(h.split("/")[1]);
  else if (top === "try") tryDemo(h.split("/")[1]);
  else if (top === "rules") renderRules(h.split("/")[1]);
  else if (top === "docs") renderDocs(h.split("/")[1]);
  else if (top === "code") renderCode(h.slice(5));
  else renderAudit();
}

// The footer lists homeNet's realms when a board is set up there.
function renderFooterLinks() {
  const net = homeNet();
  if (!net?.board || net.id === "local") { $("#chainHead").textContent = "ON CHAIN"; return; }
  const ns = net.board.split("/")[2];
  $("#chainHead").textContent = `ON ${net.chainId.toUpperCase()}`;
  // Inside the app: the board page, and the deployed code read from the chain.
  $("#chainLinks").innerHTML = [["BOARD", net.board, "#/board"], ["GUARD", `gno.land/p/${ns}/guard/v0`], ["PAGER", `gno.land/p/${ns}/pager/v0`], ["SLOWBOARD", `gno.land/r/${ns}/slowboard`]]
    .map(([k, p, href]) => `<li><a href="${esc((href || "#/code/" + p) + "?net=" + net.id)}" title="${esc(p)}"><span>${k}</span><span class="addr">${esc(p.split("/").slice(3).join("/"))}</span></a></li>`).join("");
}

// NET_KEY stores the selected network; renamed when mainnet became the
// hosted app's first network, so earlier visitors start there too.
const NET_KEY = "network";

async function init() {
  if (WEB) view.innerHTML = `<div class="page"><div class="row" style="padding:80px 0"><span class="spin"></span>Loading the analyzer into your browser (about 4 MB, cached after the first visit)…</div></div>`;
  try {
    const [cfg, rules, demos] = await Promise.all([api("config"), api("rules"), api("demos")]);
    S.cfg = cfg;
    for (const r of rules) S.rules[r.ID] = r;
    S.demos = demos || [];
  } catch (e) {
    view.innerHTML = WEB ? `<div class="page"><div class="sheet empty"><h2>The analyzer did not load</h2><p>${esc(e.message)}</p>
      <p>Assayer runs in your browser as WebAssembly; it needs a current Chrome, Firefox or Safari. Reload to try again.</p></div></div>`
      : `<div class="page"><div class="sheet empty"><h2>The Assayer server is not running</h2><p>${esc(e.message)}</p>
      <p>Start it with <code>assayer serve</code> and open the address it prints.</p></div></div>`;
    return;
  }
  $("#ver").textContent = "v" + S.cfg.version;
  $("#envInfo").textContent = S.cfg.web
    ? "Running in your browser (WebAssembly). Gas for the examples was measured with gno test when the site was built; the local app measures your own code."
    : `Gas measurement ${S.cfg.gno ? "available" : "unavailable (install gno 1.8)"}. AI review: ${S.cfg.ai || "rule explanations only"}.`;
  const sel = $("#netSel");
  sel.innerHTML = S.cfg.networks.map((n) => `<option value="${esc(n.id)}">${esc(n.name)}</option>`).join("");
  // Mainnet parks a new package until its review enables it: start there only
  // once its board answers (a visitor's own choice still wins).
  const main = S.cfg.networks.find((n) => n.id === "mainnet" && n.board);
  if (main) {
    main.live = await Promise.race([
      abci(main, "vm/qrender", main.board + ":api/stats").then(() => true, () => false),
      new Promise((r) => setTimeout(() => r(false), 5000)),
    ]);
  }
  const fallback = main && !main.live && S.cfg.networks[0] === main ? S.cfg.networks.find((n) => n !== main && n.board && n.id !== "local") : null;
  S.net = S.cfg.networks.find((n) => n.id === store.get(NET_KEY, "")) || fallback || S.cfg.networks[0];
  renderFooterLinks();
  sel.value = S.net.id;
  document.body.dataset.net = S.net.id; // the network chosen at start (tests wait for it)
  sel.onchange = () => { S.net = S.cfg.networks.find((n) => n.id === sel.value); store.set(NET_KEY, S.net.id); pingNet(); route(); };
  S.history = store.get("history", []);
  S.current = store.get("current", null);
  const first = S.demos.find((d) => d.name === "slowboard") || S.demos[0];
  if (first) S.src.demo = first.name;
  $("#walletBtn").onclick = async () => {
    try {
      if (!S.account) { await connectWallet(); if (!S.account) return; toast("Wallet connected"); }
      walletModal();
    } catch (e) { toast(e.message, 5000); }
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
  S.funcsLoad = loadFuncs();
}

init();
