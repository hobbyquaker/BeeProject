import { expect, test, type Page } from '@playwright/test';
import { type Api, deploy, jonas, olga, panel, phone, type Project, secondUser, signIn, takesTheTap } from './helpers';

// The assistant (D-30) against the scripted model the server mounts for tests: no provider is ever
// asked. Olga is the admin (BEE_ADMINS in start-server.sh). One instance has one assistant, so these
// tests run one after the other; every one of them sets it up as it needs it.
test.describe.configure({ mode: 'default' });

const KEY = 'sk-fake-e2e';
type Json = Record<string, unknown>;

let origin = '';
/** What the model says: the first rule whose `when` is in the newest message answers. */
async function script(page: Page, rules: Json[]) {
	const res = await page.request.put(`${origin}/dev/fake-llm/fake/script`, {
		data: { key: KEY, rules },
		headers: { Origin: origin }
	});
	expect(res.ok(), await res.text()).toBeTruthy();
}
const provider = () => ({ kind: 'anthropic', base_url: `${origin}/dev/fake-llm/anthropic`, key: KEY });

async function setUp(api: Api, more: Json = {}) {
	await api.put('/assistant/config', {
		providers: [provider()],
		write_access: 'ask',
		wiki_access: true,
		shared_notes: true,
		daily_limit: 0,
		web: { access: false },
		...more
	});
}

const bar = (page: Page) => page.getByRole('complementary', { name: 'Assistant' });
const input = (page: Page) => page.getByLabel('Message to the assistant');
const cards = (page: Page) => page.locator('section[data-state]');

async function open(page: Page, path: string) {
	await page.goto(path);
	const toggle = page.getByRole('banner').getByRole('button', { name: 'Assistant', exact: true });
	if ((await toggle.getAttribute('aria-pressed')) !== 'true') await toggle.click();
	await expect(input(page)).toBeVisible();
	// The last conversation is there first; then a new one begins.
	await expect(bar(page).locator('[aria-busy="true"]')).toHaveCount(0);
	const fresh = bar(page).getByRole('button', { name: 'New conversation', exact: true });
	if (await fresh.isEnabled()) await fresh.click();
}
async function ask(page: Page, text: string) {
	await input(page).fill(text);
	await input(page).press('Enter');
	await expect(bar(page).getByText(text, { exact: true }).last()).toBeVisible();
}
const idle = (page: Page) => expect(page.getByRole('button', { name: 'Send', exact: true })).toBeVisible();

test.beforeAll(({}, info) => {
	origin = info.project.use.baseURL!;
});
test.afterAll(async ({ browser }) => {
	const context = await browser.newContext();
	const api = await signIn(context, origin);
	await api.put('/assistant/config', { providers: [] });
	await context.close();
});

