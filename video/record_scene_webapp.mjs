// Re-record only scene 5 (web-app) so the updated footer is visible.
import { chromium } from 'playwright';
import { mkdirSync } from 'fs';

mkdirSync('./private-media/re-webapp', { recursive: true });

const sleep = (ms) => new Promise(r => setTimeout(r, ms));

const browser = await chromium.launch({ headless: false });
const ctx = await browser.newContext({
  viewport: { width: 1920, height: 1080 },
  recordVideo: { dir: './private-media/re-webapp', size: { width: 1920, height: 1080 } },
});
const page = await ctx.newPage();
await page.addInitScript(`() => {
  const s = document.createElement('style');
  s.textContent = '::-webkit-scrollbar{display:none}html{scrollbar-width:none}';
  document.head.appendChild(s);
}`);

await page.goto(`https://ariadne.verdiktlabs.site/?v=${Date.now()}`, { waitUntil: 'networkidle' });
await sleep(10000);
await page.evaluate(() => window.scrollTo({ top: 500, behavior: 'smooth' }));
await sleep(10000);
await page.evaluate(() => window.scrollTo({ top: 900, behavior: 'smooth' }));
await sleep(8000);
// Ensure the footer is visible at the end
await page.evaluate(() => window.scrollTo({ top: document.body.scrollHeight, behavior: 'smooth' }));
await sleep(4000);

await ctx.close();
await browser.close();
console.log('done');
