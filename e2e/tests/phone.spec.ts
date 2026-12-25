import { expect, test, type Locator, type Page } from '@playwright/test';
import { newUser, phone, signIn, swipe, uniqueKey, watchForErrors } from './helpers';

type Json = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any

// The phone layout (D-17, D-33): its own screens under /m/…, on a 390 px wide touch device. The areas are
// tabs at the bottom, the views of a project a bar at the top.

const areas = (page: Page) => page.getByRole('list', { name: 'Main areas' });
const views = (page: Page) => page.getByRole('navigation', { name: /^Views of/ });
const current = (nav: Locator) => nav.locator('[aria-current="page"]');
/**
 * After turning the phone on its side: the areas stand at the left. The layout may replace the list just between finding
 * and measuring it, and `boundingBox()` is null then; an exception ends a poll, so no `!` in its callback (B-32).
 */
const lying = (page: Page) =>
	expect
		.poll(async () => {
			const rail = await areas(page).boundingBox();
			return rail && { x: rail.x, narrow: rail.width < 80 }; // upright it begins at the left edge, too
		}, 'the areas at the left')
		.toEqual({ x: 0, narrow: true });

test('on the phone: tick a task off, capture one, shopping, a decision', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const errors = watchForErrors(page);
	const project = await api.project('Hall');
	const lamp = await api.task(project, 'Hang the lamp', { priority: 'high' });
	const paint = await api.task(project, 'Paint the hall');
	const hook = await api.post(`/tasks/${lamp.id}/shopping-items`, { name: 'Lamp hook', quantity: 2, unit_price_cents: 350 });
	const decision = await api.post(`/tasks/${paint.id}/decisions`, { question: 'Which colour?', options: [{ title: 'White' }, { title: 'Sand' }] });
	const main = page.getByRole('main');

	await test.step('a phone lands in the phone layout; a task is ticked off', async () => {
		await page.goto(`/p/${project.key}/todo`);
		await expect(page).toHaveURL(new RegExp(`/m/${project.key}/todo`));
		const rows = main.getByRole('list').first().getByRole('article');
		await expect(rows).toHaveCount(2);
		await expect(rows.first().getByRole('heading')).toHaveText('Hang the lamp');
		await rows.first().getByRole('checkbox').click();
		await expect.poll(async () => (await api.get(`/tasks/${lamp.id}`)).status_id).toBe(project.status['Done']);
		await expect(main.getByRole('list').first().getByRole('heading', { name: 'Hang the lamp' })).toHaveCount(0);
	});

	await test.step('quick capture', async () => {
		await page.getByRole('button', { name: 'New task' }).click();
		const sheet = page.getByRole('dialog');
		const submit = sheet.locator('button[type="submit"]').or(sheet.getByRole('button', { name: 'Add task' })).first();
		await expect(submit).toBeDisabled();
		await sheet.getByRole('textbox').first().fill('Fix the dripping tap');
		await submit.click();
		await expect
			.poll(async () => ((await api.get(`/projects/${project.id}/tasks`)) as unknown as Json[]).map((t) => t.title))
			.toContain('Fix the dripping tap');
		await page.keyboard.press('Escape');
		await expect(main.getByRole('heading', { name: 'Fix the dripping tap' })).toBeVisible();
	});

	await test.step('shopping: into the cart', async () => {
		await views(page).getByRole('link', { name: 'Shopping' }).tap();
		await expect(main).toContainText('€7.00');
		await main.getByRole('checkbox').first().click();
		await expect.poll(async () => ((await api.get(`/tasks/${lamp.id}/shopping-items`)) as unknown as Json[]).find((i) => i.id === hook.id)!.state).toBe('bought');
	});

	await test.step('a decision', async () => {
		await views(page).getByRole('link', { name: 'Decide , 1 open' }).tap();
		const card = main.getByRole('article');
		await expect(card.getByRole('heading')).toHaveText('Which colour?');
		const decide = main.getByRole('button', { name: 'Decide' });
		await expect(decide).toBeDisabled();
		await card.getByText('Sand', { exact: true }).click();
		await decide.click();
		await expect
			.poll(async () => ((await api.get(`/tasks/${paint.id}/decisions`)) as unknown as Json[]).find((d) => d.id === decision.id))
			.toMatchObject({ state: 'decided', chosen_option_id: decision.options[1].id });
	});

	// Nothing is wider than the screen.
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	expect(errors).toEqual([]);
	await context.close();
});