test('an admin sets it up in the settings; until then nobody sees it', async ({ page, context, browser }) => {
	const api = await signIn(context, origin);
	await api.put('/assistant/config', { providers: [] });
	await script(page, [{ when: 'ping', reply: { calls: [{ name: 'ping', input: {} }] } }]);
	const other = await secondUser(browser, origin);
	await other.page.goto('/settings#look');
	await expect(other.page.getByRole('heading', { name: 'Appearance and language' })).toBeVisible();
	await expect(other.page.getByText('The assistant is off')).toHaveCount(0);

	await page.goto('/admin');
	await expect(page.getByRole('heading', { name: 'The assistant is off' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Assistant', exact: true })).toHaveCount(0);
	await page.getByRole('button', { name: 'Set up' }).click();
	const form = page.getByRole('form', { name: 'New provider' });
	await form.getByLabel('API key').fill('sk-wrong');
	await form.getByRole('button', { name: 'More settings' }).click();
	await form.getByLabel('Address').fill(`${origin}/dev/fake-llm/anthropic`);
	await form.getByRole('button', { name: 'Test connection' }).click();
	await expect(form.getByRole('status')).toContainText('does not accept the key');
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Test connection' }).click();
	await expect(form.getByRole('status')).toContainText('Works:');
	await form.getByRole('button', { name: 'Save' }).click();

	// It is there for everybody at once, also in a page that is open already.
	await expect(page.getByText('Key stored')).toBeVisible();
	await expect(page.getByRole('button', { name: 'Assistant', exact: true })).toBeVisible();
	await expect(other.page.getByRole('button', { name: 'Assistant', exact: true })).toBeVisible();
	await expect(other.page.getByText('Write access')).toHaveCount(0);

	// The switches are saved as they are set; the key never comes back.
	await page.getByRole('radio', { name: 'Off' }).click();
	await page.getByRole('checkbox', { name: 'Wiki access' }).click();
	await page.getByRole('checkbox', { name: 'Web access' }).click();
	await expect(page.getByLabel('Searches per answer')).toBeVisible();
	await expect
		.poll(async () => {
			const c = await api.get('/assistant/config');
			return [c.write_access, c.wiki_access, c.web.access];
		})
		.toEqual(['off', false, true]);
	expect(JSON.stringify(await api.get('/assistant/config'))).not.toContain(KEY);
	await other.context.close();
});

test('a question: steps in words, the answer, stop, and a reload in the middle', async ({ page, context, browser }) => {
	const api = await signIn(context, origin);
	await setUp(api);
	const project = await api.project('Talk');
	await api.task(project, 'Paint the fence');
	await script(page, [
		{ when: 'QQ-due', reply: { calls: [{ name: 'list_projects', input: {} }], usage: { input: 1200, output: 40 } } },
		{ when: 'result:list_projects', reply: { text: '**One** thing:\n\n- Paint the fence', chunk: 3, delay_ms: 15, usage: { input: 1500, output: 60 } } },
		{ when: 'QQ-hang', reply: { text: 'Let me think', chunk: 6, hang: true } },
		{ when: 'QQ-stop', reply: { text: 'step '.repeat(400) + 'end.', chunk: 5, delay_ms: 25 } },
		{ when: 'QQ-long', reply: { text: 'word '.repeat(120) + 'end.', chunk: 5, delay_ms: 25 } }
	]);
	await open(page, `/p/${project.key}/board`);
	await expect(bar(page).getByText(`Sees: ${project.name}`)).toBeVisible();

	// A suggestion fills the input and sends nothing.
	await bar(page).getByRole('button', { name: 'What is due this week?' }).click();
	await expect(input(page)).toHaveValue('What is due this week?');

	await ask(page, 'QQ-due today?');
	await expect(bar(page).getByLabel('done').first()).toBeVisible();
	await expect(bar(page).getByRole('strong')).toHaveText('One');
	await idle(page);
	await expect(bar(page).getByRole('button', { name: 'Usage of this conversation' })).toBeVisible();

	// Stop stands where Send was and reaches the server. The answer hangs after its first piece, which is there.
	const send = (await page.getByRole('button', { name: 'Send', exact: true }).boundingBox())!;
	await ask(page, 'QQ-hang');
	const stop = page.getByRole('button', { name: 'Stop', exact: true });
	await expect(stop).toBeEnabled();
	await expect(bar(page).getByText('Let me', { exact: true })).toBeVisible();
	await expect(bar(page).getByText('Writing…')).toBeVisible();
	expect(await stop.boundingBox()).toEqual(send);
	await stop.click();
	await expect(bar(page).getByText('Stopped.')).toBeVisible();
	await idle(page);
	await expect(input(page)).toBeFocused();
	await expect(bar(page).getByText('Let me', { exact: true })).toBeVisible();

	// The text grows while the turn runs (ten seconds, if nobody stops it); Stop ends it in the middle.
	await ask(page, 'QQ-stop');
	const steps = bar(page).getByText(/^step step/);
	const words = async () => (await steps.innerText()).split(' ').length;
	await expect(steps).toBeVisible();
	const first = await words();
	await expect.poll(words).toBeGreaterThan(first + 5);
	await expect(stop).toBeEnabled();
	await stop.click();
	await expect(bar(page).getByText('Stopped.')).toHaveCount(2);
	await idle(page);
	const kept = await words();
	expect(kept).toBeLessThan(400);
	await expect(steps).not.toContainText('end.');

	// The turn goes on without the page and is whole when it comes back.
	await ask(page, 'QQ-long');
	await expect(bar(page).getByText('word word')).toBeVisible();
	await expect(stop).toBeVisible();
	await expect(bar(page).getByText(/end\.$/)).toHaveCount(0);
	await page.reload();
	await expect(bar(page).getByText('QQ-hang')).toBeVisible();
	await expect(bar(page).getByText(/^(word ){120}end\.$/)).toBeVisible();
	await idle(page);
	expect(await words()).toBe(kept);

	// The same on another device; somebody else sees nothing of it.
	const second = await secondUser(browser, origin, olga);
	await open(second.page, `/p/${project.key}/board`);
	await bar(second.page).getByRole('button', { name: /Conversations/ }).click();
	await second.page.getByRole('list', { name: 'Conversations' }).getByRole('button').first().click();
	await expect(bar(second.page).getByText('Stopped.')).toHaveCount(2);
	const other = await secondUser(browser, origin);
	expect((await other.api.get('/assistant/conversations')).conversations).toEqual([]);
	await second.context.close();
	await other.context.close();
});

test('the panel is part of the page: it pushes, resizes, and leaves an open task alone', async ({ page, context }) => {
	const api = await signIn(context, origin);
	await setUp(api);
	const project = await api.project('Beside');
	const task = await api.task(project, 'Lay the tiles');
	await open(page, `/p/${project.key}/board`);
	const box = async () => (await bar(page).boundingBox())!;
	const main = (await page.locator('#main').boundingBox())!;
	expect(main.x + main.width).toBeLessThanOrEqual((await box()).x + 1);
	const before = (await box()).width;
	const handle = page.getByRole('separator', { name: 'Width of the assistant' });
	await handle.focus();
	await handle.press('ArrowLeft');
	await expect.poll(async () => (await box()).width).toBe(before + 16);
	await page.reload();
	await expect.poll(async () => (await box()).width).toBe(before + 16);

	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	await panel(page).getByRole('button', { name: 'Ask the assistant about this task' }).click();
	await expect(input(page)).toBeFocused();
	await expect(bar(page).getByText('Sees: Lay the tiles')).toBeVisible();
	// It slides in from the right, and under load the click above can come before it has arrived.
	const overlap = async () => {
		const drawer = (await panel(page).boundingBox())!;
		return drawer.x + drawer.width - (await box()).x;
	};
	await expect.poll(overlap).toBeLessThanOrEqual(1);
	// Letters are text here, not the task's shortcuts; Escape closes only where one is.
	await page.keyboard.type('status');
	await expect(input(page)).toHaveValue('status');
	await page.keyboard.press('Escape');
	await expect(bar(page)).toHaveCount(0);
	await expect(panel(page)).toBeVisible();
});

test('it is told what is open, unsaved text included', async ({ page, context }) => {
	const api = await signIn(context, origin);
	await setUp(api);
	const project = await api.project('Seen');
	const task = await api.task(project, 'Garden shed', { description: 'Two windows.' });
	await script(page, [{ when: 'QQ-see', reply: { text: 'I see.' } }]);
	await page.request.delete(`${origin}/dev/fake-llm/fake/requests`, { headers: { Origin: origin } });
	await open(page, `/p/${project.key}/board`);
	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	const sheet = panel(page);
	const region = sheet.getByRole('region', { name: 'Description' });
	await region.getByRole('button', { name: 'Edit' }).click();
	await region.getByRole('textbox').click();
	await page.keyboard.press('Control+End');
	await page.keyboard.type(' And a green door.');
	await expect(bar(page).getByText('Sees: Garden shed, with your unsaved text')).toBeVisible();
	await ask(page, 'QQ-see');
	await expect(bar(page).getByText('I see.')).toBeVisible();
	const requests = await (await page.request.get(`${origin}/dev/fake-llm/fake/requests`)).text();
	expect(requests).toContain(task.ref);
	expect(requests).toContain('And a green door.');
	// Asking has not closed the editor.
	await expect(region.getByRole('textbox')).toBeVisible();
});

const subtasks = (ref: string, titles: string[]) =>
	titles.map((title) => ({ op: 'create_task', parent: ref, title }));

async function treppe(api: Api): Promise<{ project: Project; task: Json }> {
	const project = await api.project('Stairs');
	const task = await api.task(project, 'Staircase', { description: 'Old wood.\nTwo flights.' });
	return { project, task };
}

test('a proposal: understood, applied, undone; one that is discarded changes nothing', async ({ page, context }) => {
	const api = await signIn(context, origin);
	await setUp(api);
	const { project, task } = await treppe(api);
	const ref = task.ref as string;
	const paint = await api.task(project, 'Painting');
	await script(page, [
		{
			when: 'QQ-plan',
			reply: {
				calls: [
					{
						name: 'propose_changes',
						input: {
							summary: 'Prepare the staircase',
							operations: [
								...subtasks(ref, ['Sand the steps', 'Fit the railing', 'Oil the wood']),
								{ op: 'add_dependency', task: ref, blocked_by: paint.ref },
								{ op: 'update_task', task: ref, priority: 'high', description: 'Old wood.\nThree flights.' }
							]
						}
					}
				]
			}
		},
		{ when: 'QQ-other', reply: { calls: [{ name: 'propose_changes', input: { summary: 'One more', operations: [{ op: 'create_task', project: project.key, title: 'Never made' }] } }] } },
		{ when: 'result:propose_changes', reply: { text: 'Have a look.' } }
	]);
	await open(page, `/p/${project.key}/board`);
	await ask(page, 'QQ-plan');
	const card = cards(page).first();
	await expect(card.getByRole('heading', { name: 'Prepare the staircase' })).toBeVisible();
	await expect(card.getByText('Create 3 subtasks under “Staircase”')).toBeVisible();
	await expect(card.getByText('“Staircase” will wait for “Painting”')).toBeVisible();
	await expect(card.getByText('Change “Staircase”')).toBeVisible();
	await card.getByText('What changes in the text').click();
	await expect(card.locator('ins')).toContainText('Three');
	await idle(page);
	expect((await api.get(`/tasks/${task.id}`)).subtasks ?? []).toHaveLength(0);

	// The card keeps its size, and Undo stands where Apply was.
	const height = (await card.boundingBox())!.height;
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveAttribute('data-state', 'applied');
	expect((await card.boundingBox())!.height).toBeCloseTo(height, 0);
	// The board behind follows by itself.
	await expect(page.locator('#main').getByText('Fit the railing')).toBeVisible();
	expect((await api.get(`/tasks/${task.id}`)).priority).toBe('high');

	await card.getByRole('button', { name: 'Undo' }).click();
	await expect(card).toHaveAttribute('data-state', 'undone');
	await expect(page.locator('#main').getByText('Fit the railing')).toHaveCount(0);
	expect((await api.get(`/tasks/${task.id}`)).description).toBe('Old wood.\nTwo flights.');

	await ask(page, 'QQ-other');
	await cards(page).nth(1).getByRole('button', { name: 'Discard' }).click();
	await expect(cards(page).nth(1)).toHaveAttribute('data-state', 'discarded');
	await page.reload();
	await expect(cards(page).nth(1).getByText('Discarded', { exact: true })).toBeVisible();
	await expect(cards(page).nth(1).getByRole('button', { name: 'Apply' })).toBeDisabled();
	await expect(page.locator('#main').getByText('Never made')).toHaveCount(0);
});

test('always allowed: the card arrives applied; an undo leaves what somebody changed since', async ({ page, context }) => {
	const api = await signIn(context, origin);
	await setUp(api, { write_access: 'always' });
	const { project, task } = await treppe(api);
	await script(page, [
		{ when: 'QQ-do', reply: { calls: [{ name: 'propose_changes', input: { summary: 'Two steps', operations: subtasks(task.ref as string, ['First step', 'Second step']) } }] } },
		{ when: 'result:propose_changes', reply: { text: 'Done.' } }
	]);
	await open(page, `/p/${project.key}/board`);
	await expect(bar(page).getByText('I make changes right away.')).toBeVisible();
	await ask(page, 'QQ-do');
	const card = cards(page).first();
	await expect(card.getByText('Applied without asking')).toBeVisible();
	await idle(page);
	const list = (await api.get(`/projects/${project.id}/tasks?include_subtasks=true`)) as unknown as Json[];
	const second = list.find((x) => x.title === 'Second step')!;
	await api.patch(`/tasks/${second.id}`, { title: 'Second step, changed' });
	await card.getByRole('button', { name: 'Undo' }).click();
	await expect(card.getByText('Partly undone')).toBeVisible();
	await expect(card.getByText(/^Stays:/)).toBeVisible();
	await expect(page.locator('#main').getByText('First step')).toHaveCount(0);
	await expect(page.locator('#main').getByText('Second step, changed')).toBeVisible();
});

test('a viewer gets no card: what they may not do is not offered', async ({ page, context, browser }) => {
	const api = await signIn(context, origin);
	await setUp(api);
	const { project, task } = await treppe(api);
	const other = await secondUser(browser, origin);
	await api.put(`/projects/${project.id}/members/${await api.userId(jonas.email)}`, { role: 'viewer' });
	await script(page, [
		{ when: 'QQ-try', reply: { calls: [{ name: 'propose_changes', input: { summary: 'Not allowed', operations: subtasks(task.ref as string, ['Nope']) } }] } },
		{ when: 'result:propose_changes', reply: { text: 'You can only look at this project.' } }
	]);
	await open(other.page, `/p/${project.key}/board`);
	await ask(other.page, 'QQ-try');
	await expect(bar(other.page).getByText('You can only look at this project.')).toBeVisible();
	await expect(bar(other.page).getByLabel('That did not work')).toBeVisible();
	await expect(cards(other.page)).toHaveCount(0);
	await other.context.close();
});

test('notes: a line with Undo, the list in the settings, and nobody else sees the personal ones', async ({ page, context, browser }) => {
	const api = await signIn(context, origin);
	await setUp(api);
	await script(page, [
		{ when: 'QQ-me', reply: { calls: [{ name: 'remember', input: { text: 'Olga is at home on Fridays', scope: 'personal' } }] } },
		{ when: 'QQ-all', reply: { calls: [{ name: 'remember', input: { text: 'The plumber is Mr. Rohr', scope: 'shared' } }] } },
		{ when: 'QQ-wrong', reply: { calls: [{ name: 'remember', input: { text: 'Olga likes green', scope: 'personal' } }] } },
		{ when: 'result:remember', reply: { text: 'Noted.' } }
	]);
	await open(page, '/');
	for (const q of ['QQ-me', 'QQ-all', 'QQ-wrong']) {
		await ask(page, q);
		await idle(page);
	}
	await expect(bar(page).getByText('Noted for everybody: The plumber is Mr. Rohr')).toBeVisible();
	await bar(page).getByRole('button', { name: 'Undo' }).last().click();
	await expect(bar(page).getByText('Undone')).toBeVisible();

	await page.goto('/settings#assistant');
	const mine = page.locator('[data-section=assistant]');
	await expect(mine.getByText('Olga is at home on Fridays')).toBeVisible();
	await expect(mine.getByText('Olga likes green')).toHaveCount(0);
	await mine.getByLabel('Your instructions').fill('Keep it short.');
	await mine.getByRole('button', { name: 'Save' }).click();
	await expect.poll(async () => (await api.get('/assistant/instructions')).instructions).toBe('Keep it short.');

	const other = await secondUser(browser, origin);
	await other.page.goto('/settings#assistant');
	const theirs = other.page.locator('[data-section=assistant]');
	await expect(theirs.getByText('The plumber is Mr. Rohr')).toBeVisible();
	await expect(theirs.getByText('Olga is at home on Fridays')).toHaveCount(0);
	await theirs.getByRole('button', { name: 'Edit note' }).click();
	await theirs.getByLabel('Note', { exact: true }).fill('The plumber is Mrs. Rohr');
	await theirs.getByRole('button', { name: 'Save' }).click();
	await expect(theirs.getByText('The plumber is Mrs. Rohr')).toBeVisible();
	await theirs.getByRole('button', { name: 'Delete note' }).click();
	await expect(theirs.getByText('Mrs. Rohr')).toHaveCount(0);
	await other.context.close();
});

test('the web: steps, sources in a new tab, and a mark that says what follows from it', async ({ page, context }) => {
	const api = await signIn(context, origin);
	await setUp(api, { write_access: 'always', web: { access: true } });
	const { project, task } = await treppe(api);
	const results = [{ url: 'https://www.example.org/glue', title: 'Tile glue compared' }];
	await script(page, [
		{ when: 'QQ-web', reply: { web: [{ search: 'tile glue price', results }], text: 'About 20 € a bag.', cite: true } },
		{ when: 'QQ-note', reply: { calls: [{ name: 'remember', input: { text: 'Olga buys glue in bags', scope: 'personal' } }] } },
		{ when: 'result:remember', reply: { text: 'If you like.' } },
		{ when: 'QQ-then', reply: { calls: [{ name: 'propose_changes', input: { summary: 'Buy glue', operations: subtasks(task.ref as string, ['Buy glue']) } }] } },
		{ when: 'result:propose_changes', reply: { text: 'Please check.' } }
	]);
	await open(page, `/p/${project.key}/board`);
	await expect(bar(page).getByRole('button', { name: 'Used the web' })).toHaveCount(0);
	await ask(page, 'QQ-web');
	await expect(bar(page).getByText('Searches the web: tile glue price')).toBeVisible();
	const source = bar(page).getByRole('link', { name: /Tile glue compared/ });
	await expect(source).toHaveAttribute('target', '_blank');
	await expect(source).toContainText('example.org');
	await idle(page);
	await bar(page).getByRole('button', { name: 'Used the web' }).click();
	await expect(page.getByText('asks before every change in this conversation')).toBeVisible();
	await page.keyboard.press('Escape');
	// What it wants to remember from now on it asks about, too.
	await ask(page, 'QQ-note');
	const line = bar(page).getByText('Shall I remember this about you? Olga buys glue in bags');
	await expect(line).toBeVisible();
	await idle(page);
	await bar(page).getByRole('button', { name: 'Yes', exact: true }).click();
	await expect(bar(page).getByText('Noted: Olga buys glue in bags')).toBeVisible();
	await expect(line).toHaveCount(0);
	// From now on it asks, although it may write.
	await ask(page, 'QQ-then');
	await expect(cards(page).getByText('It asks because this conversation has used the web')).toBeVisible();
});

test('a service provider with details from the web: where each comes from, applied, undone', async ({ page, context }) => {
	const api = await signIn(context, origin);
	await setUp(api, { write_access: 'always', web: { access: true } });
	const { project, task } = await treppe(api);
	const name = `Painter ${project.key}`;
	const site = `https://painter-${String(project.key).toLowerCase()}.example.org/contact`;
	const directory = 'https://directory.example.org/painters/musterstadt/1';
	await script(page, [
		{
			when: 'QQ-painter',
			reply: {
				web: [
					{ search: `${name} Musterstadt`, results: [{ url: site, title: 'Contact' }, { url: directory, title: 'Painters' }] },
					{ fetch: site, title: 'Contact', text: 'Call 0123 111111' }
				],
				calls: [
					{
						name: 'propose_changes',
						input: {
							summary: 'Add the painter and ask for a quote',
							operations: [
								{
									op: 'create_provider',
									name,
									trade: 'Painter',
									phone: '0123 111111',
									email: 'hello@painter.example.org',
									contact_person: 'Kim',
									website: new URL(site).origin,
									sources: { phone: site, email: directory, contact_person: 'person', website: site }
								},
								{ op: 'add_booking', task: task.ref, provider: name, state: 'requested' }
							]
						}
					}
				]
			}
		},
		{ when: 'result:propose_changes', reply: { text: 'I found no postal address.' } }
	]);
	await open(page, `/p/${project.key}/contractors?view=book`);
	const book = page.locator('#main');
	await ask(page, 'QQ-painter');
	await expect(bar(page).getByText(`Searches the web: ${name} Musterstadt`)).toBeVisible();
	const card = cards(page).first();
	await expect(card.getByText(`Add service provider “${name}” to the address book`)).toBeVisible();
	await expect(card.getByText('0123 111111')).toContainText('from their own website');
	await expect(card.getByText('hello@painter.example.org')).toContainText('from directory.example.org');
	await expect(card.getByText('Kim')).toContainText('you said so');
	await expect(card.getByRole('link', { name: /directory\.example\.org/ })).toHaveAttribute('href', directory);
	await expect(card.getByText('It asks because this conversation has used the web')).toBeVisible();
	await expect(card.getByText(`Add a booking to “Staircase”: ${name}`)).toBeVisible();
	await idle(page);
	await expect(book.getByText(name)).toHaveCount(0);

	// The open address book follows, although no live event tells of it.
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveAttribute('data-state', 'applied');
	await expect(book.getByText(name).first()).toBeVisible();
	const [made] = (await api.get(`/contractors?q=${encodeURIComponent(name)}`)) as unknown as Json[];
	expect(made).toMatchObject({ phone: '0123 111111', address: null });
	expect(made.note).toContain(`${site} (phone, website)`);
	await card.getByRole('button', { name: 'Undo' }).click();
	await expect(card).toHaveAttribute('data-state', 'undone');
	await expect(book.getByText(name)).toHaveCount(0);
});

// B-18: the provider binds the model's reasoning to the system prompt and the tools it was produced under. The
// scripted model thinks in every answer and refuses, as the real one does, reasoning that comes back under another
// prompt or other tools. So a conversation has to go on, without an error, when a setting changes and when a new
// build with another prompt is deployed in the middle of it.
test('a conversation goes on when a setting changes and a new build is deployed in the middle of it', async ({ page, context }) => {
	const api = await signIn(context, origin);
	await setUp(api);
	const project = await api.project('Frozen');
	await api.task(project, 'Paint the fence');
	await script(page, [
		// The newest first: a session that starts from the conversation's texts gets the earlier questions in its message.
		{ when: 'QQ-fourth', reply: { thinking: true, text: 'Nothing else.' } },
		{ when: 'QQ-third', reply: { thinking: true, text: 'And then the gate.' } },
		{ when: 'QQ-second', reply: { thinking: true, text: 'Still the fence.' } },
		{ when: 'result:list_tasks', times: 1, reply: { thinking: true, text: 'The fence is next.' } },
		{ when: 'QQ-first', times: 1, reply: { thinking: true, text: 'Looking.', calls: [{ name: 'list_tasks', input: { project: project.key } }] } }
	]);
	await page.request.delete(`${origin}/dev/fake-llm/fake/requests`, { headers: { Origin: origin } });
	await open(page, `/p/${project.key}/board`);
	await ask(page, 'QQ-first');
	await expect(bar(page).getByText('The fence is next.')).toBeVisible();
	await idle(page);

	// An admin changes what the prompt says, and a new build with another prompt and other tool descriptions starts.
	await setUp(api, { write_access: 'always', shared_instructions: 'Keep it short.' });
	const deployed = await page.request.post(`${origin}/dev/assistant/new-build?mark=e2e`, { headers: { Origin: origin } });
	expect(deployed.status()).toBe(204);
	await ask(page, 'QQ-second');
	await expect(bar(page).getByText('Still the fence.')).toBeVisible();
	await idle(page);

	type Sent = { system: unknown; tools: unknown; messages: unknown };
	const sent = async () => (await (await page.request.get(`${origin}/dev/fake-llm/fake/requests`)).json()) as Sent[];
	let requests = await sent();
	const prefix = (r: Sent) => JSON.stringify([r.system, r.tools]);
	expect(requests).toHaveLength(3);
	expect(prefix(requests[2])).toBe(prefix(requests[0]));
	const last = JSON.stringify(requests[2].messages);
	expect(last).toContain('"type":"thinking"');
	expect(last).toContain('Paint the fence');
	expect(last).toContain('changed since this conversation began');
	expect(last).toContain('Keep it short.');

	// Web research is switched on: the conversation gets the new tools and keeps what it read.
	await setUp(api, { write_access: 'always', shared_instructions: 'Keep it short.', web: { access: true } });
	await ask(page, 'QQ-third');
	await expect(bar(page).getByText('And then the gate.')).toBeVisible();
	await idle(page);
	requests = await sent();
	expect(requests).toHaveLength(4);
	expect(JSON.stringify(requests[3].tools)).toContain('web_search');
	expect(JSON.stringify(requests[3].system)).toContain('(build e2e)');
	expect(JSON.stringify(requests[3].messages)).toContain('Paint the fence');

	// The wiki is taken away: the conversation goes on from its texts, without a word about it.
	await setUp(api, { write_access: 'always', shared_instructions: 'Keep it short.', web: { access: true }, wiki_access: false });
	await ask(page, 'QQ-fourth');
	await expect(bar(page).getByText('Nothing else.')).toBeVisible();
	await idle(page);
	requests = await sent();
	expect(requests).toHaveLength(5);
	expect(JSON.stringify(requests[4].tools)).not.toContain('wiki_page');
	expect(JSON.stringify(requests[4].messages)).toContain('The fence is next.');
	// Nothing of all this was an error, and the whole conversation is still on the page.
	await expect(bar(page).getByText(/provider|Anbieter/i)).toHaveCount(0);
	await expect(bar(page).getByText('The fence is next.')).toBeVisible();
	await page.request.post(`${origin}/dev/assistant/new-build?mark=`, { headers: { Origin: origin } });
	await setUp(api);
});

test('without wiki access there is no wiki button, and errors are said in plain words', async ({ page, context }) => {
	const api = await signIn(context, origin);
	await setUp(api);
	const wiki = await api.post('/wiki/pages', { parent_path: '', title: `Heating ${Date.now()}`, body: 'Bleed it in autumn.' });
	await script(page, [
		// The later question first: without wiki access the conversation goes on from its texts (B-18), so the
		// message with QQ-busy also holds the earlier question.
		{ when: 'QQ-busy', reply: { status: 529, error: 'overloaded' } },
		{ when: 'Summarize this page.', reply: { text: 'In autumn.' } }
	]);
	await page.goto(`/wiki/${wiki.path}`);
	await page.getByRole('button', { name: 'Summarize', exact: true }).click();
	await expect(bar(page).getByText('In autumn.')).toBeVisible();
	await setUp(api, { wiki_access: false });
	await expect(page.getByRole('button', { name: 'Summarize', exact: true })).toHaveCount(0);
	await expect(bar(page).getByText(/^Sees:/)).toHaveCount(0);
	await ask(page, 'QQ-busy');
	await expect(bar(page).getByRole('alert')).toContainText('The provider is busy right now', { timeout: 20_000 });
	await setUp(api, { daily_limit: 1 });
	await ask(page, 'One more').catch(() => {});
	await expect(bar(page).getByText('The limit for today is used up. It starts again tomorrow.')).toBeVisible();
	// What only an admin can change comes with the way there.
	await bar(page).getByRole('status').getByRole('button', { name: 'Open settings' }).click();
	await expect(page).toHaveURL(/\/admin#assistant$/);
	await setUp(api);
});

/** An answer that searches the web and reads pages far longer than a page may be. */
const research = (n: number, pages = 3) => ({
	thinking: true,
	cite: true,
	text: `Answer ${n}: machine M${n} is the quietest.`,
	web: [
		{ search: `quiet dishwasher ${n}`, results: Array.from({ length: pages }, (_, p) => ({ url: `https://shop.example/machine-${n}-${p}`, title: `Machine ${n}/${p}` })) },
		...Array.from({ length: pages }, (_, p) => ({ fetch: `https://shop.example/machine-${n}-${p}`, title: `Machine ${n}/${p}`, text: `page-${n}-${p} `.repeat(20_000) }))
	]
});
const bounds = (page: Page, query: string) => page.request.post(`${origin}/dev/assistant/bounds?${query}`, { headers: { Origin: origin } });
type Sent = { tools: unknown; messages: unknown };
const sentTo = async (page: Page) => (await (await page.request.get(`${origin}/dev/fake-llm/fake/requests`)).json()) as Sent[];

test('a long conversation with web research simply goes on: a quiet line, never a limit', async ({ page, context }) => {
	const api = await signIn(context, origin);
	await setUp(api, { web: { access: true } });
	const project = await api.project('Long');
	// The model counts tokens by the size of each request; a conversation rolls over at 30,000 of them.
	expect((await bounds(page, 'roll=30000')).status()).toBe(204);
	await page.request.put(`${origin}/dev/fake-llm/fake/script`, {
		data: { key: KEY, meter: true, rules: [1, 2, 3, 4, 5, 6].map((n) => ({ when: `QQ-long-${n}:`, reply: research(n) })).reverse() },
		headers: { Origin: origin }
	});
	await page.request.delete(`${origin}/dev/fake-llm/fake/requests`, { headers: { Origin: origin } });
	await open(page, `/p/${project.key}/board`);
	const lines = bar(page).locator('[data-line="rolled"]');
	for (let n = 1; n <= 6; n++) {
		// A setting of the web tools changes in the middle: the conversation keeps going.
		if (n === 4) await setUp(api, { web: { access: true, page_tokens: 2000, max_pages: 3 } });
		await ask(page, `QQ-long-${n}: which one?`);
		await expect(bar(page).getByText(`Answer ${n}: machine M${n} is the quietest.`)).toBeVisible({ timeout: 20_000 });
		await idle(page);
		await expect(bar(page).getByRole('alert')).toHaveCount(0);
	}
	// Every answer adds three pages of 8,000 tokens: the record rolled over more than once, quietly.
	expect(await lines.count()).toBeGreaterThanOrEqual(2);
	await expect(lines.first()).toContainText('Long conversation: the assistant goes on with your questions');
	const requests = await sentTo(page);
	expect(requests).toHaveLength(6);
	const last = JSON.stringify(requests[5]);
	// What the model is told after a rollover: the questions, the answers and the pages, not what the pages said.
	const told = JSON.stringify(requests.find((r, i) => i > 0 && JSON.stringify(r.messages).includes('earlier conversation'))?.messages);
	expect(told).toContain('person: QQ-long-1: which one?');
	expect(told).toContain('you: Answer 1: machine M1 is the quietest.');
	expect(told).toContain('https://shop.example/machine-1-0');
	expect(told).not.toContain('page-1-0 ');
	expect(last).toContain('"max_content_tokens":2000');
	expect(last).toContain('"max_uses":3');
	// The usage says what the last answer did on the web.
	await bar(page).getByRole('button', { name: 'Usage of this conversation' }).click();
	const usage = page.getByRole('dialog', { name: 'Usage of this conversation' });
	await expect(usage).toContainText('Last answer');
	await expect(usage).toContainText('1 search, 3 pages read');
	await expect(usage).toContainText('sets older details aside and simply goes on');
	await page.keyboard.press('Escape');
	// It is all still there after a reload.
	await page.reload();
	await expect(bar(page).getByText('Answer 6: machine M6 is the quietest.')).toBeVisible();
	expect(await lines.count()).toBeGreaterThanOrEqual(2);
	await bounds(page, '');
	await setUp(api);
});

test('what goes wrong comes with a button that goes on, never with the advice to start over', async ({ page, context }) => {
	const api = await signIn(context, origin);
	await setUp(api);
	const project = await api.project('Buttons');
	await open(page, `/p/${project.key}/board`);
	const alert = bar(page).getByRole('alert').last();

	// The provider refuses a request: send it again.
	await script(page, [
		{ when: 'QQ-refused', times: 1, reply: { status: 400, error: 'messages: something this build does not know' } },
		{ when: 'QQ-refused', reply: { text: 'Now it works.' } }
	]);
	await ask(page, 'QQ-refused');
	await expect(alert).toContainText('The provider refused this request.');
	await expect(alert.getByRole('button', { name: 'Continue in a new conversation' })).toBeVisible();
	await expect(alert.getByRole('button', { name: 'Open settings' })).toBeVisible();
	await alert.getByRole('button', { name: 'Send again' }).click();
	await expect(bar(page).getByText('Now it works.')).toBeVisible();
	await idle(page);
	// An error that was resolved keeps its words and loses its buttons.
	await expect(bar(page).getByRole('alert').getByRole('button')).toHaveCount(0);

	// The answer hit its length limit: continue.
	await script(page, [
		{ when: 'QQ-cut', reply: { text: 'A long answer that stops in the', stop: 'max_tokens' } },
		{ when: 'Please continue.', reply: { text: 'middle and now ends.' } }
	]);
	await ask(page, 'QQ-cut');
	await expect(alert).toContainText('The answer became too long and was cut off.');
	await alert.getByRole('button', { name: 'Continue', exact: true }).click();
	await expect(bar(page).getByText('middle and now ends.')).toBeVisible();
	await idle(page);

	// Stopped: continue.
	await script(page, [
		{ when: 'QQ-stop', times: 1, reply: { text: 'I begin and', hang: true } },
		{ when: 'Please continue.', reply: { text: 'I end.' } }
	]);
	await ask(page, 'QQ-stop');
	await page.getByRole('button', { name: 'Stop', exact: true }).click();
	await expect(bar(page).getByText('Stopped.')).toBeVisible();
	await bar(page).getByRole('button', { name: 'Continue', exact: true }).click();
	await expect(bar(page).getByText('I end.')).toBeVisible();
	await idle(page);

	// Refused again and again: the conversation goes on in a new one that knows its texts, with one click.
	await script(page, [
		{ when: 'QQ-stuck', times: 2, reply: { status: 400, error: 'no' } },
		{ when: 'QQ-stuck', reply: { text: 'Here it goes on.' } }
	]);
	await page.request.delete(`${origin}/dev/fake-llm/fake/requests`, { headers: { Origin: origin } });
	await ask(page, 'QQ-stuck');
	await alert.getByRole('button', { name: 'Continue in a new conversation' }).click();
	await expect(bar(page).locator('[data-line="carried"]')).toHaveText('Continues “QQ-refused”');
	await expect(bar(page).getByText('Here it goes on.')).toBeVisible();
	await idle(page);
	await expect(bar(page).getByText('Now it works.')).toHaveCount(0);
	const requests = await sentTo(page);
	const told = JSON.stringify(requests[requests.length - 1].messages);
	expect(told).toContain('person: QQ-cut');
	expect(told).toContain('you: Now it works.');
	// Nothing anywhere tells anybody to begin anew.
	await expect(bar(page).getByText(/start a new|begin a new/i)).toHaveCount(0);

	// What only the settings can fix comes with the way there, for an admin.
	await script(page, [{ when: 'QQ-key', reply: { status: 401, error: 'invalid x-api-key' } }]);
	await ask(page, 'QQ-key');
	await expect(alert).toContainText('The provider does not accept the key.');
	await expect(alert.getByRole('button', { name: 'Open settings' })).toBeVisible();
});

// A picture drawn here and a PDF of one page: small, and really what they say they are.
const PNG = Buffer.from(
	'iVBORw0KGgoAAAANSUhEUgAAAAoAAAAGCAIAAAB1kpiRAAAAEUlEQVR4nGPYVxGFBzEMXmkAKOhdwT5RggEAAAAASUVORK5CYII=',
	'base64'
);
const PDF = Buffer.from('%PDF-1.4\n1 0 obj <</Type/Page>> endobj\ntrailer <<>>\n%%EOF');
const picture = (name: string) => ({ name, mimeType: 'image/png', buffer: PNG });

/** What a drag from the desktop or the clipboard carries. */
const carried = (page: Page, name: string, text = '') =>
	page.evaluateHandle(
		({ data, name, text }) => {
			const t = new DataTransfer();
			t.items.add(new File([Uint8Array.from(atob(data), (c) => c.charCodeAt(0))], name, { type: 'image/png' }));
			if (text) t.setData('text/plain', text);
			return t;
		},
		{ data: PNG.toString('base64'), name, text }
	);

test('files: chosen, dropped, pasted, removed, sent, and still there after a reload', async ({ page, context, browser }) => {
	const api = await signIn(context, origin);
	await setUp(api);
	const project = await api.project('Files');
	const task = await api.task(project, 'Tile the floor');
	await script(page, [
		{ when: 'result:propose_changes', reply: { text: 'Two files are ready.' } },
		{
			when: 'QQ-file-it',
			reply: {
				calls: [
					{
						name: 'propose_changes',
						input: {
							summary: 'File the quote',
							operations: [{ op: 'add_attachment', task: task.ref, file: 'att2', name: 'Quote for the floor' }]
						}
					}
				]
			}
		},
		{ when: '[pdf att2 quote.pdf]', reply: { text: 'A wall and a quote.' } },
		{ when: 'QQ-only-words', reply: { text: 'Just words.' } }
	]);
	await open(page, `/p/${project.key}/board`);
	const panel = bar(page);
	const attached = panel.getByRole('list', { name: 'Goes with your message' });
	const send = page.getByRole('button', { name: 'Send', exact: true });

	// The dialog of the desktop: pictures and documents at once.
	const chooser = page.waitForEvent('filechooser');
	await panel.getByRole('button', { name: 'Attach pictures or files' }).click();
	await (await chooser).setFiles([picture('wall.png'), { name: 'quote.pdf', mimeType: 'application/pdf', buffer: PDF }]);
	await expect(attached.getByRole('listitem')).toHaveCount(2);
	await expect(panel.getByRole('progressbar')).toHaveCount(0);
	await expect(send).toBeEnabled();

	// Dropped anywhere on the panel; one the assistant cannot read says why and keeps nothing from being sent.
	const drag = await carried(page, 'dropped.png');
	await panel.dispatchEvent('dragenter', { dataTransfer: drag });
	await expect(panel.getByText('Drop to show it to the assistant')).toBeVisible();
	await panel.dispatchEvent('drop', { dataTransfer: drag });
	await expect(panel.getByText('Drop to show it to the assistant')).toHaveCount(0);
	await expect(attached.getByRole('listitem')).toHaveCount(3);
	await page.locator('[data-attach="any"]').setInputFiles({ name: 'costs.docx', mimeType: 'application/zip', buffer: Buffer.from('PK\x03\x04 word') });
	await expect(panel.getByRole('alert')).toContainText('costs.docx: It can only read pictures, PDFs and text files.');

	// Pasted: a picture is attached, a copied table with its picture stays text.
	const paste = async (name: string, text?: string) =>
		(await carried(page, name, text)).evaluate((data) => {
			const e = new ClipboardEvent('paste', { bubbles: true, cancelable: true });
			// Firefox leaves the files out of an event a page makes itself.
			Object.defineProperty(e, 'clipboardData', { value: data });
			document.activeElement!.dispatchEvent(e);
		});
	await input(page).focus();
	await paste('image.png');
	await expect(attached.getByRole('listitem')).toHaveCount(4);
	await paste('table.png', 'a table');
	await expect(attached.getByRole('listitem')).toHaveCount(4);
	await panel.getByRole('button', { name: 'Remove dropped.png' }).click();
	await panel.getByRole('button', { name: 'Remove image.png' }).click();
	await expect(attached.getByRole('listitem')).toHaveCount(2);

	// Files alone are a message.
	await send.click();
	await expect(panel.getByText('A wall and a quote.')).toBeVisible();
	await expect(attached).toHaveCount(0);
	await expect(panel.getByRole('alert')).toHaveCount(0);
	await idle(page);

	// They are part of the conversation: after a reload, enlarged, downloaded; and nobody else's.
	await page.reload();
	const wall = panel.getByRole('button', { name: 'Enlarge wall.png' });
	await wall.click();
	await expect(page.getByRole('dialog', { name: 'wall.png' })).toBeVisible();
	const address = (await page.getByRole('dialog', { name: 'wall.png' }).getByRole('img').getAttribute('src'))!;
	await page.keyboard.press('Escape');
	await expect(wall).toBeFocused();
	const download = page.waitForEvent('download');
	await panel.getByRole('link', { name: /quote\.pdf/ }).click();
	expect((await download).suggestedFilename()).toBe('quote.pdf');
	const other = await secondUser(browser, origin);
	expect((await context.request.get(address)).status()).toBe(200);
	expect((await other.context.request.get(address)).status()).toBe(404);
	await other.context.close();

	// The quote is filed on the task it is for, and taken away again.
	await ask(page, 'QQ-file-it');
	const card = cards(page);
	await expect(card).toContainText(`Put the file “Quote for the floor.pdf” on “${task.title}”`);
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveAttribute('data-state', 'applied');
	const names = async () => (await api.get(`/tasks/${task.id}`)).attachments.map((a: Json) => a.filename);
	expect(await names()).toEqual(['Quote for the floor.pdf']);
	await card.getByRole('button', { name: 'Undo' }).click();
	await expect(card).toHaveAttribute('data-state', 'undone');
	expect(await names()).toEqual([]);

	// A model that cannot look at pictures: no "+" at all.
	await api.put('/assistant/config', {
		providers: [{ kind: 'openai-compatible', base_url: `${origin}/dev/fake-llm/openai/v1`, model: 'small', key: KEY }]
	});
	await expect(panel.getByRole('button', { name: 'Attach pictures or files' })).toHaveCount(0);
});

test('files on a phone: camera, pictures and files are one tap from the "+"', async ({ browser }) => {
	const mobile = await phone(browser, origin);
	const page = mobile.page;
	await setUp(mobile.api);
	const project = await mobile.api.project('Snap');
	// The panel opens with the last conversation: here there is none, whatever ran before.
	for (const c of (await mobile.api.get('/assistant/conversations')).conversations)
		await mobile.api.delete(`/assistant/conversations/${c.id}`);
	await script(page, [{ when: '[image image/jpeg 10x6]', reply: { text: 'A small wall.' } }]);
	await page.goto(`/m/${project.key}/board`);
	await page.getByRole('list', { name: 'Main areas' }).getByRole('button', { name: 'Assistant' }).tap();
	const screen = page.getByRole('region', { name: 'Assistant' });
	const plus = screen.getByRole('button', { name: 'Attach something' });
	const menu = page.getByRole('dialog', { name: 'Attach something' });
	for (const [choice, accept, capture] of [
		['Camera', 'image/*', 'environment'],
		['Photo or picture', 'image/*', null],
		['File', /^application\/pdf,text\/plain/, null]
	] as const) {
		await plus.tap();
		const entry = menu.getByRole('button', { name: choice, exact: true });
		await expect.poll(async () => (await entry.boundingBox())!.height).toBeGreaterThanOrEqual(44); // once it has opened
		const chooser = page.waitForEvent('filechooser');
		await entry.tap();
		const field = (await chooser).element();
		if (typeof accept === 'string') expect(await field.getAttribute('accept')).toBe(accept);
		else expect(await field.getAttribute('accept')).toMatch(accept);
		expect(await field.getAttribute('capture')).toBe(capture);
		await expect(menu).toHaveCount(0);
		if (choice === 'Camera') await (await chooser).setFiles(picture('photo.png'));
	}
	await expect(screen.getByRole('progressbar')).toHaveCount(0);
	// The keyboard stays away: the picture alone may be the question.
	await expect(input(page)).not.toBeFocused();
	await page.getByRole('button', { name: 'Send', exact: true }).tap();
	await expect(screen.getByText('A small wall.')).toBeVisible();
	await expect(screen.getByRole('button', { name: 'Enlarge photo.png' })).toBeVisible();
	await mobile.context.close();
});

test('on a phone: a tab of its own that knows where one comes from, a card under the thumb', async ({ browser }) => {
	const mobile = await phone(browser, origin);
	await setUp(mobile.api);
	const { project, task } = await treppe(mobile.api);
	const plumber = `Pipes ${project.key}`;
	await script(mobile.page, [
		{ when: 'QQ-phone', reply: { calls: [{ name: 'propose_changes', input: { summary: 'One step', operations: subtasks(task.ref as string, ['Measure']) } }] } },
		{
			when: 'QQ-plumber',
			reply: { calls: [{ name: 'propose_changes', input: { summary: 'A plumber', operations: [{ op: 'create_provider', name: plumber, trade: 'Plumber' }] } }] }
		},
		{ when: 'result:propose_changes', reply: { text: `See ${task.ref}.` } }
	]);
	const page = mobile.page;
	const tabs = page.getByRole('list', { name: 'Main areas' });
	const tab = tabs.getByRole('button', { name: 'Assistant' });
	const screen = page.getByRole('region', { name: 'Assistant' });
	const details = page.getByRole('dialog', { name: 'Task details' });

	// No assistant, no tab.
	await mobile.api.put('/assistant/config', { providers: [] });
	await page.goto(`/m/${project.key}/board`);
	await expect(page.getByRole('main').getByRole('tab').first()).toBeVisible();
	await expect(tabs.getByRole('listitem')).toHaveCount(3);
	await setUp(mobile.api);
	await expect(tabs.getByRole('listitem')).toHaveCount(4);

	// The tab: no keyboard comes up, so the tabs stay. "Back" and the project's tab lead to where one was.
	await tab.tap();
	await expect(screen).toBeVisible();
	await expect(tab).toHaveAttribute('aria-current', 'page');
	await expect(screen.getByText(`Sees: ${project.name}`)).toBeVisible();
	await expect(input(page)).not.toBeFocused();
	await page.goBack();
	await expect(screen).toHaveCount(0);
	await tab.tap();
	await expect(screen).toBeVisible();
	await tabs.getByRole('link', { name: 'Project' }).tap();
	await expect(screen).toHaveCount(0);
	await expect(page).toHaveURL(/\/board$/);

	// From a task: it knows the task, and the arrow leads back to it.
	await page.goto(`/m/${project.key}/board?task=${task.ref}`);
	await details.getByRole('button', { name: 'Ask the assistant about this task' }).tap();
	await expect(input(page)).toBeFocused();
	await expect(tabs).toBeHidden();
	await expect(screen.getByText(/^Sees: /)).toContainText(task.title as string);
	await screen.getByRole('button', { name: 'Back', exact: true }).tap();
	await expect(screen).toHaveCount(0);
	await expect(details).toBeVisible();
	await page.goBack();

	// A reload, and starting the app again, lead back into it.
	await page.goto(`/m/${project.key}/board`);
	await tab.tap();
	await expect(screen).toBeVisible();
	await page.reload();
	await expect(screen).toBeVisible();
	await page.goto('/');
	await expect(screen).toBeVisible();
	await page.getByLabel('Message to the assistant').fill('QQ-phone');
	await page.getByRole('button', { name: 'Send', exact: true }).tap();
	const apply = cards(page).getByRole('button', { name: 'Apply' });
	expect((await apply.boundingBox())!.height).toBeGreaterThanOrEqual(44);
	await apply.tap();
	await expect(cards(page)).toHaveAttribute('data-state', 'applied');
	// A link leads to the page, and closing that back to the answer.
	await screen.getByRole('link', { name: task.ref as string }).tap();
	await expect(screen).toHaveCount(0);
	await expect(details).toBeVisible();
	await details.getByRole('button', { name: 'Close' }).first().tap();
	await expect(screen.getByRole('link', { name: task.ref as string })).toBeVisible();

	// A card about a service provider leads to the address book, a tab inside a view of the project.
	await input(page).fill('QQ-plumber');
	await page.getByRole('button', { name: 'Send', exact: true }).tap();
	const card = cards(page).last();
	await card.getByRole('button', { name: 'Apply' }).tap();
	await expect(card).toHaveAttribute('data-state', 'applied');
	const book = async () => {
		await card.getByRole('link', { name: new RegExp(plumber) }).tap();
		await expect(screen).toHaveCount(0);
		await expect(page).toHaveURL(new RegExp(`/m/${project.key}/contractors\\?view=book$`));
		await expect(page.getByRole('navigation', { name: /^Views of/ }).locator('[aria-current]')).toHaveText(/Service providers/);
		await expect(page.getByRole('main').getByRole('tab', { name: 'Address book' })).toHaveAttribute('aria-selected', 'true');
		await expect(page.getByRole('main').getByText(plumber).first()).toBeVisible();
	};
	await book();
	// Also when the address book is what lies under the assistant.
	await tab.tap();
	await expect(screen).toBeVisible();
	await book();
	await mobile.context.close();
});

test('the hint of a new version takes the tap over the assistant, too', async ({ page, context, browser }) => {
	const api = await signIn(context, origin);
	await setUp(api);
	const project = await api.project('Newer');
	await deploy(page);
	await open(page, `/p/${project.key}/board`);
	await takesTheTap(page, false);

	const mobile = await phone(browser, origin);
	await deploy(mobile.page);
	for (const [width, height] of [[390, 844], [844, 390]]) {
		await mobile.page.setViewportSize({ width, height });
		await mobile.page.goto(`/m/${project.key}/board`);
		await mobile.page.getByRole('list', { name: 'Main areas' }).getByRole('button', { name: 'Assistant' }).tap();
		await expect(input(mobile.page)).toBeVisible();
		await takesTheTap(mobile.page, true);
	}
	await mobile.context.close();
});
