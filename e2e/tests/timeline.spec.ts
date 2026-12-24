import { expect, test } from '@playwright/test';
import { signIn, watchForErrors } from './helpers';

const day = (offset: number) => {
	const d = new Date();
	d.setHours(12, 0, 0, 0);
	d.setDate(d.getDate() + offset);
	return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
};

// The timeline: dragging a bar moves the planned start and the due date together; the arrow keys do the same.
test('dragging a bar in the timeline moves the dates', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Plan');
	// Five days, starting the day after tomorrow.
	const task = await api.task(project, 'Lay the floor', { planned_start_date: day(2), due_date: day(6) });
	const dates = async () => {
		const t = await api.get(`/tasks/${task.id}`);
		return [t.planned_start_date, t.due_date];
	};

	await page.goto(`/p/${project.key}/timeline`);
	const bar = page.locator(`[data-row="${task.ref}"] [data-bar]`);
	await expect(bar).toBeVisible();
	const box = (await bar.boundingBox())!;
	const dayWidth = box.width / 5;
	const y = box.y + box.height / 2;

	// Three days to the right, taken in the middle of the bar.
	await page.mouse.move(box.x + box.width / 2, y);
	await page.mouse.down();
	await page.mouse.move(box.x + box.width / 2 + dayWidth * 1.5, y, { steps: 6 });
	await page.mouse.move(box.x + box.width / 2 + dayWidth * 3, y, { steps: 6 });
	await page.mouse.up();
	await expect.poll(dates).toEqual([day(5), day(9)]);
	// The bar is where it was dropped, also after a reload.
	await page.reload();
	await expect(bar).toBeVisible();
	const moved = (await bar.boundingBox())!;
	expect(Math.abs(moved.width - box.width)).toBeLessThan(2);

	// With the keyboard: a day back.
	await bar.focus();
	await page.keyboard.press('ArrowLeft');
	await expect.poll(dates).toEqual([day(4), day(8)]);

	// The handle at the end changes only the due date.
	const end = page.locator(`[data-row="${task.ref}"] [data-handle="end"]`);
	await end.focus();
	await page.keyboard.press('ArrowRight');
	await expect.poll(dates).toEqual([day(4), day(9)]);
	expect(errors).toEqual([]);
});