test('the board on the phone: columns as tabs, subtasks, moving a card', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const errors = watchForErrors(page);
	const project = await api.project('Phone board');
	const parent = await api.task(project, 'Paint the hall');
	const sub = await api.task(project, 'Buy paint', { parent_id: parent.id });
	const other = await api.task(project, 'Hang the lamp');
	const main = page.getByRole('main');

	await page.goto(`/m/${project.key}/board`);
	const columns = main.getByRole('tablist').getByRole('tab');
	await expect(columns).toHaveCount(5);
	// It opens on the first column that has something in it.
	await expect(columns.nth(2)).toHaveAttribute('aria-selected', 'true');
	const ready = main.getByRole('tabpanel').nth(2);
	// Subtasks as cards of their own (the default): their task has none.
	await expect(ready.locator(`a[href$="task=${sub.ref}"]`)).toBeVisible();
	await expect(ready.getByText('Paint the hall: Buy paint')).toBeVisible();
	await expect(ready.locator(`a[href$="task=${parent.ref}"]`)).toHaveCount(0);
	// The sheet of a card stands in for the task's card: one more subtask, and the way to the task.
	await ready.getByRole('button', { name: 'Move Paint the hall: Buy paint' }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Add another subtask' }).click();
	const sheet = page.getByRole('dialog', { name: 'New subtask' });
	await expect(sheet).toContainText('Belongs to “Paint the hall”');
	await sheet.getByRole('textbox').fill('Buy brushes');
	await sheet.getByRole('button', { name: 'Add subtask' }).click();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	// It starts in the first column, and the board goes there.
	await expect(main.getByRole('tabpanel').nth(0).getByText('Paint the hall: Buy brushes')).toBeVisible();
	await expect(columns.nth(0)).toHaveAttribute('aria-selected', 'true');
	const { subtasks } = await api.get(`/tasks/${parent.id}`);
	expect(subtasks).toHaveLength(2);
	await api.patch(`/tasks/${subtasks[1].id}`, { status_id: project.status['Ready'] });
	await columns.nth(2).click();
	await expect(ready.getByText('Paint the hall: Buy brushes')).toBeVisible();
	await ready.getByRole('button', { name: 'Move Paint the hall: Buy paint' }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Go to “Paint the hall”' }).click();
	await expect(page).toHaveURL(new RegExp(`task=${parent.ref}`));
	await page.goto(`/m/${project.key}/board`);

	// On the card: ticked off right there.
	const mode = main.getByRole('button', { name: /^Show subtasks/ });
	await mode.click();
	await page.getByRole('dialog').getByRole('radio').nth(1).click();
	await expect(page.getByRole('dialog')).toBeHidden();
	const rows = ready.getByRole('list', { name: new RegExp(parent.ref) });
	const first = rows.getByRole('checkbox').first();
	await first.click();
	await expect.poll(async () => (await api.get(`/tasks/${sub.id}`)).status_id).toBe(project.status['Done']);
	// The task goes to "In Progress" with it, and the board says so.
	await expect(page.getByText('“Paint the hall” is now in “In Progress”')).toBeVisible();
	await expect(rows).toHaveCount(0);
	await page.getByRole('button', { name: 'Undo' }).click();
	await expect.poll(async () => (await api.get(`/tasks/${sub.id}`)).status_id).toBe(project.status['Ready']);
	await expect(rows).toHaveCount(1);

	// Off.
	await mode.click();
	await page.getByRole('dialog').getByRole('radio').nth(2).click();
	await expect(page.getByRole('dialog')).toBeHidden();
	await expect(ready.locator(`a[href$="task=${sub.ref}"]`)).toHaveCount(0);

	// Moving a card goes through a sheet instead of dragging.
	await ready.getByRole('button', { name: 'Move Hang the lamp' }).click();
	await page.getByRole('dialog').getByRole('listitem').nth(3).getByRole('button').click();
	await expect.poll(async () => (await api.get(`/tasks/${other.id}`)).status_id).toBe(project.status['In Progress']);
	await columns.nth(3).click();
	await expect(main.getByRole('tabpanel').nth(3).locator(`a[href$="task=${other.ref}"]`)).toBeVisible();
	// The sheet also leads to the order of the task's steps (item 58).
	await columns.nth(2).click();
	await ready.getByRole('button', { name: 'Move Paint the hall' }).click();
	await page.getByRole('dialog').getByRole('link', { name: 'See dependencies' }).click();
	await expect(page).toHaveURL(new RegExp(`/m/${project.key}/graph\\?focus=${parent.ref}`));
	await expect(main.locator(`a[data-node="${sub.id}"]`)).toBeVisible();
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	expect(errors).toEqual([]);
	await context.close();
});

// B-14: the board ended on the column of an earlier tap, or took one it only passed for the one on screen.
for (const reducedMotion of ['no-preference', 'reduce'] as const) {
	test(`the board on the phone: the last tap on a column's name wins (motion: ${reducedMotion})`, async ({ browser, baseURL }) => {
		const { context, page, api } = await phone(browser, baseURL!);
		await page.emulateMedia({ reducedMotion });
		const project = await api.project('Quick taps');
		for (const status of ['Idea', 'Ready', 'In Progress', 'Done']) {
			await api.task(project, `Card in ${status}`, { status_id: project.status[status] });
		}
		await page.goto(`/m/${project.key}/board`);
		const main = page.getByRole('main');
		const names = main.getByRole('tab');
		const columns = main.getByRole('tabpanel', { includeHidden: true });
		await expect(names.nth(3)).toHaveAttribute('aria-selected', 'true');

		/** Taps the names with a pause between them, in the page: Playwright itself would wait until they stand still. */
		const taps = (list: number[], pause: number) =>
			names.evaluateAll(
				async (els, { list, pause }) => {
					for (const [n, i] of list.entries()) {
						if (n) await new Promise((r) => setTimeout(r, pause));
						(els[i] as HTMLElement).click();
					}
				},
				{ list, pause }
			);
		/** The board stands still, and name, column and what can be used agree. */
		async function settledOn(index: number) {
			const state = () =>
				columns.evaluateAll(async (els) => {
					const pager = els[0].parentElement!;
					const seen = () => pager.scrollLeft / pager.clientWidth;
					const before = seen();
					await new Promise((r) => setTimeout(r, 400));
					return {
						still: before === seen(),
						column: Math.round(seen() * 100) / 100,
						usable: els.flatMap((el, i) => ((el as HTMLElement).inert ? [] : [i])),
						name: [...document.querySelectorAll('main [role=tab]')].findIndex((t) => t.getAttribute('aria-selected') === 'true')
					};
				});
			await expect.poll(state).toEqual({ still: true, column: index, usable: [index], name: index });
		}

		await test.step('taps in quick succession', async () => {
			for (const pause of [0, 60, 150, 300]) {
				await taps([3, 2], pause);
				await settledOn(2);
				await taps([4, 0, 3], pause);
				await settledOn(3);
			}
		});

		await test.step('the phone is busy right after the tap', async () => {
			// The board was put right while it still glided, went too far and stayed there (B-29).
			for (const [from, to] of [[3, 2], [2, 3], [4, 1]]) {
				await taps([from], 0);
				await settledOn(from);
				await names.nth(to).evaluate(async (name) => {
					(name as HTMLElement).click();
					// Two frames: the glide is under way in the browser, and the page has not heard of it yet.
					for (let i = 0; i < 2; i++) await new Promise((r) => requestAnimationFrame(r));
					for (const end = performance.now() + 300; performance.now() < end; );
				});
				await settledOn(to);
			}
		});

		await test.step('a column on the way is not the one on screen', async () => {
			await taps([0], 0);
			await settledOn(0);
			const seen = await names.evaluateAll(async (els) => {
				const seen = new Set<number>();
				(els[4] as HTMLElement).click();
				for (const end = performance.now() + 900; performance.now() < end; ) {
					await new Promise((r) => requestAnimationFrame(r));
					seen.add(els.findIndex((t) => t.getAttribute('aria-selected') === 'true'));
				}
				return [...seen];
			});
			expect(seen).toEqual([4]);
		});

		await test.step('something else scrolls on the way', async () => {
			// Both in the page, or on a slow machine the jump comes after the board has arrived, and then it counts.
			await names.evaluateAll(async (els) => {
				const pager = document.querySelector('main [role=tabpanel]')!.parentElement!;
				for (const i of [3, 2]) {
					(els[i] as HTMLElement).click();
					await new Promise((r) => setTimeout(r, 80));
				}
				pager.scrollTo({ left: 3 * pager.clientWidth, behavior: 'instant' });
			});
			await settledOn(2);
			await page.getByRole('button', { name: 'Move Card in Ready' }).click();
			await page.keyboard.press('Escape');
			await expect(page.getByRole('dialog')).toBeHidden();
		});

		await test.step('by hand: the board stays where it was moved to, also on the way', async () => {
			await page.mouse.move(195, 500);
			await page.mouse.wheel(390, 0);
			await settledOn(3);
			// A tap, the wheel while the board glides, and a jump as the glide ends: the tap no longer counts, or the board
			// would return to its column. Not a jump in the middle of the glide: Chromium adds the way the glide has
			// already made to it, on any page, so where that ends depends on how fast the machine is (B-29).
			await names.first().evaluate(async (name) => {
				const pager = document.querySelector('main [role=tabpanel]')!.parentElement!;
				const ended = new Promise((r) => pager.addEventListener('scrollend', r, { once: true }));
				(name as HTMLElement).click();
				pager.dispatchEvent(new WheelEvent('wheel', { deltaX: 1, bubbles: true }));
				await ended;
				pager.scrollTo({ left: 2 * pager.clientWidth, behavior: 'instant' });
			});
			await settledOn(2);
		});

		await test.step('"+" puts the task into the column that was tapped last', async () => {
			await taps([4, 0], 60);
			await page.getByRole('button', { name: 'New task' }).click();
			const sheet = page.getByRole('dialog');
			await sheet.getByRole('textbox').first().fill('Written down in a hurry');
			await sheet.getByRole('button', { name: 'Add task' }).click();
			await expect(columns.first().getByText('Written down in a hurry')).toBeVisible();
			await settledOn(0);
		});
		await context.close();
	});
}

test('the wiki on the phone: find a page, read it, fix a line, all inside the phone layout', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const errors = watchForErrors(page);
	const project = await api.project('Phone wiki');
	const task = await api.task(project, 'Order a new sieve');
	const word = uniqueKey().toLowerCase();
	const kitchen = await api.post('/wiki/pages', { parent_path: '', title: `Kitchen ${word}`, body: 'What stands in the kitchen.' });
	const filler = Array.from({ length: 30 }, (_, i) => `Paragraph ${i + 1} of the manual.`).join('\n\n');
	const dish = await api.post('/wiki/pages', {
		parent_path: kitchen.path,
		title: `Dishwasher ${word}`,
		body: `Bought in 2023.\n\n${filler}\n\n## Clean the sieve\n\nOnce a month.\n\nSee ${task.ref}.\n\n${filler}`
	});
	const main = page.getByRole('main');
	const tabs = areas(page);

	await test.step('the wiki has a tab, and the tabs stay', async () => {
		await page.goto(`/m/${project.key}/todo`);
		await tabs.getByRole('link', { name: 'Wiki' }).tap();
		await expect(page).toHaveURL(/\/wiki$/);
		await expect(current(tabs)).toHaveText('Wiki');
		await expect(tabs.getByRole('link').first()).toHaveAttribute('href', `/m/${project.key}/todo`);
	});

	await test.step('a page is found in the tree and by searching', async () => {
		await page.getByRole('button', { name: 'All pages' }).tap();
		const drawer = page.getByRole('dialog', { name: 'All pages' });
		// Nothing has to be unfolded first.
		await expect(drawer.getByRole('button', { name: `Hide subpages of Kitchen ${word}` })).toBeVisible();
		await drawer.getByRole('link', { name: `Dishwasher ${word}` }).tap();
		await expect(drawer).toBeHidden();
		await expect(main.getByRole('heading', { level: 1 })).toHaveText(`Dishwasher ${word}`);

		await page.getByRole('link', { name: 'Search the wiki' }).tap();
		await main.getByRole('searchbox').fill(`dishwasher ${word}`);
		await main.locator(`a[data-hit][href="/wiki/${dish.path}"]`).tap();
		await expect(main.getByRole('heading', { level: 1 })).toHaveText(`Dishwasher ${word}`);
		await expect(tabs).toBeVisible();
	});

	await test.step('the pencil opens the editor where one was reading; saving leads back there', async () => {
		const sieve = main.getByRole('heading', { name: 'Clean the sieve' });
		await sieve.evaluate((el) => el.scrollIntoView());
		await page.getByRole('button', { name: 'Edit', exact: true }).tap();
		const text = main.getByRole('textbox', { name: 'Text of the page' });
		const line = text.getByText('Once a month.');
		await expect(line).toBeInViewport();
		await line.tap();
		// The keyboard is up: the tabs make room.
		await expect(tabs).toBeHidden();
		await page.keyboard.press('End');
		await page.keyboard.type(' With the old toothbrush.');
		await main.getByRole('button', { name: 'Save', exact: true }).tap();
		await expect(page).toHaveURL(new RegExp(`/wiki/${dish.path}$`));
		await expect(main.getByText('Once a month. With the old toothbrush.')).toBeInViewport();
		await expect(tabs).toBeVisible();
		expect((await api.get(`/wiki/pages/${dish.path}`)).body).toContain('Once a month. With the old toothbrush.\n\nSee ');
	});

	await test.step('a task named in the page opens over it; closing leads back to the page', async () => {
		await main.getByRole('link', { name: task.ref }).tap();
		const details = page.getByRole('dialog', { name: 'Task details' });
		await expect(details.getByRole('textbox', { name: 'Title' })).toHaveValue('Order a new sieve');
		await details.getByRole('button', { name: 'Close' }).first().tap();
		await expect(page).toHaveURL(new RegExp(`/wiki/${dish.path}$`));
	});

	await test.step('and back to the project with the same thumb', async () => {
		await tabs.getByRole('link').first().tap();
		await expect(page).toHaveURL(new RegExp(`/m/${project.key}/todo`));
		await expect(main.getByRole('heading', { name: 'Order a new sieve' })).toBeVisible();
	});

	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	expect(errors).toEqual([]);
	await context.close();
});

