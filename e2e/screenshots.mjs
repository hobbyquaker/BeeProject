// Takes the screenshots of README.md from an instance with the demo data of `beeproject seed`:
//
//   BEE_DATA_DIR=/tmp/bee-shots bin/beeproject seed
//   BEE_DATA_DIR=/tmp/bee-shots BEE_DEV_AUTH=true BEE_LISTEN=127.0.0.1:18083 \
//     BEE_BASE_URL=http://127.0.0.1:18083 bin/beeproject &
//   node e2e/screenshots.mjs http://127.0.0.1:18083 docs/screenshots
//
// German interface (the demo data is German), 1280 × 800 at two device pixels per pixel.
import { chromium } from '@playwright/test';

const [base, out] = process.argv.slice(2);
if (!base || !out) {
	console.error('usage: node screenshots.mjs <base url> <output directory>');
	process.exit(2);
}
const phoneAgent =
	'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1';
const browser = await chromium.launch();

async function open(theme, viewport = { width: 1280, height: 800 }, extra = {}) {
	const context = await browser.newContext({
		baseURL: base,
		locale: 'de-DE',
		timezoneId: 'Europe/Berlin',
		viewport,
		deviceScaleFactor: 2,
		colorScheme: theme,
		...extra
	});
	await context.addInitScript((t) => {
		localStorage.setItem('bee.theme', t);
		localStorage.setItem('bee.locale', 'de');
	}, theme);
	const login = await context.request.post('/auth/dev-login', {
		data: { email: 'olga@example.org', name: 'Olga Meier' },
		headers: { Origin: base }
	});
	if (!login.ok()) throw new Error(`dev login: ${login.status()}`);
	return context.newPage();
}

async function shot(page, name, url, prepare) {
	await page.goto(url);
	await page.waitForLoadState('networkidle').catch(() => {});
	await page.waitForTimeout(900);
	if (prepare) await prepare(page);
	await page.waitForTimeout(500);
	await page.screenshot({ path: `${out}/${name}.png` });
	console.log(`${out}/${name}.png`);
}

const light = await open('light');
await shot(light, 'board', '/p/BAD/board');
await shot(light, 'todo', '/p/BAD/todo');
await shot(light, 'timeline', '/p/BAD/timeline');
await shot(light, 'task', '/p/BAD/board?task=BAD-2');
await shot(light, 'shopping', '/p/BAD/shopping');
await shot(light, 'decisions', '/p/HOCH/decisions', (p) => p.getByRole('button', { name: /durchgehen/i }).first().click());
await shot(light, 'wiki', '/wiki/haus/heizung');
await shot(light, 'graph', '/p/BAD/graph?focus=BAD-5');
await shot(light, 'providers', '/p/BAD/contractors');
await shot(await open('dark'), 'board-dark', '/p/HOCH/board');
const phone = await open('light', { width: 390, height: 844 }, { isMobile: true, hasTouch: true, userAgent: phoneAgent });
await shot(phone, 'phone-todo', '/p/BAD/todo');
await shot(phone, 'phone-board', '/m/BAD/board');
await browser.close();
