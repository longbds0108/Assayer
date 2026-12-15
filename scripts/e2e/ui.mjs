// Browser checks for scripts/e2e-local.sh. Drives the dApp in Chrome and
// prints one "PASS|FAIL <name>: <detail>" line per check.
//
//   node ui.mjs local <dapp-url>   the local app against the local chain
//   node ui.mjs web <site-url>     the hosted build (WebAssembly) served locally
//
// Chrome: $CHROME, else the macOS default, else Playwright's own Chromium.
import { chromium } from "playwright-core";
import fs from "fs";

const [mode, base] = process.argv.slice(2);
const mac = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const executablePath = process.env.CHROME || (fs.existsSync(mac) ? mac : undefined);
const browser = await chromium.launch({ executablePath });
const results = [];
const check = (name, ok, detail = "") => {
  results.push(ok);
  console.log(`${ok ? "PASS" : "FAIL"} ${name}${detail ? ": " + detail : ""}`);
};
const step = async (name, fn) => {
  try { await fn(); } catch (e) { check(name, false, e.message.split("\n")[0]); }
};

const publisher = process.env.E2E_PUBLISHER || "";
const ctx = await browser.newContext({ viewport: { width: 1360, height: 900 } });
await ctx.addInitScript(([net, addr]) => {
  // The local app starts on the local network; the hosted build keeps its default.
  if (net) localStorage.setItem("assayer:network", JSON.stringify(net));
  // A stand-in for the Adena extension: it answers like Adena and records the
  // transaction it is asked to sign, so the page's request can be checked.
  const ok = (data) => Promise.resolve({ status: "success", type: "SUCCESS", data });
  window.adena = {
    AddEstablish: () => ok({}), GetAccount: () => ok({ address: addr, chainId: "dev", coins: "" }),
    SwitchNetwork: () => ok({}), AddNetwork: () => ok({}), On: () => {},
    DoContract: (req) => { window.__doContract = req; return ok({ hash: "stub" }); },
  };
}, [mode === "local" ? "local" : null, publisher]);
const page = await ctx.newPage();
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
page.on("console", (m) => { if (m.type() === "error") errors.push(m.text().slice(0, 200)); });
const text = async (sel) => (await page.locator(sel).first().innerText()).replace(/\s+/g, " ");
const audit = async (demo) => {
  await page.goto(base + "/#/audit");
  await page.waitForSelector("[data-demo]", { timeout: 60000 });
  await page.waitForTimeout(1000);
  if (await page.getAttribute(`[data-demo="${demo}"]`, "aria-pressed") !== "true") await page.click(`[data-demo="${demo}"]`);
  await page.waitForTimeout(1500); // the bench config loads
  await page.click("#run");
  await page.waitForFunction(() => location.hash.startsWith("#/report"), null, { timeout: 180000 });
  await page.waitForTimeout(1000);
};