test('the areas and the views: one finds back to where one was', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const errors = watchForErrors(page);
	const project = await api.project('Areas');
	const other = await api.project('Other');
	const task = await api.task(project, 'Paint the hall');
	const wiki = await api.post('/wiki/pages', { parent_path: '', title: `Areas ${project.key}`, body: 'About paint.' });
	const main = page.getByRole('main');
	const tabs = areas(page);

	await test.step('every view is in the bar; the current one is seen whole, and that it goes on', async () => {
		await page.goto(`/m/${project.key}`);
		await expect(page).toHaveURL(new RegExp(`/m/${project.key}/todo$`));
		const names = ['To do', 'Board', 'Shopping', 'Decide', 'Timeline', 'Dependencies', 'Service providers'];
		await expect(views(page).getByRole('link')).toHaveText(names.map((n) => new RegExp(n)));
		for (const name of names) {
			const link = views(page).getByRole('link', { name });
			await link.tap();
			await expect(link).toHaveAttribute('aria-current', 'page');
			await expect(link).toBeInViewport({ ratio: 0.99 });
			await expect(current(tabs)).toHaveText('Project');
		}
		await views(page).getByRole('link', { name: 'Shopping' }).tap();
		await expect(page).toHaveURL(/\/shopping$/);
	});

	await test.step('each project comes back in its view, each area at its page', async () => {
		await page.getByRole('button', { name: /^Switch project/ }).tap();
		await page.getByRole('dialog').getByRole('link', { name: other.name }).tap();
		await expect(page).toHaveURL(new RegExp(`/m/${other.key}/todo$`));
		await page.getByRole('button', { name: /^Switch project/ }).tap();
		await page.getByRole('dialog').getByRole('link', { name: project.name }).tap();
		await expect(page).toHaveURL(new RegExp(`/m/${project.key}/shopping$`));

		await page.goto(`/wiki/${wiki.path}`);
		await expect(main.getByRole('heading', { level: 1 })).toHaveText(wiki.title);
		await tabs.getByRole('link', { name: 'Project' }).tap();
		await expect(page).toHaveURL(new RegExp(`/m/${project.key}/shopping$`));
		await tabs.getByRole('link', { name: 'Wiki' }).tap();
		await expect(page).toHaveURL(new RegExp(`/wiki/${wiki.path}$`));
		// A second tap leads to the front page of the wiki, "back" to the page again.
		await tabs.getByRole('link', { name: 'Wiki' }).tap();
		await expect(page).toHaveURL(/\/wiki$/);
		await page.goBack();
		await expect(page).toHaveURL(new RegExp(`/wiki/${wiki.path}$`));
	});

	await test.step('the app starts where it was left; the shortcuts of its icon and links lead where they say', async () => {
		await expect(main.getByRole('heading', { level: 1 })).toHaveText(wiki.title);
		await page.goto('/');
		await expect(page).toHaveURL(new RegExp(`/wiki/${wiki.path}$`));
		await page.goto('/m?to=todo');
		await expect(page).toHaveURL(new RegExp(`/m/${project.key}/todo$`));
		await page.goto('/m?to=shopping');
		await expect(page).toHaveURL(new RegExp(`/m/${project.key}/shopping$`));
		// A link to a task is not a view one has chosen.
		await page.goto(`/t/${task.ref}`);
		await expect(page.getByRole('dialog', { name: 'Task details' })).toBeVisible();
		await page.goto('/');
		await expect(page).toHaveURL(new RegExp(`/m/${project.key}/shopping$`));
		// The address book is a tab inside a view; its link opens it.
		await page.goto(`/m/${project.key}/contractors?view=book`);
		await expect(current(views(page))).toHaveText(/Service providers/);
		await expect(main.getByRole('tab', { name: 'Address book' })).toHaveAttribute('aria-selected', 'true');
		// A page that is gone is not where the tab leads.
		await page.goto(`/wiki/${wiki.path}`);
		await expect(main.getByRole('heading', { level: 1 })).toHaveText(wiki.title);
		await api.delete(`/wiki/pages/${wiki.path}`);
		await page.reload();
		await tabs.getByRole('link', { name: 'Project' }).tap();
		await expect(tabs.getByRole('link', { name: 'Wiki' })).toHaveAttribute('href', '/wiki');
	});

	await test.step('"More" has the rest', async () => {
		await tabs.getByRole('link', { name: /^More/ }).tap();
		for (const name of [/^Notifications/, /^Your settings/, /^Project settings/, /^Overview and archive/, /^Licences/])
			await expect(main.getByRole('link', { name })).toBeVisible();
		await main.getByRole('link', { name: /^Project settings/ }).tap();
		await expect(page).toHaveURL(new RegExp(`/m/${project.key}/settings$`));
		await expect(current(tabs)).toHaveText(/More/);
		await expect(views(page)).toHaveCount(0);
		await tabs.getByRole('link', { name: /^More/ }).tap();
		await expect(page).toHaveURL(new RegExp(`/m/${project.key}/more$`));
	});
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	expect(errors).toEqual([]);
	await context.close();
});

