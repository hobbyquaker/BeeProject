import { expect, test, type Page } from '@playwright/test';
import { column, panel, signIn, watchForErrors } from './helpers';

type Point = { x: number; y: number };

/** The middle of a card's dot and of the card an arrow is drawn to. */
async function ends(page: Page, from: number, to: number): Promise<{ start: Point; end: Point }> {
	const middle = async (selector: string) => {
		const box = (await page.locator(selector).boundingBox())!;
		return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
	};
	return { start: await middle(`[data-port="${from}"]`), end: await middle(`a[data-node="${to}"]`) };
}

async function drag(page: Page, { start, end }: { start: Point; end: Point }) {
	await page.mouse.move(start.x, start.y);
	await page.mouse.down();
	await page.mouse.move(start.x + 12, start.y + 6, { steps: 3 });
	await page.mouse.move(end.x, end.y, { steps: 10 });
	await page.mouse.up();
}

/** The picture glides into its new place after a change: wait for the end of that, not for a time. */
async function settled(page: Page) {
	await page.locator('section.graph').evaluate(async (graph) => {
		const frame = () => new Promise((done) => requestAnimationFrame(done));
		for (;;) {
			await frame();
			await frame();
			const moving = graph.getAnimations({ subtree: true }).filter((a) => a instanceof CSSTransition);
			if (moving.length === 0) return;
			await Promise.allSettled(moving.map((a) => a.finished));
		}
	});
}

/** Drags from the dot of one card (what is done first) to another card (what comes next). */
async function draw(page: Page, from: number, to: number) {
	await settled(page);
	await drag(page, await ends(page, from, to));
}

/** The arrow in the picture (its button to remove it is there, if not visible). */
const arrow = (page: Page, from: number, to: number) => page.locator(`button[data-edge="${from}>${to}"]`);

// The dependency graph focused on one task (item 52): the picker, the address, drawing the order of the subtasks,
// the refused circle, undo and removing an arrow, and the two links that lead there.
test('the graph focused on one task: pick, draw, a refused circle, undo, remove', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Rooms');
	const room = await api.task(project, 'Bedroom');
	const strip = await api.task(project, 'Strip the wallpaper', { parent_id: room.id });
	const plaster = await api.task(project, 'Plaster', { parent_id: room.id });
	const paint = await api.task(project, 'Paint', { parent_id: room.id });
	const kitchen = await api.task(project, 'Kitchen');
	const worktop = await api.task(project, 'Order the worktop', { parent_id: kitchen.id });
	const waitsFor = async (id: number) => ((await api.get(`/tasks/${id}`)).blocked_by as { id: number }[]).map((t) => t.id);
	const node = (id: number) => page.locator(`a[data-node="${id}"]`);

	await test.step('the picker focuses the graph on one task, and the address keeps it', async () => {
		await page.goto(`/p/${project.key}/graph`);
		await page.getByRole('button', { name: /All tasks/ }).click();
		const options = page.getByRole('listbox').getByRole('option');
		await expect(options.filter({ hasText: 'Kitchen' })).toBeVisible(); // the tasks that have subtasks
		await expect(options.filter({ hasText: 'Plaster' })).toHaveCount(0);
		await options.filter({ hasText: 'Bedroom' }).click();
		await expect(page).toHaveURL(new RegExp(`focus=${room.ref}`));
		for (const t of [strip, plaster, paint]) await expect(node(t.id)).toBeVisible();
		await page.reload();
		for (const t of [strip, plaster, paint]) await expect(node(t.id)).toBeVisible();
		await expect(page.getByRole('heading', { name: 'Bedroom' })).toBeVisible();
	});

	await test.step('dragging from a card to the next one makes it wait; the toast undoes it', async () => {
		await draw(page, strip.id, plaster.id);
		await expect.poll(() => waitsFor(plaster.id)).toEqual([strip.id]);
		await expect(arrow(page, strip.id, plaster.id)).toHaveCount(1);
		await page.locator('[data-toaster]').getByRole('button').first().click();
		await expect.poll(() => waitsFor(plaster.id)).toEqual([]);
		await expect(arrow(page, strip.id, plaster.id)).toHaveCount(0);
	});

	await test.step('a circle is refused where it was drawn', async () => {
		await draw(page, strip.id, plaster.id);
		await expect.poll(() => waitsFor(plaster.id)).toEqual([strip.id]);
		await expect(arrow(page, strip.id, plaster.id)).toHaveCount(1);
		await draw(page, plaster.id, paint.id);
		await expect.poll(() => waitsFor(paint.id)).toEqual([plaster.id]);
		await expect(arrow(page, plaster.id, paint.id)).toHaveCount(1);
		await draw(page, paint.id, strip.id);
		await expect(page.getByRole('main').getByRole('alert')).toBeVisible();
		expect(await waitsFor(strip.id)).toEqual([]);
	});

	await test.step('an arrow is removed with the keyboard', async () => {
		const remove = arrow(page, plaster.id, paint.id);
		await remove.focus();
		await page.keyboard.press('Enter');
		await expect.poll(() => waitsFor(paint.id)).toEqual([]);
		expect(await waitsFor(plaster.id)).toEqual([strip.id]);
	});

	await test.step('an arrow drawn to the edge pulls the picture along', async () => {
		// Small enough that the enlarged picture does not fit.
		await page.setViewportSize({ width: 780, height: 700 });
		const graph = page.getByRole('region', { name: /Bedroom/ });
		await expect.poll(async () => (await graph.boundingBox())!.width).toBeLessThan(800);
		await settled(page); // it fits itself into the new size
		await graph.focus();
		for (let i = 0; i < 3; i++) await page.keyboard.press('+');
		await settled(page);
		const card = async () => (await node(plaster.id).boundingBox())!;
		const at = await card();
		const box = (await graph.boundingBox())!;
		const port = (await page.locator(`[data-port="${strip.id}"]`).boundingBox())!;
		const y = port.y + port.height / 2;
		await page.mouse.move(port.x + port.width / 2, y);
		await page.mouse.down();
		// The start of the picture is out of sight on the left: at that edge it comes back.
		await page.mouse.move(box.x + 4, y, { steps: 5 });
		await expect.poll(async () => (await card()).x).toBeGreaterThan(at.x + 20);
		await page.keyboard.press('Escape');
		await page.mouse.up();
		expect(await waitsFor(plaster.id)).toEqual([strip.id]);
		await page.setViewportSize({ width: 1440, height: 900 });
	});

	await test.step('"All tasks" leaves the focus', async () => {
		await page.getByRole('button', { name: 'All tasks', exact: true }).click();
		await expect(page).not.toHaveURL(/focus=/);
		// The project's graph shows what takes part in a dependency, under its full name.
		await expect(node(plaster.id)).toBeVisible();
		await expect(node(paint.id)).toHaveCount(0);
	});

	await test.step('the task panel and the card menu lead to the focused graph', async () => {
		await page.goto(`/p/${project.key}/board?task=${room.ref}`);
		await panel(page).locator(`a[href$="/graph?focus=${room.ref}"]`).click();
		await expect(page).toHaveURL(new RegExp(`/graph\\?focus=${room.ref}`));
		await expect(node(strip.id)).toBeVisible();

		await page.goto(`/p/${project.key}/board`);
		// The subtasks stand in for their task there: the menu leads to the order of all of them.
		const card = column(page, 'Ready').locator(`a[href$="task=${worktop.ref}"]`);
		await card.hover();
		await column(page, 'Ready').getByRole('button', { name: `Actions for ${worktop.ref}` }).click();
		await page.getByRole('menuitem', { name: 'See dependencies' }).click();
		await expect(page).toHaveURL(new RegExp(`/graph\\?focus=${kitchen.ref}`));
	});

	expect(errors).toEqual([]);
});

