import { devices, expect, test } from '@playwright/test';
import { signIn, uniqueKey, watchForErrors } from './helpers';

test('a wiki page created through the API is found by the search', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const word = `Zisterne${uniqueKey().toLowerCase()}`;
	const created = await api.post('/wiki/pages', {
		parent_path: '',
		title: `Water ${word}`,
		body: 'The rain water tank holds 4000 litres. The pump is serviced every spring.'
	});
	expect((await api.get(`/wiki/search?q=${word}`) as unknown as { path: string }[])[0].path).toBe(created.path);

	await page.goto('/');
	await page.getByRole('button', { name: /Search or jump to/ }).click();
	const palette = page.getByRole('dialog', { name: 'Search and commands' });
	// The beginning of the word is enough.
	await palette.getByRole('combobox').fill(word.slice(0, -2));
	const hit = palette.getByRole('group', { name: 'Wiki' }).getByRole('option', { name: new RegExp(word) });
	await expect(hit).toBeVisible();
	await hit.click();
	await expect(page).toHaveURL(new RegExp(`/wiki/${created.path}$`));
	expect(errors).toEqual([]);
});

// The demo data of `beeproject seed` (the server of these tests starts with it): every view of a
// project opens with it, without an error in the page and without anything the
// Content-Security-Policy refuses.
test('the seeded projects open in every view', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	await signIn(context, baseURL!);
	await page.goto('/');
	for (const name of ['Bad renovieren', 'Garten 2027', 'Hochzeit Pia & Tom']) {
		await expect(page.getByRole('main').getByRole('heading', { name })).toBeVisible();
	}
	const views: [string, string][] = [
		['board', 'Board'],
		['todo', 'Up next'],
		['timeline', 'Timeline'],
		['graph', 'Dependencies'],
		['shopping', 'Shopping'],
		['decisions', 'Decisions'],
		['contractors', 'Service providers'],
		['settings', 'Project settings']
	];
	for (const [path, heading] of views) {
		await page.goto(`/p/BAD/${path}`);
		await expect(page.getByRole('heading', { level: 1, name: heading }), path).toBeVisible();
		await expect(page.getByRole('main')).toContainText(/\S/);
	}
	// A task with everything on it: table, picture in a comment, bookings, decisions, subtasks.
	await page.goto('/p/BAD/board?task=BAD-2');
	const panel = page.getByRole('dialog', { name: 'Task details' });
	await expect(panel.getByRole('heading', { name: 'Rohinstallation Sanitär' })).toBeVisible();
	const picture = panel.getByRole('img', { name: 'grundriss-bad.png' });
	await picture.scrollIntoViewIfNeeded(); // pictures load lazily; Firefox waits until they are near
	await expect.poll(() => picture.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBeGreaterThan(0);
	// The profile pictures of the seed are served.
	const avatar = page.getByRole('banner').getByRole('button', { name: 'Account' }).getByRole('img');
	await expect.poll(() => avatar.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBeGreaterThan(0);
	await page.goto('/wiki');
	await expect(page.getByRole('main')).toContainText(/\S/);
	expect(errors).toEqual([]);
});

// The phone layout in short: a phone is sent to it, it shows the demo data, and the installable app's
// service worker starts under the Content-Security-Policy. Its screens are tested in the second part.
test('a phone gets the phone layout and the service worker', async ({ browser, baseURL }) => {
	const context = await browser.newContext({ ...devices['iPhone 13'], baseURL, locale: 'en-US' });
	const page = await context.newPage();
	const errors = watchForErrors(page);
	await signIn(context, baseURL!);
	await page.goto('/p/BAD/todo');
	await expect(page).toHaveURL(/\/m\/BAD\/todo/);
	await expect(page.getByText('Duschablauf in den Estrich setzen').first()).toBeVisible();
	const scope = await page.evaluate(async () => (await navigator.serviceWorker.ready).scope);
	expect(scope).toBe(`${baseURL}/`);
	expect(errors).toEqual([]);
	await context.close();
});