test('on its side: the areas at the left, two or three columns on the board', async ({ browser, baseURL, browserName }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const errors = watchForErrors(page);
	const project = await api.project('Turned');
	const lamp = await api.task(project, 'Hang the lamp');
	await api.task(project, 'Paint the hall', { status_id: project.status['Idea'] });
	const main = page.getByRole('main');
	const box = async (what: Locator) => (await what.boundingBox())!;
	/** The names of the columns one sees whole. */
	const seen = () =>
		main.locator('[id^="column-"]:not([id^="column-tab-"])').evaluateAll((all) => {
			const room = document.getElementById('main')?.getBoundingClientRect();
			if (!room) return []; // nothing is drawn yet
			return all
				.filter((c) => {
					const r = c.getBoundingClientRect();
					return r.left >= room.left - 1 && r.right <= room.right + 1;
				})
				.map((c) => document.getElementById(c.getAttribute('aria-labelledby')!)!.innerText.replace(/\s*\d+$/, ''));
		});

	await page.goto(`/m/${project.key}/board`);
	await expect.poll(seen).toEqual(['Ready']);
	const tabs = await box(areas(page));
	expect(tabs.y).toBeGreaterThan(700);

	await test.step('turned while the page is open', async () => {
		await page.setViewportSize({ width: 844, height: 390 });
		await lying(page);
		await expect.poll(seen).toEqual(['Ready', 'In Progress', 'Done']);
		const rail = await box(areas(page));
		expect(rail.x).toBe(0);
		expect(rail.width).toBeLessThan(80);
		expect((await box(main)).x).toBeGreaterThanOrEqual(rail.width);
		await expect(current(areas(page))).toHaveText('Project');
		// The project and its views share one line.
		expect((await box(main)).y).toBeLessThan(60);
		await page.setViewportSize({ width: 667, height: 375 });
		await expect.poll(seen).toEqual(['Ready', 'In Progress']);
	});

	if (browserName === 'chromium')
		await test.step('a swipe goes on by whole columns', async () => {
			await swipe(page, { x: 200, y: 300 }, 260);
			await expect.poll(seen).toEqual(['To be refined', 'Ready']);
			await swipe(page, { x: 600, y: 300 }, -260);
			await expect.poll(seen).toEqual(['Ready', 'In Progress']);
		});

	await test.step('a card moves through the sheet', async () => {
		await main.getByRole('button', { name: 'Move Hang the lamp' }).click();
		await page.getByRole('dialog').getByRole('button', { name: 'In Progress' }).click();
		await expect.poll(async () => (await api.get(`/tasks/${lamp.id}`)).status_id).toBe(project.status['In Progress']);
		await expect(main.getByRole('region', { name: 'In Progress' }).getByText('Hang the lamp')).toBeInViewport();
	});

	await test.step('the keyboard changes nothing about it, and upright all is as before', async () => {
		await page.getByRole('button', { name: 'New task' }).click();
		await page.getByRole('dialog').getByRole('textbox').focus();
		await page.setViewportSize({ width: 667, height: 190 });
		await expect(page.getByRole('dialog').getByRole('textbox')).toBeInViewport();
		await expect(page.getByRole('dialog').getByRole('button', { name: 'Add task' })).toBeInViewport({ ratio: 1 });
		await page.keyboard.press('Escape');
		await page.setViewportSize({ width: 390, height: 844 });
		await expect.poll(seen).toEqual(['Ready']);
		await expect.poll(() => areas(page).boundingBox()).toEqual(tabs);
		// Upright with the keyboard open the screen is wider than high.
		await page.getByRole('button', { name: 'New task' }).click();
		await page.getByRole('dialog').getByRole('textbox').focus();
		await page.setViewportSize({ width: 390, height: 350 });
		await expect(main.getByRole('tablist')).toBeAttached();
	});
	expect(errors).toEqual([]);
	await context.close();
});

