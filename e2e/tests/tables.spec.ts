import { expect, test, type Page } from '@playwright/test';
import { png, signIn, uniqueKey, watchForErrors } from './helpers';

// Wide tables: they scroll in their own box and never push the page, they can be scrolled with the
// keyboard, and on paper all their columns are there.

const remark = 'Only from November to March, and never higher than this, or the floor gets too warm';
const wide = (name: string) =>
	[
		`| ${name} | Setting | Menu | Factory | Ours | Unit | Range | Changed | By | Remark |`,
		'|---|---|---|--:|--:|---|---|---|---|---|',
		`| 1 | Vorlauftemperaturbegrenzung | Heating > Expert | 75 | 55 | °C | 25–90 | 12.03.2025 | Olga | ${remark} |`,
		`| 2 | Circulation pump | Hot water | on | off | – | – | 05.01.2026 | Jonas | /srv/backup/devices/heating/settings-2025-11-02.cfg |`
	].join('\n');
const facts = `| | |\n|---|---|\n| Model | Wärmepumpenaußeneinheit AW-9 |\n| Serial number | NW9K2204417700318845200917AABX |\n| Service | ${remark} |`;

const overflow = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

test('wide tables on a wiki page: phone, desktop, keyboard, editor and paper', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const word = uniqueKey().toLowerCase();
	const later = uniqueKey(); // of a project that does not exist yet
	const created = await api.post('/wiki/pages', {
		parent_path: '',
		title: `Tables ${word}`,
		body: `Text before.\n\nMore in ${later}-1.\n\n## Settings\n\n${wide('No.')}\n\n## Facts\n\n${facts}\n`
	});
	const region = page.getByRole('region', { name: /^Table: No\., Setting, Menu/ });
	const table = page.locator('.md-table').first();

	await test.step('at 360 px the table scrolls, the page does not', async () => {
		await page.setViewportSize({ width: 360, height: 740 });
		await page.goto(`/wiki/${created.path}`);
		await expect(region).toBeVisible();
		expect(await overflow(page)).toBeLessThanOrEqual(0);
		// The remark has room for words: far fewer lines than words.
		const lines = await region.getByRole('cell', { name: remark }).evaluate((td) => {
			const range = document.createRange();
			range.selectNodeContents(td);
			return new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size;
		});
		expect(lines).toBeLessThanOrEqual(5);
		// Two columns share the width of a phone without scrolling.
		await expect(page.getByRole('region', { name: /^Table/ })).toHaveCount(1);
	});

	await test.step('the keyboard scrolls it, the first column stays', async () => {
		await expect(table).toHaveAttribute('data-more', 'end');
		await region.focus();
		const first = page.getByRole('cell', { name: '1', exact: true });
		const before = (await first.boundingBox())!.x;
		await page.keyboard.press('ArrowRight');
		await page.keyboard.press('ArrowRight');
		await expect.poll(() => region.evaluate((el) => el.scrollLeft)).toBeGreaterThan(20);
		await expect(table).toHaveAttribute('data-more', 'start end');
		expect(Math.abs((await first.boundingBox())!.x - before)).toBeLessThanOrEqual(1);
	});

	await test.step('a new project makes its refs links; the table keeps its place and the focus', async () => {
		const link = page.getByRole('link', { name: `${later}-1` });
		await expect(link).toHaveCount(0);
		const before = await region.evaluate((el) => el.scrollLeft);
		await api.post('/projects', { key: later, name: `Later ${later}`, locale: 'en' });
		await expect(link).toBeVisible();
		await expect(region).toBeFocused();
		expect(await region.evaluate((el) => el.scrollLeft)).toBeGreaterThanOrEqual(before);
		await page.keyboard.press('ArrowRight');
		await expect.poll(() => region.evaluate((el) => el.scrollLeft)).toBeGreaterThan(before);
	});

	await test.step('on a large screen it goes beyond the text', async () => {
		await page.setViewportSize({ width: 1920, height: 1000 });
		const text = (await page.getByText('Text before.').boundingBox())!;
		await expect.poll(async () => (await table.boundingBox())!.width).toBeGreaterThan(text.width + 50);
		expect(await overflow(page)).toBeLessThanOrEqual(0);
	});

	await test.step('the editor shows the same columns', async () => {
		await page.goto(`/wiki/${created.path}?edit`);
		const editor = page.getByRole('textbox', { name: 'Text of the page' });
		await expect(editor.locator('.md-table').first()).toHaveAttribute('data-more', 'end');
		await expect(editor.locator('td').first()).toHaveCSS('position', 'sticky');
		// Typing in a cell saves that cell and nothing about widths.
		await editor.getByText('Circulation pump').click();
		await page.keyboard.press('End');
		await page.keyboard.type(' 2');
		await page.getByRole('main').getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page).toHaveURL(new RegExp(`/wiki/${created.path}$`));
		const { body } = await api.get(`/wiki/pages/${created.path}`);
		expect(body).toContain('Circulation pump 2');
		expect(body).toContain(facts);
	});

	await test.step('on paper every column is inside the sheet', async () => {
		await page.setViewportSize({ width: 390, height: 800 });
		await page.goto(`/wiki/_print?path=${created.path}`);
		await expect(table).toHaveClass(/wiki-landscape/);
		await page.emulateMedia({ media: 'print' });
		// What a landscape sheet of A4 has between its margins, and an upright one.
		for (const [index, mm] of [[0, 261], [1, 174]]) {
			await page.setViewportSize({ width: Math.floor((mm * 96) / 25.4), height: 800 });
			const beyond = await page.locator('.md-table').nth(index).evaluate((el) => {
				return el.querySelector('table')!.getBoundingClientRect().right - document.documentElement.clientWidth;
			});
			expect(beyond, `table ${index} beyond the sheet`).toBeLessThanOrEqual(1);
		}
	});
	expect(errors).toEqual([]);
});

test('pictures in a table do not move it when they arrive', async ({ page, context, baseURL }) => {
	const api = await signIn(context, baseURL!);
	const word = uniqueKey().toLowerCase();
	let release = () => {};
	const gate = new Promise<void>((done) => (release = done));
	await page.route('**/slow-picture.png', async (route) => {
		await gate;
		await route.fulfill({ contentType: 'image/png', body: png });
	});
	const created = await api.post('/wiki/pages', {
		parent_path: '',
		title: `Pictures ${word}`,
		body: '| Step | Picture | What to do |\n|---|---|---|\n| 1 | ![Filter](/slow-picture.png) | Take it out |\n'
	});
	await page.goto(`/wiki/${created.path}`);
	const table = page.locator('.md-table');
	const picture = table.locator('img');
	await expect(table).toBeVisible();
	const before = await table.locator('td').nth(1).boundingBox();
	release();
	await expect.poll(() => picture.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBe(2);
	expect(await table.locator('td').nth(1).boundingBox()).toEqual(before);
});
