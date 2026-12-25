import { expect, test, type BrowserContext, type Page } from '@playwright/test';
import { phone, secondUser, signIn, watchForErrors, type Api, type Project } from './helpers';

type Json = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any

// The shopping list without a connection (item 102): the service worker of the real build starts the app,
// the list and its ticks are kept on the device. Playwright takes only Chromium's service workers offline.
test.skip(({ browserName }) => browserName !== 'chromium', 'offline with a service worker: Chromium only');

const OFFLINE = 'Offline. It will catch up as soon as you have a connection again.';
const main = (page: Page) => page.getByRole('main');
const box = (page: Page, name: string) => main(page).getByRole('checkbox', { name: `${name}: in the cart` });

async function shoppingList(api: Api, project: Project, names: string[]) {
	const task = await api.task(project, 'Tile the bathroom');
	const ids: Record<string, number> = {};
	for (const name of names) ids[name] = (await api.post(`/tasks/${task.id}/shopping-items`, { name, unit_price_cents: 500 })).id;
	const state = async (name: string) => ((await api.get(`/tasks/${task.id}/shopping-items`)) as unknown as Json[]).find((i) => i.id === ids[name])?.state;
	return { task, ids, state };
}

/** Everything the app needs is on the device once its service worker has taken over. */
async function installed(page: Page) {
	await page.evaluate(async () => {
		await navigator.serviceWorker.ready;
		if (!navigator.serviceWorker.controller) await new Promise((r) => navigator.serviceWorker.addEventListener('controllerchange', r, { once: true }));
	});
}

const keptKeys = (page: Page) => page.evaluate(() => Object.keys(localStorage).filter((k) => k.startsWith('bee.kept')));

async function openList(page: Page, project: Project, first: string) {
	await page.goto(`/m/${project.key}/shopping`);
	await expect(box(page, first)).toBeVisible();
	await installed(page);
}

async function offline(context: BrowserContext, page: Page) {
	await context.setOffline(true);
	await expect(page.getByText(OFFLINE)).toBeVisible();
}

test('ticking in the cellar: kept over a new start, sent when there is a connection', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const errors = watchForErrors(page);
	const project = await api.project('Bath');
	const list = await shoppingList(api, project, ['Grout', 'Sponge', 'Trowel']);
	await openList(page, project, 'Grout');
	await offline(context, page);

	await box(page, 'Grout').click();
	await box(page, 'Sponge').click();
	await box(page, 'Sponge').click(); // a mistake
	await expect(box(page, 'Grout')).toBeChecked();
	await expect(box(page, 'Sponge')).not.toBeChecked();
	await expect(main(page)).toContainText('€10.00');

	await test.step('the app is opened again, still without a connection', async () => {
		await page.reload();
		await expect(box(page, 'Trowel')).toBeVisible();
		await expect(page.getByText(OFFLINE)).toBeVisible();
		await expect(main(page)).toContainText('€10.00');
		await page.getByRole('button', { name: /^Bought/ }).click();
		await expect(box(page, 'Grout')).toBeChecked();
		await box(page, 'Trowel').click();
		expect(await list.state('Grout')).toBe('open');
	});

	await test.step('back in reach', async () => {
		await context.setOffline(false);
		await expect.poll(() => list.state('Grout')).toBe('bought');
		await expect.poll(() => list.state('Trowel')).toBe('bought');
		expect(await list.state('Sponge')).toBe('open');
		await expect(page.getByText(OFFLINE)).toHaveCount(0);
		await expect(box(page, 'Trowel')).toBeChecked();
	});
	expect(errors).toEqual([]);
	await context.close();
});

test('two people, one of them without a connection: the later change counts', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const other = await secondUser(browser, baseURL!);
	const project = await api.project('Bath', [await other.api.userId('jonas@example.org')]);
	const list = await shoppingList(api, project, ['Grout', 'Sponge', 'Trowel', 'Bucket']);
	await openList(page, project, 'Grout');
	await offline(context, page);

	const set = (name: string, data: Json) => other.api.patch(`/shopping-items/${list.ids[name]}`, data);
	await set('Grout', { state: 'ordered' }); // before the tick: the tick counts
	await page.waitForTimeout(1500); // the clocks are compared to the second
	for (const name of ['Grout', 'Sponge', 'Trowel', 'Bucket']) await box(page, name).click();
	await page.waitForTimeout(1500);
	await set('Sponge', { state: 'ordered' }); // after it
	await set('Trowel', { unit_price_cents: 900 }); // something else than its state
	await other.api.delete(`/shopping-items/${list.ids['Bucket']}`);

	await other.page.goto(`/p/${project.key}/shopping`);
	await expect(other.page.getByRole('checkbox', { name: 'Grout: bought' })).toHaveCount(0); // ordered, not to buy
	await context.setOffline(false);

	const notice = main(page).getByRole('alert');
	await expect(notice).toContainText('Somebody changed “Sponge” after you');
	await expect(notice).toContainText('“Bucket” is no longer on the list');
	await expect(notice).not.toContainText('Trowel');
	await expect.poll(() => list.state('Grout')).toBe('bought');
	expect(await list.state('Trowel')).toBe('bought');
	expect(await list.state('Sponge')).toBe('ordered');
	// The other one sees it at once.
	await other.page.goto(`/p/${project.key}/shopping?state=bought`);
	await expect(other.page.getByRole('main')).toContainText('Grout');
	// It stays until it was seen.
	await page.reload();
	await expect(notice).toContainText('Bucket');
	await notice.getByRole('button', { name: 'Dismiss' }).click();
	await expect(notice).toHaveCount(0);
	await context.close();
	await other.context.close();
});