test('on its side: the view gets the height, down to the edge of the screen', async ({ browser, baseURL, browserName }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const errors = watchForErrors(page);
	const project = await api.project('Low');
	const plants = `Plants ${uniqueKey()}`; // another run's card would be on the board of all projects, too
	const chain = [];
	for (const [i, title] of ['Clear', 'Pipes', 'Cables', 'Plaster', 'Tiles', 'Paint', 'Door', 'Lamp', 'Shelf', 'Mirror', 'Towels', plants].entries())
		chain.push(await api.task(project, title, { planned_start_date: `2027-01-${String(i + 1).padStart(2, '0')}`, due_date: `2027-01-${String(i + 4).padStart(2, '0')}` }));
	await api.post(`/tasks/${chain[1].id}/dependencies`, { blocked_by_id: chain[0].id });
	const second = await api.project('Lower');
	await api.task(second, 'Sweep', { due_date: '2027-01-20' });
	// The home indicator must not cost a strip of the page.
	if (browserName === 'chromium') {
		const cdp = await context.newCDPSession(page);
		await cdp.send('Emulation.setSafeAreaInsetsOverride', { insets: { bottom: 24 } });
	}
	const main = page.getByRole('main');
	const content = {
		board: main.locator('[id^="column-"] ul').last(),
		todo: main.getByRole('list').first(),
		timeline: main.locator('.tl-scroller'),
		graph: main.getByRole('region', { name: /^Dependency graph/ })
	};
	/** The part of the height below everything that is not the view itself, in percent. */
	const share = async (of: Locator, height: number) => ((height - ((await of.boundingBox())?.y ?? height)) / height) * 100;

	await page.goto(`/m/${project.key}/board`); // Firefox does not resize an empty page
	for (const [width, height] of [[844, 390], [1000, 460]]) {
		await page.setViewportSize({ width, height });
		for (const key of [project.key, 'all'])
			for (const [view, what] of Object.entries(content))
				await test.step(`${key === 'all' ? 'all projects' : 'one project'}, ${view}, ${width} × ${height}`, async () => {
					await page.goto(`/m/${key}/${view}`);
					await expect(what).toBeVisible();
					await expect.poll(() => share(what, height)).toBeGreaterThan(75);
					const box = (await main.boundingBox())!;
					expect(box.y + box.height).toBe(height);
					if (view === 'timeline' || view === 'graph') {
						const fills = (await what.boundingBox())!;
						expect(fills.y + fills.height).toBe(height);
					}
					if (view === 'timeline') {
						const head = (await main.locator('.tl-head').boundingBox())!;
						expect(head.height).toBeLessThanOrEqual(40);
						// For all projects the first rows on the screen are other tests' projects, with headings between.
						const rows = await main.locator('.tl-row, .tl-group').evaluateAll(
							(all, [top, bottom]) => all.map((r) => r.getBoundingClientRect()).filter((r) => r.top >= top - 1 && r.bottom <= bottom + 1).length,
							[head.y + head.height, height]
						);
						expect(rows).toBeGreaterThanOrEqual(key === 'all' ? 7 : 6);
					}
				});
	}

	await test.step('the projects are behind a button', async () => {
		await page.goto('/m/all/board');
		await main.getByRole('button', { name: 'Show projects' }).tap();
		const chip = page.getByRole('button', { name: `Show ${project.name}`, exact: true });
		await expect(chip).toHaveAttribute('aria-pressed', 'true');
		await chip.tap();
		await expect(chip).toHaveAttribute('aria-pressed', 'false');
		await expect(main.getByText(plants)).toHaveCount(0);
		await chip.tap();
	});

	await test.step('turned there and back it still ends at the edge', async () => {
		await page.goto(`/m/${project.key}/graph`);
		for (const [width, height] of [[390, 844], [844, 390], [390, 844], [844, 390]]) await page.setViewportSize({ width, height });
		await expect.poll(async () => { const b = await content.graph.boundingBox(); return b && b.y + b.height; }).toBe(390);
	});
	expect(errors).toEqual([]);
	await context.close();
});

