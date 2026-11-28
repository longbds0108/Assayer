// Assayer home page. Ported from the IDagent landing (github.com/longbds0108/IDagent:
// apps/web/app/(landing)/page.tsx and components/landing/*) to plain DOM code:
// the ASCII field, the text scramble, reveal-on-view, the FAQ list and the
// floating header that flips with the section beneath it.

const esc = (v) => String(v ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const reduced = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

const MARK = `<svg viewBox="0 0 40 46" aria-hidden="true"><path d="M3 3h34v24c0 9-8 15-17 17C11 42 3 36 3 27Z" fill="#17141b" stroke="#9b5de5" stroke-width="3.5"/>
  <path d="M13 33 20 12l7 21M15.5 26h9" fill="none" stroke="#9b5de5" stroke-width="3.2" stroke-linejoin="round" stroke-linecap="round"/></svg>`;

const NAV = [["checks", "CHECKS"], ["principles", "PRINCIPLES"], ["faq", "FAQ"], ["start", "START"]];

const PRINCIPLES = [
  ["01", "Deterministic", "The same code always gives the same findings, and every finding names its file and line."],
  ["02", "Measured, not guessed", "Gas comes from generated filetests run with gno test at five state sizes, then a fitted curve."],
  ["03", "Cross-checked", "A static finding about cost is confirmed by the measured curve, or flagged when the curve stays flat."],
  ["04", "Scored, not judged", "Scores come from fixed deductions. The AI review comments on findings; it never changes a score."],
  ["05", "Versioned on chain", "Publishing adds a version to the board. Earlier versions stay readable, with gas deltas between them."],
  ["06", "Agent-ready", "An MCP server lets Claude Code or Cursor audit a realm and look up the fix before deploying it."],
];

const FAQ = [
  ["WHAT DOES ASSAYER CHECK?", "Logic bugs (unguarded coin transfers, unchecked balances, fake deposits), state that grows the expensive way, loops over state, and basic quality: tests, comments, a README."],
  ["DO I NEED A NODE TO MEASURE GAS?", "No. Offline mode runs generated filetests with gno test 1.8. Chain mode can also simulate on gnodev or a testnet without spending."],
  ["IS A HIGH SCORE A SECURITY AUDIT?", "No. Assayer finds known patterns and measures cost. It does not prove a realm is safe and does not replace a review."],
  ["WHAT DOES PUBLISHING A REPORT COST?", "About 3 GNOT on the testnet: the gas fee plus a storage deposit of 100 ugnot per byte. Testnet GNOT comes from the faucet."],
  ["WHICH WALLET SIGNS?", "Adena, the Gno.land browser wallet. The publish dialog also gives the gnokey command for the command line."],
  ["CAN A PUBLISHED REPORT CHANGE?", "No. A new audit of the same package is a new version, and each wallet can publish a given source once."],
];

const CARDS = [
  {
    key: "peer", title: "Logic", label: "Logic bugs", glyph: "Security",
    rows: [["RULES", "AS-S01 to S09"], ["WORST", "Critical"], ["EXAMPLE", "leakyvault 49"]],
    note: "SHOWS · A KNOWN PATTERN IN THE CODE, NOT THAT IT WAS EXPLOITED", demo: "leakyvault",
  },
  {
    key: "issuer", title: "State", label: "State layout", glyph: "State",
    rows: [["RULES", "AS-T01 to T04"], ["FLAGS", "Slices, maps"], ["FIX", "avl.Tree, pager"]],
    note: "SHOWS · STATE THAT IS RE-SAVED WHOLE ON EVERY WRITE", demo: "slowboard",
  },
  {
    key: "self", title: "Cost", label: "Measured gas", glyph: "Cost",
    rows: [["METHOD", "gno test"], ["FIT", "O(1) to O(n²)"], ["LIMIT", "3B per block"]],
    note: "SHOWS · WHEN A CALL STOPS FITTING IN A BLOCK, AT THE MEASURED SIZES", demo: "fastboard",
  },
];

function action(label, attrs) {
  return `<a class="sp-action" ${attrs}><span>${label}</span><span class="sp-action__icon" aria-hidden="true">↗</span></a>`;
}

function scrambleHTML(text) {
  return `<span class="sp-scramble" data-scramble="${esc(text)}" aria-label="${esc(text)}"><span class="sp-scramble__measure" aria-hidden="true">${esc(text)}</span><span class="sp-scramble__visual" aria-hidden="true">${esc(text)}</span></span>`;
}

/** Renders the home page into view and returns a cleanup function. */
export function mountLanding(view, ctx) {
  const ns = ctx.boardNamespace;
  const demoLink = (d) => (ns ? `${ctx.gnoweb}/r/${ns}/${d}` : "");
  view.innerHTML = `<div class="sp-landing"><div class="sp-page">
    <header class="sp-header sp-header--dark" id="spHeader">
      <a href="#/" class="sp-header__brand" aria-label="Assayer home">${MARK}<span>Assayer</span></a>
      <nav class="sp-nav" aria-label="Sections"><span class="sp-nav__pill is-hidden" aria-hidden="true"></span>
        ${NAV.map(([id, l]) => `<a data-go="${id}" href="#/">${l}</a>`).join("")}</nav>
      <div class="sp-header__right"><a href="#/board" class="sp-header__link">BOARD</a><a href="#/rules" class="sp-header__link">RULES</a>
        <a href="#/audit" class="sp-action sp-action--compact"><span>OPEN APP</span><span class="sp-action__icon" aria-hidden="true">↗</span></a></div>
    </header>

    <section class="sp-hero sp-dark" data-header-theme="dark">
      <div class="sp-hero__copy">
        <p class="sp-kicker">GNO.LAND · GNO 1.8 · ${esc(ctx.chainId || "ONYX-1").toUpperCase()}</p>
        <h1 class="sp-rise">Find the bug<br>Price the gas<br>Before deploy</h1>
        <p class="sp-hero__body sp-rise sp-rise--2">Assayer reads a Gno realm, pins logic bugs and costly state to their line, measures how gas grows as the state fills up,
          and stamps the result on an on-chain board. In the slowboard example, one query stops fitting in a block after about 1,270 posts</p>
        <div class="sp-hero__actions sp-rise sp-rise--3">${action("AUDIT A REALM", 'href="#/audit"')}<a href="#/board">SEE THE BOARD</a><a href="#/rules">READ THE RULES</a></div>
      </div>
      <div class="sp-hero__visual"><div class="sp-ascii" role="img" aria-label="A field of characters forming three overlapping discs: security, state and cost">
        <canvas aria-hidden="true"></canvas>
        <ul class="sp-ascii__legend" aria-hidden="true"><li><i class="is-security"></i>SECURITY</li><li><i class="is-state"></i>STATE</li><li><i class="is-cost"></i>COST</li></ul></div></div>
    </section>

    <section id="checks" class="sp-records sp-dark" data-header-theme="dark" data-nav="checks">
      <div class="sp-records__rail">
        <p class="sp-kicker">THE CHECKS</p>
        <h2>Three checks<br>One honest<br>score</h2>
        <p>Each check keeps its own score before they are weighed into one. Counters are read live from the board on ${esc(ctx.netName)}</p>
        <dl class="sp-stats">
          <div><dt>REPORTS</dt><dd id="stReports">—</dd></div>
          <div><dt>PACKAGES</dt><dd id="stPackages">—</dd></div>
          <div><dt>RULES</dt><dd>21</dd></div>
          <div><dt>STATE SIZES MEASURED</dt><dd>5</dd></div>
          <div><dt>NETWORK</dt><dd>${esc(ctx.chainId || "—")}</dd></div>
        </dl>
      </div>
      <div class="sp-records__cards">
        ${CARDS.map((c, i) => `<div class="sp-reveal" style="transition-delay:${i * 80}ms"><article class="sp-card sp-card--${c.key}">
          <div class="sp-card__top"><span>0${i + 1}</span><span class="sp-card__status"><i></i> ${esc(c.glyph.toUpperCase())}</span></div>
          <div class="sp-card__identity"><span class="sp-card__glyph sp-card__glyph--${c.key}" aria-hidden="true"></span>
            <div><h3>${c.title}</h3><p>${c.label}</p></div></div>
          <div class="sp-card__rows">${c.rows.map(([k, v]) => `<div><span>${k}</span><strong>${esc(v)}</strong></div>`).join("")}</div>
          <div class="sp-card__foot"><span>${c.note}</span>${demoLink(c.demo) ? `<a href="${esc(demoLink(c.demo))}" target="_blank" rel="noreferrer">${c.demo} on chain ↗</a>` : ""}</div>
        </article></div>`).join("")}
      </div>
    </section>

    <section id="principles" class="sp-principles sp-light" data-header-theme="light" data-nav="principles">
      <div class="sp-principles__heading"><h2>${scrambleHTML("Built so a score can't outrun the code")}</h2><p>THE METHOD</p></div>
      <div class="sp-principles__grid">${PRINCIPLES.map(([n, t, b]) => `<article><span>${n}</span><h3>${scrambleHTML(t.toUpperCase())}</h3><p>${esc(b)}</p></article>`).join("")}</div>
    </section>

    <section id="faq" class="sp-faq sp-dark" data-header-theme="dark" data-nav="faq">
      <div class="sp-faq__heading"><h2>FAQs</h2></div>
      <div class="sp-faq__list">${FAQ.map(([q, a]) => `<article class="sp-faq__item"><button type="button" aria-expanded="false">${scrambleHTML(q)}<span aria-hidden="true">+</span></button>
        <div class="sp-faq__answer"><div><p>${esc(a)}</p></div></div></article>`).join("")}</div>
    </section>

    <section id="start" class="sp-cta sp-light" data-header-theme="light" data-nav="start">
      <div class="sp-cta__map" aria-hidden="true">
        <div class="sp-cta__map-heading"><span>FROM CODE TO STAMP</span><span>${esc((ctx.chainId || "").toUpperCase())}</span></div>
        <div class="sp-cta__rail">
          <div class="sp-cta__node sp-cta__node--start"><i></i><strong>REALM</strong><small>YOUR .GNO</small></div>
          <div class="sp-cta__node sp-cta__node--core"><i>✓</i><strong>Assayer</strong><small>SCORE</small></div>
          <div class="sp-cta__node sp-cta__node--end"><i></i><strong>BOARD</strong><small>ON CHAIN</small></div>
        </div>
      </div>
      <div><h2>Stamp your<br>realm before<br>you ship it</h2></div>
      <div class="sp-cta__action"><p>AUDIT · MEASURE · PUBLISH</p>${action("AUDIT A REALM", 'href="#/audit"')}<span>GNO 1.8 · GAS IN UGNOT · PUBLISH WITH ADENA</span></div>
    </section>

    <footer class="sp-foot" data-header-theme="dark">
      <div class="sp-foot__inner">
        <div class="sp-foot__top">
          <div class="sp-foot__brand"><span class="sp-foot__brand-mark">${MARK}Assayer</span>
            <p class="sp-foot__tag">Pre-deploy audits for Gno realms: logic bugs, state layout and measured gas, published on chain.</p>
            <div class="sp-foot__cta">${action("AUDIT A REALM", 'href="#/audit"')}</div></div>
          <nav class="sp-foot__col" aria-label="Product"><h4 class="sp-label">PRODUCT</h4><ul class="sp-foot__links">
            ${[["#/audit", "Audit"], ["#/report", "Report"], ["#/board", "Board"], ["#/diff", "Compare"], ["#/rules", "Rules"], ["https://github.com/longbds0108/Assayer", "Source code"]]
              .map(([h, l]) => `<li><a href="${h}"${h.startsWith("http") ? ' target="_blank" rel="noreferrer"' : ""}>${l}</a></li>`).join("")}</ul></nav>
          ${ns ? `<nav class="sp-foot__col" aria-label="On chain"><h4 class="sp-label">ON ${esc((ctx.chainId || "").toUpperCase())}</h4><ul class="sp-foot__links">
            ${[["Board", ctx.boardPath], ["Guard", `gno.land/p/${ns}/guard/v0`], ["Pager", `gno.land/p/${ns}/pager/v0`], ["Demo: slowboard", `gno.land/r/${ns}/slowboard`]]
              .map(([k, p]) => `<li><a href="${esc(ctx.gnoweb + p.replace(/^gno\.land/, ""))}" target="_blank" rel="noreferrer"><span>${k}</span><span class="sp-foot__addr">${esc(p.split("/").slice(-2).join("/"))} ↗</span></a></li>`).join("")}</ul></nav>` : ""}
        </div>
        <div class="sp-foot__notes">
          <div><h5>Scores</h5><p>Come from fixed deductions per finding and per measured curve. Not a security guarantee.</p></div>
          <div><h5>AI review</h5><p>Comments on findings and suggests fixes. It never changes a score or a finding.</p></div>
          <div><h5>Gas figures</h5><p>Measured offline; a real node adds transaction overhead. The curve shape is what carries over.</p></div>
        </div>
        <div class="sp-foot__bottom"><span>© 2026 Assayer</span><span class="sp-foot__status"><i aria-hidden="true"></i> ${esc(ctx.netName)} · ${esc(ctx.chainId || "")}</span></div>
      </div>
    </footer>
  </div></div>`;

  const cleanups = [];
  const root = view.querySelector(".sp-landing");

  // Live counters from the board.
  ctx.stats().then((s) => {
    if (!s) return;
    root.querySelector("#stReports").textContent = Number(s.reports).toLocaleString("en-US");
    root.querySelector("#stPackages").textContent = Number(s.packages).toLocaleString("en-US");
  }).catch(() => {});

  // Section buttons in the header scroll instead of changing the route.
  root.querySelectorAll("[data-go]").forEach((a) => a.addEventListener("click", (e) => {
    e.preventDefault();
    root.querySelector("#" + a.dataset.go)?.scrollIntoView({ behavior: reduced() ? "auto" : "smooth" });
  }));

  cleanups.push(headerSpy(root));
  cleanups.push(asciiField(root.querySelector(".sp-ascii canvas")));
  cleanups.push(revealOnView(root));
  cleanups.push(scrambles(root));
  faq(root);
  return () => cleanups.forEach((f) => f && f());
}

// ---------------------------------------------------------------- header

function headerSpy(root) {
  const header = root.querySelector("#spHeader");
  const nav = root.querySelector(".sp-nav");
  const pill = root.querySelector(".sp-nav__pill");
  const links = [...root.querySelectorAll(".sp-nav a")];
  let queued = false;
  const update = () => {
    queued = false;
    const line = 112;
    const sections = [...root.querySelectorAll("[data-header-theme]")];
    const hit = sections.filter((s) => { const r = s.getBoundingClientRect(); return r.top <= line && r.bottom > line; });
    const current = hit[hit.length - 1] || sections[0];
    const light = current?.dataset.headerTheme === "light";
    header.classList.toggle("sp-header--light", light);
    header.classList.toggle("sp-header--dark", !light);
    const active = NAV.findIndex(([id]) => id === current?.dataset.nav);
    nav.style.setProperty("--sp-nav-index", String(Math.max(active, 0)));
    pill.classList.toggle("is-hidden", active < 0);
    links.forEach((a, i) => a.classList.toggle("is-active", i === active));
  };
  const onScroll = () => { if (!queued) { queued = true; requestAnimationFrame(update); } };
  update();
  window.addEventListener("scroll", onScroll, { passive: true });
  window.addEventListener("resize", onScroll);
  return () => { window.removeEventListener("scroll", onScroll); window.removeEventListener("resize", onScroll); };
}

// ---------------------------------------------------------------- reveal, scramble, faq

function revealOnView(root) {
  const io = new IntersectionObserver((entries) => {
    for (const e of entries) if (e.isIntersecting) { e.target.classList.add("is-shown"); io.unobserve(e.target); }
  }, { threshold: 0.15 });
  root.querySelectorAll(".sp-reveal").forEach((el) => (reduced() ? el.classList.add("is-shown") : io.observe(el)));
  return () => io.disconnect();
}

const GLYPHS = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789#+*.";

function runScramble(el) {
  const text = el.dataset.scramble;
  const visual = el.querySelector(".sp-scramble__visual");
  if (reduced()) { visual.textContent = text; return; }
  cancelAnimationFrame(el._raf);
  const duration = Math.max(520, Math.min(820, text.length * 18));
  const start = performance.now();
  const tick = (now) => {
    const p = Math.min(1, (now - start) / duration);
    const settled = Math.floor(p * text.length);
    visual.innerHTML = Array.from(text).map((ch, i) => {
      if (ch === " " || i < settled) return esc(ch);
      return `<span class="sp-scramble__pending">${esc(GLYPHS[Math.floor(Math.random() * GLYPHS.length)])}</span>`;
    }).join("");
    if (p < 1) el._raf = requestAnimationFrame(tick);
    else visual.textContent = text;
  };
  el._raf = requestAnimationFrame(tick);
}

function scrambles(root) {
  const io = new IntersectionObserver((entries) => {
    for (const e of entries) if (e.isIntersecting) { io.unobserve(e.target); runScramble(e.target); }
  }, { threshold: 0.35 });
  root.querySelectorAll("[data-scramble]").forEach((el) => io.observe(el));
  // A principle replays its title when the pointer enters it.
  root.querySelectorAll(".sp-principles__grid article").forEach((a) => a.addEventListener("pointerenter", () => {
    const el = a.querySelector("[data-scramble]");
    if (el) runScramble(el);
  }));
  return () => io.disconnect();
}

function faq(root) {
  const items = [...root.querySelectorAll(".sp-faq__item")];
  items.forEach((item) => item.querySelector("button").addEventListener("click", () => {
    const open = !item.classList.contains("is-open");
    items.forEach((other) => {
      other.classList.remove("is-open");
      other.querySelector("button").setAttribute("aria-expanded", "false");
      other.querySelector("button > span:last-child").textContent = "+";
    });
    if (open) {
      item.classList.add("is-open");
      item.querySelector("button").setAttribute("aria-expanded", "true");
      item.querySelector("button > span:last-child").textContent = "−";
    }
  }));
}

// ---------------------------------------------------------------- ascii field

const CHARS = "assayer01.gno#+*◆:";

function hash(x, y) {
  const v = Math.sin(x * 12.9898 + y * 78.233) * 43758.5453;
  return v - Math.floor(v);
}

/** Three overlapping discs (security, state, cost) on a dotted orbit; the pointer adds parallax. */
function asciiField(canvas) {
  const ctx = canvas?.getContext("2d");
  if (!canvas || !ctx) return null;
  const still = reduced();
  const pointer = { x: 0, y: 0, tx: 0, ty: 0 };
  let w = 0, h = 0, size = 11, cells = [], raf = 0, start = performance.now(), prev = start, visible = true, dirty = true;
  const discs = [
    { cx: -0.2, cy: 0.12, rx: 0.27, ry: 0.35, color: [155, 93, 229] }, // security
    { cx: 0.13, cy: 0.14, rx: 0.27, ry: 0.35, color: [63, 145, 255] }, // state
    { cx: -0.03, cy: -0.2, rx: 0.27, ry: 0.35, color: [167, 157, 181] }, // cost
  ];
  const build = () => {
    size = w < 620 ? 9 : 11;
    const cols = Math.ceil(w / size), rows = Math.ceil(h / size), min = Math.min(w, h);
    const ox = w * 0.2, oy = h * 0.7, max = Math.hypot(w, h);
    cells = [];
    for (let r = 0; r < rows; r++) {
      for (let c = 0; c < cols; c++) {
        const x = c * size + size / 2, y = r * size + size / 2;
        const nx = (x - w * 0.5) / min, ny = (y - h * 0.5) / min;
        const ox2 = (nx + 0.03) / 0.56, oy2 = (ny - 0.02) / 0.2;
        cells.push({
          x, y, nx, ny, noise: hash(c, r), ch: CHARS[Math.floor(hash(c + 17, r + 31) * CHARS.length)],
          reveal: Math.hypot(x - ox, y - oy) / max, orbit: Math.abs(Math.sqrt(ox2 * ox2 + oy2 * oy2) - 1) < 0.018,
        });
      }
    }
  };
  const resize = () => {
    const rect = canvas.getBoundingClientRect();
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    w = rect.width; h = rect.height;
    canvas.width = Math.max(1, Math.floor(w * dpr));
    canvas.height = Math.max(1, Math.floor(h * dpr));
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    build();
    start = prev = performance.now();
    dirty = true;
  };
  const move = (e) => {
    const rect = canvas.getBoundingClientRect();
    pointer.tx = Math.max(-1, Math.min(1, ((e.clientX - rect.left) / rect.width - 0.5) * 2));
    pointer.ty = Math.max(-1, Math.min(1, ((e.clientY - rect.top) / rect.height - 0.5) * 2));
    dirty = true;
  };
  const leave = () => { pointer.tx = 0; pointer.ty = 0; dirty = true; };
  const draw = (now) => {
    raf = requestAnimationFrame(draw);
    if (!visible) { prev = now; return; }
    const reveal = still ? 1 : Math.min(1, (now - start) / 1450);
    const k = 1 - Math.pow(0.9, Math.min(3, Math.max(0.25, (now - prev) / 16.667)));
    prev = now;
    pointer.x += (pointer.tx - pointer.x) * k;
    pointer.y += (pointer.ty - pointer.y) * k;
    const moving = Math.abs(pointer.tx - pointer.x) > 0.0005 || Math.abs(pointer.ty - pointer.y) > 0.0005;
    if (!dirty && !moving && reveal >= 1) return;
    dirty = false;
    ctx.clearRect(0, 0, w, h);
    ctx.font = `${Math.max(8, size - 1)}px 'Inter Tight', system-ui, sans-serif`;
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    for (const cell of cells) {
      let best = -1, color = null, radius = 0, overlaps = 0;
      for (const d of discs) {
        const lx = (cell.nx - d.cx) / d.rx, ly = (cell.ny - d.cy) / d.ry, rr = Math.sqrt(lx * lx + ly * ly);
        if (rr <= 1) {
          overlaps++;
          const depth = Math.sqrt(1 - rr * rr);
          if (depth > best) { best = depth; color = d.color; radius = rr; }
        }
      }
      if (!color && !cell.orbit) continue;
      const a0 = Math.max(0, Math.min(1, (reveal * 1.45 - cell.reveal) * 4));
      if (a0 <= 0) continue;
      if (color && cell.noise > 0.79 + best * 0.18) continue;
      if (cell.orbit && cell.noise > 0.62) continue;
      const depth = color ? best : 0.15;
      const ch = cell.orbit && !color ? "·" : overlaps >= 3 ? "◆" : cell.ch;
      const alpha = a0 * (cell.orbit && !color ? 0.38 : 0.28 + depth * 0.72);
      if (color) {
        const glow = radius > 0.88 ? 1.18 : 1;
        ctx.fillStyle = overlaps >= 3 ? `rgba(245, 243, 247, ${Math.min(1, alpha)})` : `rgba(${color[0]}, ${color[1]}, ${color[2]}, ${Math.min(1, alpha * glow)})`;
      } else ctx.fillStyle = `rgba(155, 93, 229, ${alpha})`;
      ctx.fillText(ch, cell.x + pointer.x * depth * 18, cell.y + pointer.y * depth * 13);
    }
  };
  const ro = new ResizeObserver(resize);
  const io = new IntersectionObserver(([e]) => { visible = !!e?.isIntersecting; if (visible) dirty = true; }, { rootMargin: "100px" });
  ro.observe(canvas);
  io.observe(canvas);
  canvas.addEventListener("pointermove", move);
  canvas.addEventListener("pointerleave", leave);
  resize();
  raf = requestAnimationFrame(draw);
  return () => {
    ro.disconnect();
    io.disconnect();
    canvas.removeEventListener("pointermove", move);
    canvas.removeEventListener("pointerleave", leave);
    cancelAnimationFrame(raf);
  };
}
