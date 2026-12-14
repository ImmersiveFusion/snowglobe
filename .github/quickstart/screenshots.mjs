// Captures the Jaeger UI that README step 3 describes: the search results for
// web-frontend, and one opened trace. Run by .github/workflows/quickstart.yml.
//
// Inputs (environment):
//   JAEGER_URL  base URL of the Jaeger UI, e.g. http://localhost:16686
//   TRACE_ID    a trace id for web-frontend, picked by the workflow
//   ROOT_OP     that trace's root operation, e.g. PlaceOrder
//   OUT_DIR     where to write the PNG files
import { chromium } from 'playwright';
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';

const { JAEGER_URL, TRACE_ID, ROOT_OP, OUT_DIR } = process.env;
for (const [name, value] of Object.entries({ JAEGER_URL, TRACE_ID, ROOT_OP, OUT_DIR })) {
  if (!value) {
    console.error(`::error::screenshots: ${name} is not set`);
    process.exit(1);
  }
}
mkdirSync(OUT_DIR, { recursive: true });

const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });

  // Search results: the same search a reader makes by picking web-frontend
  // and selecting Find Traces. The URL parameters run the search directly.
  await page.goto(`${JAEGER_URL}/search?service=web-frontend&limit=20&lookback=1h`);
  // Wait for real results: at least one link to a trace page.
  await page.locator('a[href*="/trace/"]').first().waitFor({ state: 'visible', timeout: 60_000 });
  await page.screenshot({ path: join(OUT_DIR, 'jaeger-search-web-frontend.png'), fullPage: false });
  console.log('Saved jaeger-search-web-frontend.png');

  // One opened trace: wait until its root operation name is on the page.
  await page.goto(`${JAEGER_URL}/trace/${TRACE_ID}`);
  await page.getByText(ROOT_OP).first().waitFor({ state: 'visible', timeout: 60_000 });
  await page.screenshot({ path: join(OUT_DIR, `jaeger-trace-${ROOT_OP}.png`), fullPage: false });
  console.log(`Saved jaeger-trace-${ROOT_OP}.png`);
} catch (err) {
  console.error(`::error::README step 3 screenshots failed: ${err.message}`);
  process.exitCode = 1;
} finally {
  await browser.close();
}
