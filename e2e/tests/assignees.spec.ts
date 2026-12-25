import { expect, test } from '@playwright/test';
import { newUser, panel, signIn, watchForErrors } from './helpers';

test('a task for two: chosen in the panel, seen live, and up next for both', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const nora = await newUser(browser, baseURL!, 'Nora');
	const noraErrors = watchForErrors(nora.page);
	const project = await api.project('Together', [nora.id]);
	const task = await api.task(project, 'Carry the wardrobe');

	// Nora looks at the board while Olga puts both of them on the task.
	await nora.page.goto(`/p/${project.key}/board`);
	const card = nora.page.getByRole('listitem').filter({ hasText: 'Carry the wardrobe' });
	await expect(card).toBeVisible();
	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	const who = panel(page).getByRole('button', { name: /^Who:/ });
	await who.click();
	await page.getByRole('menuitemcheckbox', { name: /Olga Meier/ }).click();
	await page.getByRole('menuitemcheckbox', { name: nora.name }).click();
	await page.keyboard.press('Escape');
	await expect(who).toHaveAccessibleName(`Who: Olga Meier and ${nora.name}`);
	await expect(card.getByRole('img', { name: 'Olga Meier' })).toBeVisible();
	await expect(card.getByRole('img', { name: nora.name })).toBeVisible();
	// Their pictures overlap.
	const picture = async (name: string) => (await card.getByRole('img', { name }).boundingBox())!;
	const [first, second] = [await picture('Olga Meier'), await picture(nora.name)];
	expect(first.x + first.width - second.x).toBeCloseTo(6, 0);

	// It is in the list of each, and the filter by person finds it through either.
	for (const p of [page, nora.page]) {
		await p.goto(`/p/${project.key}/board?mine=1`);
		await expect(p.getByRole('listitem').filter({ hasText: 'Carry the wardrobe' })).toBeVisible();
	}
	for (const a of [api, nora.api])
		expect((await a.get(`/projects/${project.id}/todo?assignee=me`)).next).toHaveLength(1);

	expect(errors).toEqual([]);
	expect(noraErrors).toEqual([]);
	await nora.context.close();
});

test('a project with one person per task', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const nora = await newUser(browser, baseURL!, 'Nora');
	const project = await api.project('Alone', [nora.id]);
	const olgaId = await api.userId('olga@example.org');
	const both = await api.task(project, 'Paint the fence', { assignee_ids: [olgaId, nora.id] });
	const one = await api.task(project, 'Oil the gate', { assignee_ids: [olgaId] });

	await page.goto(`/p/${project.key}/settings`);
	const rule = page.getByRole('switch', { name: /^Several people per task/ });
	await expect(rule).toBeChecked();
	await rule.click();
	await expect(page.getByText('1 open task has several people. They stay on it')).toBeVisible();
	await page.reload();
	await expect(rule).not.toBeChecked();

	// The menu is a choice of one now, and the task with two still has them.
	await page.goto(`/p/${project.key}/board?task=${one.ref}`);
	const who = panel(page).getByRole('button', { name: /^Who:/ });
	await who.click();
	await page.getByRole('menuitemradio', { name: nora.name }).click();
	await expect(who).toHaveAccessibleName(`Who: ${nora.name}`);
	await page.goto(`/p/${project.key}/board?task=${both.ref}`);
	await expect(who).toHaveAccessibleName(`Who: Olga Meier and ${nora.name}`);

	expect(errors).toEqual([]);
	await nora.context.close();
});
