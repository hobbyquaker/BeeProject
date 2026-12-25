// Makes the pictures of the guide (docs/guide): `make guide`, after `make build`.
//
//   node e2e/guide/make.mjs                 all pictures, German and English
//   node e2e/guide/make.mjs de board        only one language, only names that begin with "board"
//
// For each language the real binary runs on an empty data directory with the data of data.mjs, a
// browser goes to the places shown, and style.mjs draws on what it sees there. Nothing is retouched
// by hand: change the script, run it again, and look at every picture. What the assistant says is
// written in data.mjs and spoken by the scripted model of the binary; no AI provider is ever asked.
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from '@playwright/test';
import { account, fill } from './data.mjs';
import { pictures } from './pictures.mjs';
import { render } from './style.mjs';

const root = fileURLToPath(new URL('../../', import.meta.url));
const port = process.env.GUIDE_PORT ?? '18084';
const base = `http://127.0.0.1:${port}`;
const [onlyLocale, onlyName = ''] = process.argv.slice(2);
const started = Date.now();

const phoneAgent =
	'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1';

async function serve(data) {
	const env = Object.fromEntries(Object.entries(process.env).filter(([k]) => !k.startsWith('BEE_')));
	const server = spawn(join(root, 'bin/beeproject'), [], {
		env: { ...env, TZ: 'Europe/Berlin', BEE_DATA_DIR: data, BEE_DEV_AUTH: 'true', BEE_ADMINS: 'mila@example.org', BEE_DEV_FAKE_LLM: 'true', BEE_LISTEN: `127.0.0.1:${port}`, BEE_BASE_URL: base },
		stdio: 'ignore'
	});
	for (let i = 0; i < 100; i++) {
		if (server.exitCode !== null) throw new Error(`the server stopped (is port ${port} taken? GUIDE_PORT)`);
		if (await fetch(`${base}/healthz`).then((r) => r.ok, () => false)) return server;
		await new Promise((r) => setTimeout(r, 100));
	}
	server.kill();
	throw new Error('the server did not start');
}

const browser = await chromium.launch();
let total = 0;
let count = 0;
try {
	for (const locale of onlyLocale ? [onlyLocale] : ['de', 'en']) {
		const data = mkdtempSync(join(tmpdir(), 'beeproject-guide.'));
		const server = await serve(data);
		try {
			const demo = await fill(browser, base, locale);
			const windows = [];
			const open = async (who, viewport, more = {}) => {
				const context = await browser.newContext({
					baseURL: base,
					locale: { de: 'de-DE', en: 'en-GB' }[locale],
					timezoneId: 'Europe/Berlin',
					viewport,
					deviceScaleFactor: 3,
					colorScheme: 'light',
					...more
				});
				windows.push(context);
				await context.addInitScript((l) => localStorage.setItem('bee.locale', l), locale);
				await context.request.post('/auth/dev-login', { data: account(who), headers: { Origin: base } });
				return context.newPage();
			};
			const app = {
				...demo,
				locale,
				/** Picks the text of the language at work. */
				say: (de, en) => (locale === 'de' ? de : en),
				desktop: (who = 'mila', width = 1280, height = 900) => open(who, { width, height }),
				phone: (who = 'mila', width = 390, height = 698) =>
					open(who, { width, height }, { isMobile: true, hasTouch: true, userAgent: phoneAgent }),
				/** Goes to an address and waits until it stands still. */
				async go(page, url) {
					await page.goto(url);
					await page.waitForLoadState('networkidle').catch(() => {});
					await page.waitForTimeout(700);
				}
			};
			const out = join(root, 'docs/guide', locale, 'img');
			mkdirSync(out, { recursive: true });
			if (!onlyName) for (const f of readdirSync(out)) rmSync(join(out, f));
			for (const [name, picture] of Object.entries(pictures)) {
				if (!name.startsWith(onlyName)) continue;
				const { size, layers } = await picture(app);
				const bytes = await render(browser, size, layers);
				writeFileSync(join(out, `${name}.webp`), bytes);
				total += bytes.length;
				count++;
				console.log(`${locale}/img/${name}.webp  ${Math.round(bytes.length / 1024)} KB`);
				for (const c of windows.splice(0)) await c.close();
			}
		} finally {
			for (const c of browser.contexts()) await c.close();
			server.kill();
			await new Promise((r) => server.once('exit', r));
			rmSync(data, { recursive: true, force: true });
		}
	}
} finally {
	await browser.close();
}
console.log(`${count} pictures, ${(total / 1024 / 1024).toFixed(2)} MB, ${Math.round((Date.now() - started) / 1000)} s`);
