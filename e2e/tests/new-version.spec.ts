import { expect, test, type Page } from '@playwright/test';
import { covered, deploy, panel, phone, signIn, takesTheTap, wake } from './helpers';

// The hint that there is a new version (B-31): its button gets the tap whatever is open. An open dialog takes the
// pointer events from the page. With the assistant open: assistant.spec.ts.

const sizes = { desktop: [1440, 900], upright: [390, 844], 'on its side': [844, 390], 'on its side, small': [800, 360] } as const;

for (const [name, [width, height]] of Object.entries(sizes)) {
	const touch = name !== 'desktop';
	test(`the hint of a new version takes the tap whatever is open: ${name}`, async ({ browser, baseURL, page: desk, context: deskContext }) => {
		const { page, api, context } = touch
			? await phone(browser, baseURL!)
			: { page: desk, api: await signIn(deskContext, baseURL!), context: deskContext };
		await page.setViewportSize({ width, height });
		await deploy(page);
		const project = await api.project('Update');
		const task = await api.task(project, 'Hang the lamp');
		await api.post(`/tasks/${task.id}/comments`, { body: 'The long one' });
		const root = touch ? `/m/${project.key}` : `/p/${project.key}`;
		const shown = () => expect(page.getByRole('main').getByText('Hang the lamp').first()).toBeVisible();

		const states: Record<string, () => Promise<unknown>> = {
			'nothing open': async () => {
				await page.goto(`${root}/todo`);
				await shown();
			},
			'a task': async () => {
				await page.goto(`${root}/board?task=${task.ref}`);
				await expect(panel(page)).toBeVisible();
			},
			'a question over a task': async () => {
				await page.goto(`${root}/board?task=${task.ref}`);
				await panel(page).getByRole('article').getByRole('button', { name: 'More' }).click();
				await page.getByRole('menuitem', { name: 'Delete' }).click();
				await expect(page.getByRole('dialog', { name: /Delete/ })).toBeVisible();
			},
			'a menu': async () => {
				await page.goto(`${root}/board?task=${task.ref}`);
				await panel(page).getByRole('button', { name: 'More' }).first().click();
				await expect(page.getByRole('menu')).toBeVisible();
			},
			'a new task': async () => {
				await page.goto(`${root}/todo`);
				await shown();
				if (touch) await page.getByRole('button', { name: 'New task' }).click();
				else await page.keyboard.press('c');
				await expect(page.getByRole('dialog').getByRole('textbox').first()).toBeFocused();
			},
			search: async () => {
				await page.goto(`${root}/todo`);
				await shown();
				if (touch) await page.getByRole('banner').getByRole('button', { name: /^Search/ }).click();
				else await page.keyboard.press('Control+k');
				await expect(page.getByRole('dialog')).toBeVisible();
			}
		};
		for (const [state, open] of Object.entries(states))
			await test.step(state, async () => {
				await open();
				await takesTheTap(page, touch);
			});
		if (touch) await context.close();
	});
}

/** iOS lays the keyboard over the page and may push the page up; Chromium has none, so it is told so. */
const keyboard = (page: Page, height: number, pushed: number) =>
	page.evaluate(
		([h, top]) => {
			const view = window.visualViewport!;
			Object.defineProperty(view, 'height', { value: innerHeight - h - top, configurable: true });
			Object.defineProperty(view, 'offsetTop', { value: top, configurable: true });
			view.dispatchEvent(new Event('resize'));
		},
		[height, pushed]
	);

test('on the phone: the hint stays in sight with the keyboard, and the bar beside it can be used', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	await deploy(page);
	const project = await api.project('Keys');
	await api.task(project, 'Hang the lamp');
	await page.goto(`/m/${project.key}/todo`);
	await expect(page.getByRole('main').getByText('Hang the lamp').first()).toBeVisible();

	const button = await wake(page);
	const y = (await button.boundingBox())!.y;
	const search = page.getByRole('banner').getByRole('button', { name: /^Search/ });
	expect(await covered(search)).toEqual([]);
	await page.touchscreen.tap(20, y + 20);
	await expect(page.getByRole('dialog'), 'the project switcher').toBeVisible();
	await page.keyboard.press('Escape');
	await expect(page.getByRole('dialog')).toHaveCount(0);

	await page.getByRole('button', { name: 'New task' }).click();
	await page.getByRole('dialog').getByRole('textbox').first().fill('Fix the tap');
	await keyboard(page, 300, 60);
	await expect.poll(async () => (await button.boundingBox())!.y).toBe(y + 60);
	await takesTheTap(page, true);
	await context.close();
});

test('a tap on "Undo" leaves open what is open', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const project = await api.project('Message');
	const task = await api.task(project, 'Paint the hall');
	const undo = page.locator('[data-toaster]').getByRole('button', { name: 'Undo' });
	const open = async () => (await api.get(`/tasks/${task.id}`)).status_id === project.status['Ready'];
	const tapUndo = async () => {
		await expect(undo).toBeVisible();
		await page.waitForTimeout(300); // it flies in
		for (const b of await page.locator('[data-toaster]').getByRole('button').all()) {
			expect(await covered(b)).toEqual([]);
			expect((await b.boundingBox())!.height).toBeGreaterThanOrEqual(44);
		}
		await undo.tap();
		await expect.poll(open).toBe(true);
		await expect(undo).toHaveCount(0);
	};
	for (const [width, height] of [[390, 844], [844, 390]])
		await test.step(`${width} × ${height}`, async () => {
			await page.setViewportSize({ width, height });
			await page.goto(`/m/${project.key}/board?task=${task.ref}`);
			await panel(page).getByRole('checkbox', { name: 'Mark as done', exact: true }).click();
			await tapUndo();
			await expect(panel(page)).toBeVisible();

			// On its side the message stands beside the dialog: a tap there is no tap outside, which closes it.
			await page.goto(`/m/${project.key}/todo`);
			await page.getByRole('main').getByRole('article').first().getByRole('checkbox').click();
			await page.getByRole('button', { name: 'New task' }).click();
			const text = page.getByRole('dialog').getByRole('textbox').first();
			await text.fill('Half a thought');
			await tapUndo();
			await expect(text).toHaveValue('Half a thought');
		});
	await context.close();
});