if (mode === "local") {
  await step("board shows the attestations and what they prove", async () => {
    await page.goto(base + "/#/board/report/1");
    await page.waitForFunction(() => /ATTESTATIONS/i.test(document.querySelector("#view")?.innerText || ""), null, { timeout: 30000 });
    const t = await text("#view");
    check("board shows the attestations and what they prove", /Attested by 2 other wallets/.test(t) && /not that it re-ran the audit/.test(t), t.match(/ATTESTATIONS.{0,60}/i)?.[0]);
  });
  await step("re-run from the board page", async () => {
    await page.locator("#rerunBtn").scrollIntoViewIfNeeded();
    await page.click("#rerunBtn");
    await page.waitForFunction(() => /identical|differ|fail|error/i.test(document.querySelector("#rerunOut")?.innerText || ""), null, { timeout: 240000 });
    const t = await text("#rerunOut");
    check("re-run from the board page", /^Reproduced/.test(t), t.slice(0, 100));
  });
  await step("sealed board shows a report still open for attestations", async () => {
    await page.goto(base + "/#/board?board=sealed");
    await page.waitForFunction(() => /open for attestations until block/i.test(document.querySelector("#view")?.innerText || ""), null, { timeout: 30000 });
    const t = await text("#view");
    await page.goto(base + "/#/board/report/1");
    await page.waitForFunction(() => /assayer attest 1/.test(document.querySelector("#view")?.innerText || ""), null, { timeout: 30000 });
    const r = await text("#view");
    check("sealed board shows a report still open for attestations", /Sealed results/.test(t) && /1 sealed attestation\b/.test(t) && /hidden until the submitter reveals/.test(r) && !/Measured gas/.test(r),
      r.slice(0, 120));
    await page.goto(base + "/#/board?board=open");
    await page.waitForFunction(() => /reports/i.test(document.querySelector("#view")?.innerText || ""), null, { timeout: 30000 });
  });
  await step("audit and publish with the local key", async () => {
    await audit("fastboard");
    const head = await text("#view");
    check("audit fastboard with gas", /100 of 100/.test(head) && /measured/i.test(head), head.slice(0, 70));
    await page.click("#pubBtn");
    await page.waitForSelector("#viaDev", { timeout: 15000 });
    await page.click("#viaDev");
    await page.waitForFunction(() => /report|error|fail/i.test(document.querySelector("#pubState")?.innerText || ""), null, { timeout: 120000 });
    const t = await text("#pubState");
    check("publish with the local key", /Published to the board/.test(t) && /report 2/.test(t), t.slice(0, 90));
    await page.keyboard.press("Escape");
  });
  await step("board lists the new report", async () => {
    await page.goto(base + "/#/board/pkg/gno.land/r/demo/fastboard");
    await page.waitForFunction(() => /PACKAGE · \d+ VERSION/i.test(document.querySelector("#view")?.innerText || ""), null, { timeout: 30000 });
    const t = await text("#view");
    check("board lists the new report", /1 VERSION/i.test(t), t.slice(0, 80));
  });
  await step("wallet reads the balance from the chain", async () => {
    await audit("fastboard");
    await page.click("#walletBtn");
    // The balance cell says "reading…" until the chain answers.
    await page.waitForFunction(() => /BALANCE[^\n]*\n?\s*[\d,.]+ GNOT/i.test(document.querySelector("#modal")?.innerText || ""), null, { timeout: 30000 });
    const t = await text("#modal");
    const bal = t.match(/BALANCE[A-Z ]*?([\d,.]+) GNOT/i);
    check("wallet reads the balance from the chain", t.includes(publisher) && !!bal && parseFloat(bal[1].replace(/,/g, "")) > 900, bal ? bal[0] : "no balance");
    await page.keyboard.press("Escape");
    await page.waitForTimeout(400);
  });
  await step("Adena is asked to sign board.Submit", async () => {
    await page.click("#pubBtn");
    await page.waitForSelector("#viaAdena", { timeout: 15000 });
    await page.click("#viaAdena");
    await page.waitForFunction(() => !!window.__doContract, null, { timeout: 30000 });
    const req = await page.evaluate(() => window.__doContract);
    const m = req?.messages?.[0]?.value || {};
    check("Adena is asked to sign board.Submit", m.func === "Submit" && m.pkg_path === "gno.land/r/assayer/board" && m.caller === publisher && (m.args || []).length === 7,
      `${m.pkg_path}.${m.func}, ${(m.args || []).length} args`);
  });
} else {
  await step("hosted build loads and audits", async () => {
    const t0 = Date.now();
    await audit("slowboard");
    const t = await text("#view");
    check("hosted build loads and audits", /64 of 100/.test(t), `ready in ${Date.now() - t0} ms`);
    const gasTab = await text('[data-tab="gas"]');
    check("examples carry the measured gas", /GAS\s*4/i.test(gasTab), gasTab);
  });
  for (const [route, want] of [["#/rules", /21 DETERMINISTIC CHECKS/i], ["#/docs", /How Assayer/i], ["#/diff", /Compare/i]]) {
    await step(`page ${route}`, async () => {
      await page.goto(base + "/" + route);
      await page.waitForTimeout(1500);
      check(`page ${route}`, want.test(await text("#view")));
    });
  }
  await step("Realm health lists the batch and opens a realm", async () => {
    await page.goto(base + "/#/health");
    await page.waitForSelector(".health-tbl", { timeout: 15000 });
    const rows = await page.$$eval(".health-tbl tbody tr", (rs) => rs.length);
    // The "On mainnet" column reads mainnet live; on 2026-12-15 sys/params was the one realm with other bytes.
    const mn = await page.waitForFunction(() => {
      const c = [...document.querySelectorAll("[data-mn]")];
      return c.length && c.every((x) => !/checking/.test(x.innerText)) && c.map((x) => x.innerText.split(/[ (·]/)[0]);
    }, null, { timeout: 90000 }).then((h) => h.jsonValue(), () => null);
    if (mn) check("Realm health says which realms run the audited bytes on mainnet", mn.includes("Same") && mn.length === rows, mn.join(","));
    await page.goto(base + "/#/health/sys_cla");
    await page.waitForTimeout(800);
    const t = await text("#view");
    check("Realm health lists the batch and opens a realm", rows > 0 && /Measured gas per call/i.test(t) && /HasValidSignature/.test(t), `${rows} realms; sys/cla page ${/HasValidSignature/.test(t) ? "shows" : "lacks"} its calls`);
  });
  await step("#/try/slowboard opens the measured gas", async () => {
    await page.goto(base + "/#/try/slowboard");
    await page.waitForSelector('[data-tab="gas"][aria-selected="true"]', { timeout: 30000 });
    const row = await page.$$eval("#tabBody tr", (rs) => rs.map((r) => r.innerText.replace(/\s+/g, " ")).find((x) => x.startsWith("TopAuthor")) || "");
    check("#/try/slowboard opens the measured gas", /O\(n²\)/.test(row) && /1,273/.test(row), row);
  });
  await step("Mainnet is the default network once its board answers; ?net= switches it", async () => {
    await page.evaluate(() => localStorage.removeItem("assayer:network"));
    await page.goto(base + "/#/board");
    await page.reload();
    await page.waitForFunction(() => document.body.dataset.net, null, { timeout: 30000 });
    const first = await page.evaluate(() => document.body.dataset.net);
    await page.waitForTimeout(6000);
    const board = await text("#view");
    // Until mainnet's package review enables the board, the app starts on the testnet.
    const consistent = first === "mainnet" ? !/No board on Mainnet yet/.test(board) : first === "testnet";
    await page.goto(base + "/#/docs?net=testnet");
    await page.waitForTimeout(800);
    const t = await page.$eval("#netSel", (s) => s.value);
    await page.goto(base + "/#/docs?net=mainnet");
    await page.waitForTimeout(800);
    const m = await page.$eval("#netSel", (s) => s.value);
    check("Mainnet is the default network once its board answers; ?net= switches it", consistent && t === "testnet" && m === "mainnet",
      `default ${first}; ?net=testnet → ${t}; ?net=mainnet → ${m}`);
  });
  await step("board pages name their network and link to the other one", async () => {
    await page.goto(base + "/#/board?net=testnet");
    await page.waitForSelector(".net-badge", { timeout: 15000 });
    const badge = await text(".net-badge");
    const sw = await page.$eval(".net-switch", (a) => a.getAttribute("href"));
    check("board pages name their network and link to the other one", /TESTNET · ONYX-1/.test(badge) && sw === "#/board?net=mainnet", `${badge} → ${sw}`);
  });
}

check("no console errors", errors.length === 0, errors.slice(0, 2).join(" | "));
await browser.close();
process.exit(results.every(Boolean) ? 0 : 1);