test('on its side: the views react over their whole height, clear of the edge of the screen', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const project = await api.project('Edge');
	await api.task(project, 'Hang the lamp');
	await page.goto(`/m/${project.key}/board`);
	await expect(page.getByText('Hang the lamp')).toBeVisible();
	// Where a tap arrives, without going there.
	await page.evaluate(() => {
		const w = window as unknown as { tapped: (string | null)[] };
		w.tapped = [];
		document.addEventListener(
			'click',
			(e) => {
				w.tapped.push((e.target as Element).closest('a')?.getAttribute('href') ?? null);
				e.preventDefault();
				e.stopImmediatePropagation();
			},
			true
		);
	});
	const tapped = () => page.evaluate(() => (window as unknown as { tapped: (string | null)[] }).tapped.splice(0));

	for (const [width, height] of [[800, 360], [844, 390], [932, 430]])
		await test.step(`${width} × ${height}`, async () => {
			await page.setViewportSize({ width, height });
			await lying(page);
			const links = views(page).getByRole('link');
			await expect(links.first()).toBeVisible(); // all() does not wait, and no links would pass
			for (const link of await links.all()) {
				await link.scrollIntoViewIfNeeded();
				const href = await link.getAttribute('href');
				const box = (await link.boundingBox())!;
				expect(box.height).toBeGreaterThanOrEqual(44);
				// An iPhone keeps taps at the very edge for itself: the word one aims at stands below that.
				expect((await link.locator('[data-face]').boundingBox())!.y, `${href}: the word`).toBeGreaterThanOrEqual(16);
				const x = box.x + box.width / 2;
				for (const y of [box.y + 1, box.y + box.height / 2, box.y + box.height - 2]) {
					await page.touchscreen.tap(x, y);
					expect(await tapped(), `${href} at ${y}`).toEqual([href]);
				}
			}
			// What else stands at the top reacts from the edge on, too.
			for (const what of [page.getByRole('button', { name: /^Switch project/ }), page.getByRole('button', { name: 'Search', exact: true }), areas(page).getByRole('link').first()]) {
				const box = (await what.boundingBox())!;
				expect(box.y).toBeGreaterThanOrEqual(16);
				const hit = await what.evaluate((el, x) => [1, 24, 46].map((y) => el.contains(document.elementFromPoint(x, y))), box.x + box.width / 2);
				expect(hit).toEqual([true, true, true]);
			}
		});

	await test.step('a tap low in an entry goes there', async () => {
		await page.reload();
		const link = views(page).getByRole('link', { name: 'Shopping' });
		const box = (await link.boundingBox())!;
		await page.touchscreen.tap(box.x + box.width / 2, box.y + box.height - 2);
		await expect(page).toHaveURL(new RegExp(`/m/${project.key}/shopping$`));
	});
	await context.close();
});

test('a tablet stays in its layout while the keyboard is open', async ({ browser, baseURL }) => {
	const context = await browser.newContext({ baseURL, locale: 'en-US', viewport: { width: 1024, height: 768 }, isMobile: true, hasTouch: true });
	const api = await signIn(context, baseURL!);
	const page = await context.newPage();
	const project = await api.project('Tablet');
	await api.task(project, 'Hang the lamp');
	await page.goto(`/p/${project.key}/board`);
	await expect(page.getByText('Hang the lamp')).toBeVisible();
	await page.keyboard.press('Control+k');
	const field = page.getByRole('dialog').getByRole('combobox');
	await field.fill('Hang the lamp');
	await page.setViewportSize({ width: 1024, height: 400 });
	await page.getByRole('dialog').getByRole('option').filter({ hasText: project.key }).first().click();
	await expect(page).toHaveURL(new RegExp(`/p/${project.key}/.*task=`));
	await context.close();
});

