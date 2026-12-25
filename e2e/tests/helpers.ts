import { expect, type APIResponse, type Browser, type BrowserContext, type Locator, type Page } from '@playwright/test';

// The users of `beeproject seed`.
export const olga = { name: 'Olga Meier', email: 'olga@example.org' };
export const jonas = { name: 'Jonas Meier', email: 'jonas@example.org' };

type Json = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any

/** A signed-in user's access to the API, for setting a test up without clicking through it. */
export class Api {
	constructor(
		private context: BrowserContext,
		private origin: string
	) {}

	private async send(method: string, path: string, data?: unknown): Promise<Json> {
		const url = path.startsWith('/auth/') ? path : `/api/v1${path}`;
		const res: APIResponse = await this.context.request.fetch(url, {
			method,
			data,
			// The server refuses changes without a same-origin Origin (CSRF).
			headers: { Origin: this.origin }
		});
		expect(res.ok(), `${method} ${path}: ${res.status()} ${await res.text()}`).toBeTruthy();
		return res.status() === 204 ? {} : await res.json();
	}
	get = (path: string) => this.send('GET', path);
	post = (path: string, data?: unknown) => this.send('POST', path, data ?? {});
	patch = (path: string, data: unknown) => this.send('PATCH', path, data);
	put = (path: string, data: unknown) => this.send('PUT', path, data);
	delete = (path: string) => this.send('DELETE', path);

	/** Creates a project with a key of its own, English columns and, if given, more members. */
	async project(name: string, members: number[] = []): Promise<Project> {
		const key = uniqueKey();
		const created = await this.post('/projects', { key, name: `${name} ${key}`, locale: 'en' });
		for (const id of members) await this.put(`/projects/${created.id}/members/${id}`, { role: 'member' });
		const detail = await this.get(`/projects/${created.id}`);
		const status: Record<string, number> = {};
		for (const s of detail.statuses) status[s.name] = s.id;
		return { id: created.id, key, name: created.name, status };
	}

	/** Creates a task and returns it. */
	task(project: Project, title: string, fields: Json = {}): Promise<Json> {
		return this.post(`/projects/${project.id}/tasks`, { title, status_id: project.status['Ready'], ...fields });
	}

	async userId(email: string): Promise<number> {
		const users = (await this.get('/users')) as unknown as Json[];
		return users.find((u) => u.email === email)!.id;
	}
}

export interface Project {
	id: number;
	key: string;
	name: string;
	/** Status ids by name: Idea, To be refined, Ready, In Progress, Done. */
	status: Record<string, number>;
}

/** A project key nobody else uses: tests run in parallel on one instance. */
export function uniqueKey(): string {
	const letters = 'ABCDEFGHJKLMNPQRSTUVWXYZ';
	let key = 'E';
	for (let i = 0; i < 5; i++) key += letters[Math.floor(Math.random() * letters.length)];
	return key;
}

/** Signs the context in through the dev login and returns its API access. */
export async function signIn(context: BrowserContext, baseURL: string, who = olga): Promise<Api> {
	const res = await context.request.post('/auth/dev-login', { data: who, headers: { Origin: baseURL } });
	expect(res.status(), 'dev login').toBe(204);
	return new Api(context, baseURL);
}

/** A second browser with another user signed in. */
export async function secondUser(browser: Browser, baseURL: string, who = jonas): Promise<{ context: BrowserContext; page: Page; api: Api }> {
	const context = await browser.newContext({ baseURL, locale: 'en-US', timezoneId: 'Europe/Berlin', viewport: { width: 1440, height: 900 } });
	const api = await signIn(context, baseURL, who);
	return { context, page: await context.newPage(), api };
}

/** The task side panel. */
export const panel = (page: Page) => page.getByRole('dialog', { name: 'Task details' });

/** Opens a section of the task panel that is still empty, through the "Add to this task" row. */
export const addSection = (page: Page, name: string) =>
	panel(page).getByRole('group', { name: 'Add to this task' }).getByRole('button', { name, exact: true }).click();

/** A board column by its status name. */
export const column = (page: Page, name: string) => page.getByRole('region', { name, exact: true });

/**
 * Collects what must not happen in a page: an uncaught error, and anything the
 * Content-Security-Policy refuses. The test ends with `expect(errors).toEqual([])`.
 */
export function watchForErrors(page: Page): string[] {
	const errors: string[] = [];
	page.on('pageerror', (e) => errors.push(`page error: ${e.message}`));
	page.on('console', (m) => {
		if (m.type() === 'error' && /Content Security Policy|CSP violation|Refused to/i.test(m.text())) errors.push(m.text());
	});
	void page.addInitScript(() => {
		document.addEventListener('securitypolicyviolation', (e) => {
			console.error(`CSP violation: ${e.violatedDirective} blocked ${e.blockedURI || 'inline'} (${e.sourceFile ?? ''}:${e.lineNumber})`);
		});
	});
	return errors;
}

