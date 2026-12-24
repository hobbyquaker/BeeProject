import { expect, test } from '@playwright/test';
import { signIn, watchForErrors } from './helpers';

// A subtask standing alone is named with its parent, "Parent: Subtask" (item 47), and found by the
// parent's title; work that only waits for a service provider has a group of its own in "Up next" (item 49).
test('subtasks carry their parent’s title; booked work waits in its own group', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Bath');
	// A word nobody else has, so that the search finds only this.
	const word = `Zellige${project.key.toLowerCase()}`;
	const parent = await api.task(project, `Lay the ${word}`);
	const sub = await api.task(project, 'Mix the grout', { parent_id: parent.id });
	const shower = await api.task(project, 'Install the shower');
	const plumber = await api.post('/contractors', { name: `Plumber ${project.key}` });
	await api.post(`/tasks/${shower.id}/commissions`, { contractor_id: plumber.id, state: 'commissioned', quote_cents: 50000 });

	await page.goto(`/p/${project.key}/todo`);
	const main = page.getByRole('main');
	const next = main.getByRole('list').first();
	// The parent has an open subtask, so the subtask is what is up next, under both names.
	await expect(next.getByRole('article')).toHaveCount(1);
	await expect(next.getByRole('heading')).toHaveText(`Lay the ${word}: Mix the grout`);

	// The booked task is not for us to do: it stands apart, with who is on it.
	const waiting = main.getByRole('region').filter({ has: page.locator(`a[href*="task=${shower.ref}"]`) });
	await expect(waiting).toHaveCount(1);
	await expect(waiting.getByRole('heading', { name: 'Install the shower' })).toBeVisible();
	await expect(waiting).toContainText(plumber.name);
	await expect(next.locator(`a[href*="task=${shower.ref}"]`)).toHaveCount(0);
	// Once the provider is done, it is ours again.
	const booking = ((await api.get(`/tasks/${shower.id}/commissions`)) as unknown as { id: number }[])[0];
	await api.patch(`/commissions/${booking.id}`, { state: 'done' });
	await expect(next.locator(`a[href*="task=${shower.ref}"]`)).toBeVisible();
	await expect(waiting).toHaveCount(0);

	// The search finds the subtask by its parent's title.
	await page.getByRole('banner').getByRole('button', { name: /^Search or jump/ }).click();
	const palette = page.getByRole('dialog', { name: 'Search and commands' });
	await palette.getByRole('combobox').fill(word);
	const hits = palette.getByRole('group', { name: 'Tasks' }).getByRole('option');
	await expect(hits).toHaveCount(2);
	await expect(hits.filter({ hasText: sub.ref })).toContainText('Mix the grout');
	await expect(hits.filter({ hasText: sub.ref })).toContainText(word);
	// Read out as one name, without a gap before the colon (B-7).
	await expect(hits.filter({ hasText: sub.ref })).toHaveAccessibleName(new RegExp(`${word}: Mix the grout`));
	await hits.filter({ hasText: sub.ref }).click();
	await expect(page).toHaveURL(new RegExp(`task=${sub.ref}`));
	// In its own panel the parent is a link in front of the title, and only the own title is edited.
	const panel = page.getByRole('dialog', { name: 'Task details' });
	await expect(panel.getByRole('heading', { name: `Lay the ${word}: Mix the grout` })).toBeVisible();
	await expect(panel.getByRole('textbox', { name: 'Title' })).toHaveValue('Mix the grout');
	await expect(panel.locator(`a[href*="task=${parent.ref}"]`).first()).toBeVisible();
	expect(errors).toEqual([]);
});