test('somebody without a project has the areas, too', async ({ browser, baseURL }) => {
	const kim = await newUser(browser, baseURL!, 'Kim');
	const { context, page } = await phone(browser, baseURL!, { name: kim.name, email: kim.email });
	await page.goto('/');
	await expect(page).toHaveURL(/\/m$/);
	await areas(page).getByRole('link', { name: 'Wiki' }).tap();
	await expect(page).toHaveURL(/\/wiki$/);
	await areas(page).getByRole('link', { name: /^More/ }).tap();
	await page.getByRole('link', { name: /^Your settings/ }).tap();
	await page.getByRole('link', { name: 'Back' }).tap();
	await expect(page).toHaveURL(/\/m\/more$/);
	await expect(page.getByRole('button', { name: 'Sign out', exact: true })).toBeVisible();
	await context.close();
	await kim.context.close();
});

test("the timeline's controls fit upright, in both languages", async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const project = await api.project('Narrow');
	await api.task(project, 'Paint the hall', { due_date: '2030-06-01' });
	for (const [lang, legend] of [['de', 'Legende'], ['en', 'Legend']]) {
		await page.addInitScript((l) => localStorage.setItem('bee.locale', l), lang);
		for (const path of [`/m/${project.key}/timeline`, '/m/all/timeline']) {
			await page.goto(path);
			const button = page.getByRole('button', { name: legend, exact: true });
			for (const width of [412, 390, 360]) {
				await page.setViewportSize({ width, height: 844 });
				// The page's own margin stays free, too.
				await expect
					.poll(async () => { const b = await button.boundingBox(); return b ? b.x + b.width : Infinity; }, `${lang}, ${path}, ${width} px`)
					.toBeLessThanOrEqual(width - 15);
			}
		}
	}
	await context.close();
});

test('a finger that goes sideways changes the view only where nothing else is swiped', async ({ browser, baseURL, browserName }) => {
	test.skip(browserName !== 'chromium', 'real touches come from the DevTools protocol');
	test.slow(); // every gesture takes its time
	const { context, page, api } = await phone(browser, baseURL!);
	const errors = watchForErrors(page);
	const project = await api.project('Swipes');
	const [first, second] = [await api.task(project, 'Paint the hall'), await api.task(project, 'Hang the lamp')];
	for (const [i, vendor] of ['Baumarkt am Hafen', 'Farben Schneider', 'Lampenladen Nord', 'Eisenwaren Fuchs'].entries())
		await api.post(`/tasks/${first.id}/shopping-items`, { name: `Thing ${i}`, vendor });
	for (const question of ['Which colour?', 'Which lamp?'])
		await api.post(`/tasks/${second.id}/decisions`, { question, options: [{ title: 'This' }, { title: 'That' }] });
	const main = page.getByRole('main');
	const at = (view: string) => expect(page).toHaveURL(new RegExp(`/m/${project.key}/${view}$`));
	const middle = { x: 200, y: 600 };
	const on = async (target: Locator) => {
		const box = (await target.boundingBox())!;
		return { x: box.x + Math.min(box.width, 390) / 2, y: box.y + box.height / 2 };
	};

	await test.step('the bar itself moves and nothing else happens', async () => {
		await page.goto(`/m/${project.key}/shopping`);
		await expect(main.getByText('Thing 0')).toBeVisible();
		const last = views(page).getByRole('link', { name: 'Service providers' });
		await expect(last).not.toBeInViewport({ ratio: 0.9 });
		await swipe(page, { x: 330, y: 80 }, -300);
		await swipe(page, { x: 330, y: 80 }, -300);
		await expect(last).toBeInViewport({ ratio: 0.9 });
		await at('shopping');
	});

	await test.step('shopping: to the views beside it, but not from the shops, the edge or while scrolling', async () => {
		const shops = main.getByRole('group', { name: 'Filter by shop' });
		await swipe(page, await on(shops), -150);
		expect(await shops.evaluate((el) => el.scrollLeft)).toBeGreaterThan(50);
		await swipe(page, { x: 6, y: 600 }, 200);
		await swipe(page, middle, -90, -160);
		await swipe(page, middle, -50);
		await at('shopping');
		await swipe(page, middle, -160);
		await at('decisions');
		await page.goBack();
		await at('shopping');
		await expect(main.getByText('Thing 0')).toBeVisible();
		await swipe(page, middle, 160);
		await at('board');
	});

	await test.step('the board: from column to column', async () => {
		const columns = main.getByRole('tab');
		await expect(columns.nth(2)).toHaveAttribute('aria-selected', 'true');
		await swipe(page, middle, -250);
		await expect(columns.nth(3)).toHaveAttribute('aria-selected', 'true');
		await swipe(page, middle, -250);
		await swipe(page, middle, -250);
		await expect(columns.nth(4)).toHaveAttribute('aria-selected', 'true');
		await at('board');
	});

	await test.step('decisions: the next card', async () => {
		await page.goto(`/m/${project.key}/decisions`);
		const question = main.getByRole('article').getByRole('heading');
		await expect(question).toHaveText('Which colour?');
		await swipe(page, { x: 250, y: 650 }, -200);
		await expect(question).toHaveText('Which lamp?');
		await at('decisions');
	});

	await test.step('to do: rows are ticked off, beside them nothing happens', async () => {
		await page.goto(`/m/${project.key}/todo`);
		await expect(main.getByRole('article')).toHaveCount(2);
		await swipe(page, { x: 200, y: 690 }, -200);
		await at('todo');
		const row = main.getByRole('article').filter({ hasText: 'Paint the hall' });
		await swipe(page, await on(row.getByRole('heading')), 160);
		await expect.poll(async () => (await api.get(`/tasks/${first.id}`)).status_id).toBe(project.status['Done']);
		await at('todo');
	});

	await test.step('timeline and dependencies are pushed about', async () => {
		const after = await api.task(project, 'Sweep the floor');
		await api.post(`/tasks/${after.id}/dependencies`, { blocked_by_id: second.id });
		await api.patch(`/tasks/${second.id}`, { planned_start_date: '2027-01-04', due_date: '2027-01-08' });
		for (const view of ['timeline', 'graph']) {
			await page.goto(`/m/${project.key}/${view}`);
			await expect(main.getByText('Hang the lamp').first()).toBeVisible();
			await swipe(page, { x: 300, y: 520 }, -200);
			await swipe(page, { x: 200, y: 520 }, 180);
			await at(view);
		}
	});

	await test.step('service providers: back to the view on the left; it is the last one', async () => {
		await page.goto(`/m/${project.key}/contractors`);
		await expect(main.getByRole('heading', { name: 'Service providers' })).toBeAttached();
		await swipe(page, middle, -200);
		await at('contractors');
		await swipe(page, middle, 200);
		await at('graph');
	});

	await test.step('the wiki: a wide table moves in its own box', async () => {
		const wide = Array.from({ length: 9 }, (_, i) => `Column number ${i}`);
		const body = `| ${wide.join(' | ')} |\n|${wide.map(() => '---').join('|')}|\n| ${wide.join(' | ')} |`;
		const wiki = await api.post('/wiki/pages', { parent_path: '', title: `Swipes ${project.key}`, body });
		await page.goto(`/wiki/${wiki.path}`);
		await expect(main.locator('table')).toBeVisible();
		await swipe(page, await on(main.locator('td').nth(1)), -120);
		await expect(main.locator('th').first()).not.toBeInViewport({ ratio: 1 });
		await expect(page).toHaveURL(new RegExp(`/wiki/${wiki.path}$`));
	});
	expect(errors).toEqual([]);
	await context.close();
});

