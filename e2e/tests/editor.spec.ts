import { expect, test, type Page } from '@playwright/test';
import { panel, signIn, watchForErrors, type Api } from './helpers';

// What the description holds before the edit: the kinds of markdown people use here. Both editor
// modes must leave everything they did not touch exactly as it is (D-24: markdown stays the format).
const markdown = `## Plan for the weekend

The walls get **two coats**, the ceiling *one*. See the [paint chart](https://example.org/chart).

- [x] Buy paint
- [ ] Mask the windows

1. Prime
2. Paint

| Room | Colour |
|---|---|
| Hall | White |
| Bath | Sage |

\`\`\`
5 l per 35 m²
\`\`\`

> Open the windows.`;

const description = async (api: Api, id: number) => (await api.get(`/tasks/${id}`)).description as string;

async function chooseMode(page: Page, mode: 'Simple' | 'Markdown') {
	await panel(page).getByRole('button', { name: /^Editor: / }).click();
	await page.getByRole('menuitemradio', { name: new RegExp(`^${mode}`) }).click();
}

test('a description keeps its markdown through both editor modes', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Paint');
	const task = await api.task(project, 'Paint the hall', { description: markdown });
	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	const region = panel(page).getByRole('region', { name: 'Description' });
	const editor = region.getByRole('textbox', { name: 'Description' });

	await test.step('the simple mode shows it as it looks and saves only what was typed', async () => {
		await expect(region.getByRole('table')).toBeVisible();
		await region.getByRole('button', { name: 'Description: Edit' }).click();
		// The simple mode is the default: the text is formatted, not source.
		await expect(editor.getByRole('heading', { name: 'Plan for the weekend' })).toBeVisible();
		await expect(editor.getByRole('table')).toBeVisible();
		await editor.getByText('Open the windows.').click();
		await page.keyboard.press('End');
		await page.keyboard.type(' All of them.');
		await region.getByRole('button', { name: 'Save' }).click();
		await expect(region.getByText('Open the windows. All of them.')).toBeVisible();
		expect(await description(api, task.id)).toBe(markdown + ' All of them.');
	});

	await test.step('the markdown mode shows the source and saves it untouched', async () => {
		await region.getByRole('button', { name: 'Description: Edit' }).click();
		await chooseMode(page, 'Markdown');
		await expect(editor).toHaveValue(markdown + ' All of them.');
		await editor.press('ControlOrMeta+End');
		// Enter continues the quote, a second one leaves it with an empty line in between (B-8).
		await page.keyboard.press('Enter');
		await page.keyboard.press('Enter');
		await page.keyboard.type('Done by **Sunday**.');
		await region.getByRole('button', { name: 'Save' }).click();
		await expect(region.getByText('Done by Sunday.')).toBeVisible();
		expect(await description(api, task.id)).toBe(markdown + ' All of them.\n\nDone by **Sunday**.');
	});

	await test.step('the mode is remembered, and going back to simple changes nothing', async () => {
		await page.reload();
		await region.getByRole('button', { name: 'Description: Edit' }).click();
		await expect(editor).toHaveValue(/Done by \*\*Sunday\*\*\.$/);
		await chooseMode(page, 'Simple');
		await expect(editor.getByText('Done by Sunday.')).toBeVisible();
		await editor.getByText('Done by Sunday.').click();
		await page.keyboard.press('End');
		await page.keyboard.type('!');
		await region.getByRole('button', { name: 'Save' }).click();
		await expect(region.getByText('Done by Sunday.!')).toBeVisible();
		expect(await description(api, task.id)).toBe(markdown + ' All of them.\n\nDone by **Sunday**.!');
	});

	await test.step('a checkbox in the rendered text can be ticked', async () => {
		await region.getByRole('checkbox').nth(1).check();
		await expect.poll(() => description(api, task.id)).toContain('- [x] Mask the windows');
	});

	await test.step('what could run as script does not', async () => {
		const evil = '<img src=x onerror="window.__xss = 1"> <script>window.__xss = 2</script> [link](javascript:window.__xss=3) <b>bold</b>';
		await api.patch(`/tasks/${task.id}`, { description: evil });
		await expect(region.getByText('bold')).toBeVisible();
		await region.getByRole('button', { name: 'Description: Edit' }).click();
		await expect(editor).toBeVisible();
		expect(await page.evaluate(() => (window as unknown as { __xss?: number }).__xss)).toBeUndefined();
		expect(await panel(page).locator('script, [onerror], a[href^="javascript:"]').count()).toBe(0);
	});
	expect(errors).toEqual([]);
});

// Markdown may embed pictures from other sites (D-8); the Content-Security-Policy must let them
// through while it keeps scripts from anywhere else out.
test('a picture from another site is shown, a script from there is not', async ({ page, context, baseURL }) => {
	const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAEklEQVR4nGP4z8DwnwEEGBgAAB7+A/2nLtDpAAAAAElFTkSuQmCC', 'base64');
	await context.route('https://pictures.example/**', (route) => route.fulfill({ contentType: 'image/png', body: png }));
	let scriptFetched = false;
	await context.route('https://evil.example/**', (route) => {
		scriptFetched = true;
		return route.fulfill({ contentType: 'text/javascript', body: 'window.__foreign = 1' });
	});
	const api = await signIn(context, baseURL!);
	const project = await api.project('Pictures');
	const task = await api.task(project, 'Pick a lamp', { description: 'Like this one:\n\n![lamp](https://pictures.example/lamp.png)' });
	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	const img = panel(page).getByRole('img', { name: 'lamp' });
	await expect.poll(() => img.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBe(2);

	// The policy itself: what a script smuggled into the page would try is refused.
	const refused = await page.evaluate(
		() =>
			new Promise<string[]>((resolve) => {
				const seen: string[] = [];
				document.addEventListener('securitypolicyviolation', (e) => seen.push(e.effectiveDirective));
				const foreign = document.createElement('script');
				foreign.src = 'https://evil.example/x.js';
				document.head.append(foreign);
				const inline = document.createElement('script');
				inline.textContent = 'window.__inline = 1';
				document.head.append(inline);
				const handler = document.createElement('div');
				handler.setAttribute('onclick', 'window.__handler = 1');
				document.body.append(handler);
				handler.click();
				setTimeout(() => resolve(seen), 300);
			})
	);
	expect(refused.filter((d) => d.startsWith('script-src')).length).toBeGreaterThanOrEqual(3);
	expect(await page.evaluate(() => Object.keys(window).filter((k) => ['__foreign', '__inline', '__handler'].includes(k)))).toEqual([]);
	expect(scriptFetched).toBe(false);
	const headers = (await context.request.get('/')).headers();
	expect(headers['content-security-policy']).toContain("frame-ancestors 'none'");
	expect(headers['content-security-policy']).not.toContain("script-src 'self' 'unsafe");
});