/** A 2 × 2 PNG. */
export const png = Buffer.from(
	'iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAEklEQVR4nGP4z8DwnwEEGBgAAB7+A/2nLtDpAAAAAElFTkSuQmCC',
	'base64'
);

/** A context that looks like a phone (390 px wide, touch, a phone's user agent) with a user signed in. */
export async function phone(browser: Browser, baseURL: string, who = olga): Promise<{ context: BrowserContext; page: Page; api: Api }> {
	const context = await browser.newContext({
		baseURL,
		locale: 'en-US',
		timezoneId: 'Europe/Berlin',
		viewport: { width: 390, height: 844 },
		isMobile: true,
		hasTouch: true,
		userAgent:
			'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1'
	});
	const api = await signIn(context, baseURL, who);
	return { context, page: await context.newPage(), api };
}

/** A finger that goes over the screen, as the browser itself sees it. Chromium only. */
export async function swipe(page: Page, from: { x: number; y: number }, dx: number, dy = 0) {
	const cdp = await page.context().newCDPSession(page);
	const touch = (type: 'touchStart' | 'touchMove' | 'touchEnd', at?: { x: number; y: number }) =>
		cdp.send('Input.dispatchTouchEvent', { type, touchPoints: at ? [at] : [] });
	await touch('touchStart', from);
	const steps = 12;
	for (let i = 1; i <= steps; i++) {
		await touch('touchMove', { x: from.x + (dx * i) / steps, y: from.y + (dy * i) / steps });
		await page.waitForTimeout(12);
	}
	await touch('touchEnd');
	await cdp.detach();
	// What a gesture starts (a page, a scroll that snaps) shows a moment later.
	await page.waitForTimeout(500);
}

/** Somebody who has never been here: a new user with a browser of their own, no notifications, no picture. */
export async function newUser(browser: Browser, baseURL: string, firstName: string) {
	const key = uniqueKey();
	const who = { name: `${firstName} ${key}`, email: `${firstName.toLowerCase()}.${key.toLowerCase()}@example.org` };
	const session = await secondUser(browser, baseURL, who);
	const id = (await session.api.get('/me')).id as number;
	return { ...session, ...who, id };
}

/** Lets the open page find a newer version on the server, without a deploy: call it before the page is opened … */
export const deploy = (page: Page) =>
	page.route('**/_app/version.json', (route) => route.fulfill({ json: { version: 'a newer one' } }));

/** … and this once it shows what it should: the app looks when it is woken up. Returns the button of the hint. */
export async function wake(page: Page): Promise<Locator> {
	await page.evaluate(() => {
		for (const value of ['hidden', 'visible']) {
			Object.defineProperty(document, 'visibilityState', { value, configurable: true });
			document.dispatchEvent(new Event('visibilitychange'));
		}
	});
	const button = page.getByRole('button', { name: 'Load it', includeHidden: true });
	await expect(button).toBeVisible();
	// It grows for a moment when it comes.
	await button.evaluate((el) => Promise.all(el.parentElement!.getAnimations().map((a) => a.finished)));
	return button;
}

/** What lies on top at the middle and near the edges of an element, where that is not the element itself. */
export const covered = (el: Locator): Promise<string[]> =>
	el.evaluate((node) => {
		const r = node.getBoundingClientRect();
		const x = r.x + r.width / 2;
		const y = r.y + r.height / 2;
		return [[x, y], [r.x + 8, y], [r.right - 8, y], [x, r.y + 2], [x, r.bottom - 2]]
			.map(([px, py]) => document.elementFromPoint(px, py))
			.filter((top) => !node.contains(top))
			.map((top) => top?.outerHTML.slice(0, 120) ?? 'nothing');
	});

/** The hint of a new version takes the tap at every point, and the tap loads the page again. */
export async function takesTheTap(page: Page, touch: boolean) {
	const button = await wake(page);
	expect(await covered(button)).toEqual([]);
	const box = (await button.boundingBox())!;
	if (touch) expect(box.height).toBeGreaterThanOrEqual(44);
	const url = page.url();
	const loaded = page.waitForEvent('load');
	// Where it is, not what it is: Playwright would refuse a covered button instead of missing it.
	const at = [box.x + box.width / 2, box.y + box.height / 2] as const;
	if (touch) await page.touchscreen.tap(...at);
	else await page.mouse.click(...at);
	await loaded;
	// What was open is not closed by the tap: it is there again.
	expect(page.url()).toBe(url);
}