// B-11: the picture used to be fitted into the frame before the line above it had pushed that down. It stood 47 px
// too low until any task anywhere changed, and then slid away under the pointer: the drag moved the background.
test('the graph focused on one task can be drawn in from the first moment', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Early');
	const elsewhere = await api.project('Elsewhere');
	const room = await api.task(project, 'Hall');
	const [first, second, third] = [
		await api.task(project, 'Sand the floor', { parent_id: room.id }),
		await api.task(project, 'Oil the floor', { parent_id: room.id }),
		await api.task(project, 'Move in', { parent_id: room.id })
	];
	const waitsFor = async (id: number) => ((await api.get(`/tasks/${id}`)).blocked_by as { id: number }[]).map((t) => t.id);
	const open = async () => {
		await page.goto(`/p/${project.key}/graph?focus=${room.ref}`);
		await page.locator(`[data-port="${first.id}"]`).waitFor();
	};

	await test.step('it stands in its place at once, and stays when something changes elsewhere', async () => {
		await open();
		const seen = await ends(page, first.id, second.id);
		// Not before the page is connected, or it would not hear of the change.
		await page.waitForTimeout(500);
		const again = page.waitForResponse((r) => r.url().includes(`/projects/${project.id}/graph`));
		await api.task(elsewhere, 'Something else');
		await again;
		await settled(page);
		expect(await ends(page, first.id, second.id)).toEqual(seen);
	});

	await test.step('a drag right after the cards appear draws the arrow', async () => {
		await open();
		await drag(page, await ends(page, first.id, second.id));
		await expect.poll(() => waitsFor(second.id)).toEqual([first.id]);
		await expect(arrow(page, first.id, second.id)).toHaveCount(1);
	});

	await test.step('an arrow drawn while the last one is still being saved is saved too', async () => {
		await page.request.delete(`/api/v1/tasks/${second.id}/dependencies/${first.id}`, { headers: { Origin: baseURL! } });
		await expect(arrow(page, first.id, second.id)).toHaveCount(0);
		await settled(page);
		let release = () => {};
		const held = new Promise<void>((done) => (release = done));
		await page.route(`**/api/v1/tasks/${second.id}/dependencies**`, async (route) => {
			await held;
			await route.continue();
		});
		await drag(page, await ends(page, first.id, second.id));
		await drag(page, await ends(page, second.id, third.id));
		expect(await waitsFor(second.id)).toEqual([]);
		release();
		await expect.poll(() => waitsFor(second.id)).toEqual([first.id]);
		await expect.poll(() => waitsFor(third.id)).toEqual([second.id]);
	});

	expect(errors).toEqual([]);
});