test('a line that hangs: the server is away, not the network', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	test.setTimeout(45_000);
	const project = await api.project('Bath');
	const list = await shoppingList(api, project, ['Grout']);
	await openList(page, project, 'Grout');
	await context.route('**/shopping-items/*', (r) => r.fulfill({ status: 502, body: 'Bad gateway' }));
	await box(page, 'Grout').click();
	await expect(box(page, 'Grout')).toBeChecked();
	await expect(page.getByText(OFFLINE)).toBeVisible();
	expect(await list.state('Grout')).toBe('open');
	await context.unroute('**/shopping-items/*');
	// Nothing tells that it is better: the app tries by itself.
	await expect.poll(() => list.state('Grout'), { timeout: 20_000 }).toBe('bought');
	await expect(page.getByText(OFFLINE)).toHaveCount(0);
	await context.close();
});

test('everything else says that there is no connection, and leads to the list', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const errors = watchForErrors(page);
	const project = await api.project('Bath');
	await shoppingList(api, project, ['Grout']);
	await openList(page, project, 'Grout');
	await context.setOffline(true);
	for (const path of [`/m/${project.key}/todo`, '/wiki', '/settings']) {
		await page.goto(path);
		await expect(main(page).getByRole('heading', { name: 'No connection' })).toBeVisible();
	}
	await main(page).getByRole('link', { name: `Shopping: ${project.name}` }).click();
	await expect(box(page, 'Grout')).toBeVisible();
	// The shortcut on the icon of the installed app.
	await page.goto('/m?to=shopping');
	await expect(box(page, 'Grout')).toBeVisible();
	// The rest comes back by itself.
	await page.goto(`/m/${project.key}/todo`);
	await expect(main(page).getByRole('heading', { name: 'No connection' })).toBeVisible();
	await context.setOffline(false);
	await expect(main(page).getByRole('heading', { name: 'Tile the bathroom' })).toBeVisible();
	expect(errors).toEqual([]);
	await context.close();
});

test('signing out removes what was kept; the service worker keeps no data', async ({ browser, baseURL }) => {
	const context = await browser.newContext({ baseURL, locale: 'en-US', viewport: { width: 1440, height: 900 } });
	const api = await signIn(context, baseURL!);
	const page = await context.newPage();
	const project = await api.project('Bath');
	const list = await shoppingList(api, project, ['Grout']);
	await page.goto(`/p/${project.key}/shopping`);
	const tick = page.getByRole('checkbox', { name: 'Grout: bought' });
	await expect(tick).toBeVisible();
	await installed(page);
	expect((await keptKeys(page)).length).toBeGreaterThan(3);
	const cached = await page.evaluate(async () => {
		const urls: string[] = [];
		for (const name of await caches.keys()) for (const r of await (await caches.open(name)).keys()) urls.push(new URL(r.url).pathname);
		return urls;
	});
	expect(cached.length).toBeGreaterThan(10);
	expect(cached.filter((u) => /^\/(api|auth)/.test(u))).toEqual([]);

	// The desktop's list works the same way.
	await offline(context, page);
	await tick.click();
	const account = page.getByRole('button', { name: /Account|Olga/ }).first();
	await account.click();
	await page.getByRole('menuitem', { name: 'Sign out', exact: true }).click();
	await expect(page.getByText('The server could not be reached')).toBeVisible();
	await context.setOffline(false);
	await expect.poll(() => list.state('Grout')).toBe('bought');
	await account.click();
	await page.getByRole('menuitem', { name: 'Sign out', exact: true }).click();
	await expect(page).toHaveURL(/\/login/);
	expect(await keptKeys(page)).toEqual([]);
	await context.close();
});
