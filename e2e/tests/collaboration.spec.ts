import { expect, test } from '@playwright/test';
import { jonas, panel, secondUser, signIn, watchForErrors } from './helpers';

// A 2 × 2 PNG.
const png = Buffer.from(
	'iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAEklEQVR4nGP4z8DwnwEEGBgAAB7+A/2nLtDpAAAAAElFTkSuQmCC',
	'base64'
);

test('a comment with a picture appears live in a second browser', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Live', [await api.userId(jonas.email)]);
	const task = await api.task(project, 'Choose the tiles');

	// Jonas has the task open in his own browser.
	const other = await secondUser(browser, baseURL!);
	const otherErrors = watchForErrors(other.page);
	await other.page.goto(`/p/${project.key}/board?task=${task.ref}`);
	await expect(panel(other.page).getByRole('heading', { name: 'Choose the tiles' })).toBeVisible();

	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	await panel(page).getByRole('button', { name: 'Write a comment…' }).click();
	const editor = panel(page).getByRole('textbox', { name: 'Comment' });
	await editor.click();
	await page.keyboard.type('Sample from the tile shop:');
	const chooser = page.waitForEvent('filechooser');
	await panel(page).getByRole('button', { name: 'Add pictures' }).click();
	await (await chooser).setFiles({ name: 'tile.png', mimeType: 'image/png', buffer: png });
	// The picture is uploaded and shown in the editor before the comment is sent.
	await expect(editor.getByRole('img', { name: 'tile' })).toBeVisible();
	await expect(panel(page).getByRole('button', { name: 'Send' })).toBeEnabled();
	await panel(page).getByRole('button', { name: 'Send' }).click();

	for (const p of [page, other.page]) {
		const comment = panel(p).getByRole('article', { name: 'Comment by Olga Meier' });
		await expect(comment).toContainText('Sample from the tile shop:');
		const img = comment.getByRole('img', { name: 'tile' });
		await expect(img).toBeVisible();
		// It is really served (to a member of the project) and decoded.
		await expect.poll(() => img.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBe(2);
	}

	// And the other way round: Jonas starts the task, Olga's panel follows without a reload.
	await other.api.patch(`/tasks/${task.id}`, { status_id: project.status['In Progress'] });
	await expect(panel(page).getByRole('button', { name: 'Status: In Progress' })).toBeVisible();

	// A new task of Jonas shows up on Olga's board.
	await panel(page).getByRole('button', { name: 'Close' }).click();
	await other.api.task(project, 'Order the grout');
	await expect(page.getByRole('link', { name: /Order the grout/ })).toBeVisible();

	expect(errors).toEqual([]);
	expect(otherErrors).toEqual([]);
	await other.context.close();
});

test('nobody outside a project gets its tasks or its files', async ({ context, browser, baseURL }) => {
	const api = await signIn(context, baseURL!);
	const project = await api.project('Private');
	const task = await api.task(project, 'A surprise party');
	const upload = await context.request.post(`/api/v1/projects/${project.id}/attachments`, {
		headers: { Origin: baseURL! },
		multipart: { task_id: String(task.id), file: { name: 'plan.png', mimeType: 'image/png', buffer: png } }
	});
	expect(upload.status()).toBe(201);
	const attachment = await upload.json();

	const other = await secondUser(browser, baseURL!);
	for (const path of [`/projects/${project.id}`, `/tasks/${task.id}`, `/tasks/by-ref/${task.ref}`, `/attachments/${attachment.id}/raw`]) {
		expect((await other.context.request.get(`/api/v1${path}`)).status(), path).toBe(404);
	}
	await other.page.goto(`/p/${project.key}/board`);
	await expect(other.page.getByText('A surprise party')).toHaveCount(0);
	// Without a session there is nothing at all.
	const anonymous = await browser.newContext({ baseURL });
	expect((await anonymous.request.get(`/api/v1/attachments/${attachment.id}/raw`)).status()).toBe(401);
	await anonymous.close();
	await other.context.close();
});