// B-13: in Firefox the first tap into a wiki page left the caret at the start of the text.
for (const mode of ['simple', 'markdown'] as const) {
	test(`on the phone the caret goes where one taps, in every editor (${mode} mode)`, async ({ browser, baseURL }) => {
		const { context, page, api } = await phone(browser, baseURL!);
		await page.addInitScript((m) => localStorage.setItem('bee.editor', m), mode);
		const body = 'First line.\n\nSecond line.\n\nThird line.';
		const project = await api.project('Caret');
		const task = await api.task(project, 'Paint the hall', { description: body });
		await api.post(`/tasks/${task.id}/comments`, { body });
		await api.post(`/tasks/${task.id}/decisions`, { question: 'Which colour?', options: [{ title: 'White', description: body }] });
		const wiki = await api.post('/wiki/pages', { parent_path: '', title: `Caret ${project.key}`, body });
		const details = page.getByRole('dialog', { name: 'Task details' });

		/** Taps right of the text of the second line, types, and looks where it landed. */
		async function tapAndType(editor: Locator) {
			await editor.scrollIntoViewIfNeeded();
			const box = await editor.evaluate((el) => {
				// Second paragraph: in the source it is the third line.
				const rect = (el instanceof HTMLTextAreaElement ? el : el.children[1]).getBoundingClientRect();
				if (!(el instanceof HTMLTextAreaElement)) return { x: rect.right - 12, y: rect.top + rect.height / 2 };
				const css = getComputedStyle(el);
				return { x: rect.right - 24, y: rect.top + parseFloat(css.paddingTop) + 2.5 * parseFloat(css.lineHeight) - el.scrollTop };
			});
			await page.touchscreen.tap(box.x, box.y);
			await expect(editor).toBeFocused();
			await page.keyboard.type(' Here.');
			if (mode === 'markdown') await expect(editor).toHaveValue('First line.\n\nSecond line. Here.\n\nThird line.');
			else await expect(editor.locator('p')).toHaveText(['First line.', 'Second line. Here.', 'Third line.']);
		}

		await test.step('a wiki page: no keyboard before the tap', async () => {
			await page.goto(`/wiki/${wiki.path}`);
			await page.getByRole('button', { name: 'Edit', exact: true }).tap();
			const editor = page.getByRole('textbox', { name: 'Text of the page' });
			await expect(editor).toBeVisible();
			await expect(editor).not.toBeFocused();
			await tapAndType(editor);
			await page.getByRole('main').getByRole('button', { name: 'Save', exact: true }).tap();
			await expect(page.getByText('Second line. Here.')).toBeVisible();
		});

		await test.step('a description', async () => {
			await page.goto(`/m/${project.key}/todo?task=${task.ref}`);
			await details.getByRole('button', { name: 'Description: Edit' }).tap();
			await tapAndType(details.getByRole('textbox', { name: 'Description' }));
			await details.getByRole('region', { name: 'Description' }).getByRole('button', { name: 'Save' }).tap();
		});

		await test.step('a comment', async () => {
			const comment = details.getByRole('article').filter({ hasText: 'Third line.' }).last();
			await comment.getByRole('button', { name: 'More' }).tap();
			await page.getByRole('menuitem', { name: 'Edit' }).tap();
			const editor = details.getByRole('textbox', { name: 'Comment' });
			await tapAndType(editor);
			await editor.press('ControlOrMeta+Enter');
			await expect(editor).toBeHidden();
		});

		await test.step('an option of a decision', async () => {
			await details.getByRole('button', { name: /^Actions.*White/ }).tap();
			await page.getByRole('menuitem', { name: 'Edit option' }).tap();
			await tapAndType(details.getByRole('textbox', { name: 'Details and pictures' }));
		});
		await context.close();
	});
}
