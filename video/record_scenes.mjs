// Record the Ariadne demo scenes into a single browser.webm using
// Playwright's recordVideo. Scene boundaries are logged as "SCENE: name
// start=<seconds> end=<seconds>" so the manifest can quote them later.
//
// Usage: node record_scenes.mjs
//        — outputs private-media/browser.webm + scene-timestamps.json

import { chromium } from 'playwright';
import { mkdirSync } from 'fs';
import { writeFileSync } from 'fs';

const REALM = 'gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne';
// gnoweb serves gno.land/r/<rest>: at /r/<rest>: — strip the leading gno.land only.
const GNOWEB = `https://gnoweb.onyx.testnets.gno.land/${REALM.replace(/^gno\.land\//, '')}:`;
const OUT_DIR = './private-media';
mkdirSync(OUT_DIR, { recursive: true });

const scenes = [];
let t0 = null;
const mark = (name) => {
  const now = (Date.now() - t0) / 1000;
  const last = scenes[scenes.length - 1];
  if (last && last.end == null) last.end = now;
  scenes.push({ name, start: now, end: null });
  console.log(`MARK ${name} @ ${now.toFixed(2)}s`);
};

const sleep = (ms) => new Promise(r => setTimeout(r, ms));

async function main() {
  const browser = await chromium.launch({ headless: false });
  const ctx = await browser.newContext({
    viewport: { width: 1920, height: 1080 },
    recordVideo: { dir: OUT_DIR, size: { width: 1920, height: 1080 } },
  });
  const page = await ctx.newPage();
  // Hide scrollbars for cleaner video
  await page.addInitScript(`() => {
    const s = document.createElement('style');
    s.textContent = '::-webkit-scrollbar{display:none}html{scrollbar-width:none}';
    document.head.appendChild(s);
  }`);

  t0 = Date.now();

  // --- SCENE 1: The home page with live stats (aim ~28s) ---
  mark('intro');
  await page.goto(GNOWEB, { waitUntil: 'networkidle' });
  await sleep(10000);
  // Slow scroll through hero + stats
  await page.evaluate(() => window.scrollTo({ top: 300, behavior: 'smooth' }));
  await sleep(8000);
  await page.evaluate(() => window.scrollTo({ top: 600, behavior: 'smooth' }));
  await sleep(10000);

  // --- SCENE 2: Most imported ranking (aim ~25s) ---
  mark('most-imported');
  await page.evaluate(() => window.scrollTo({ top: 900, behavior: 'smooth' }));
  await sleep(12000);
  await page.evaluate(() => window.scrollTo({ top: 1200, behavior: 'smooth' }));
  await sleep(12000);

  // --- SCENE 3: Package detail ~25s ---
  const DEMO_PKG = 'gno.land/p/aeddi/panictoerr/v0';
  mark('pkg-detail');
  await page.goto(`${GNOWEB}pkg/${DEMO_PKG}`, { waitUntil: 'networkidle' });
  await sleep(12000);
  await page.evaluate(() => window.scrollTo({ top: 400, behavior: 'smooth' }));
  await sleep(12000);

  // --- SCENE 4: Check route ~25s ---
  mark('check');
  await page.goto(`${GNOWEB}check/${DEMO_PKG}`, { waitUntil: 'networkidle' });
  await sleep(14000);
  await page.evaluate(() => window.scrollTo({ top: 300, behavior: 'smooth' }));
  await sleep(10000);

  // --- SCENE 5: Static web app ~25s ---
  mark('web-app');
  await page.goto('https://ariadne.verdiktlabs.site/?v=demo', { waitUntil: 'networkidle' });
  await sleep(10000);
  await page.evaluate(() => window.scrollTo({ top: 500, behavior: 'smooth' }));
  await sleep(10000);
  await page.evaluate(() => window.scrollTo({ top: 900, behavior: 'smooth' }));
  await sleep(8000);

  // Final mark closes last scene
  mark('END');

  await ctx.close();
  await browser.close();

  // Write timestamps
  const closedScenes = scenes.filter(s => s.name !== 'END');
  writeFileSync('scene-timestamps.json', JSON.stringify(closedScenes, null, 2));
  console.log('\nScenes:');
  for (const s of closedScenes) {
    console.log(`  ${s.name}: ${s.start.toFixed(2)}s → ${s.end.toFixed(2)}s`);
  }
}

main().catch(e => { console.error(e); process.exit(1); });
