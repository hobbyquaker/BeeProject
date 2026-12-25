// The demo data of the guide: four friends plan a film night; beside it a school talk and a room
// to redo. All invented. Everything goes through the API, as the people themselves.
import { faces } from './faces.mjs';

const texts = {
	de: {
		film: 'Filmnacht',
		talk: 'Referat Vulkane',
		room: 'Mein Zimmer, aber gut',
		currency: 'EUR',
		projector: 'Beamer ausleihen',
		projectorText: 'Emres Onkel hat einen. Er weiß es nur noch nicht.',
		screen: 'Leinwand bauen',
		sheet: 'Bettlaken auftreiben',
		wood: 'Holzlatten zusägen',
		staple: 'Laken festtackern',
		invite: 'Einladungen verschicken',
		inviteText:
			'Wer schon Bescheid weiß:\n\n- [x] Lina\n- [x] Samir\n- [x] Theo\n- [ ] Nora\n- [ ] Die Neue aus der 8b\n- [ ] Theos Bruder (seufz)\n',
		snacks: 'Snacks besorgen',
		place: 'Ort klären',
		where: 'Wo schauen wir?',
		garage: 'Garage',
		garageText: 'Viel Platz, aber kalt',
		living: 'Wohnzimmer',
		livingText: 'Warm, aber mit Eltern',
		clear: 'Garage ausräumen',
		blankets: 'Decken sammeln',
		parents: 'Eltern ins Kino schicken',
		test: 'Testlauf: Bild und Ton',
		pick: 'Film aussuchen, ohne Streit',
		neighbours: 'Nachbarn vorwarnen',
		playlist: 'Playlist für davor',
		buy: [
			['Popcorn-Mais', 2, 249],
			['Chips', 6, 179],
			['Limo, Kiste', 1, 1199],
			['Gummibärchen', 4, 99]
		],
		staples: ['Tackernadeln', 1, 349],
		comment: '@Emre Onkel schon gefragt?',
		reply: 'Ja! Freitag kann ich ihn abholen.',
		talkTasks: ['Thema eingrenzen', 'Bilder suchen', 'Folien bauen', 'Laut üben, mit Uhr', 'Modellvulkan testen (draußen!)'],
		roomTasks: ['Alles ausmisten', 'Farbe aussuchen', 'Wand streichen', 'Schreibtisch ans Fenster', 'Lichterkette aufhängen'],
		ask: 'Was fehlt noch bis zur Filmnacht?',
		answer:
			'Am meisten hängt an diesen drei:\n\n1. **Ort klären:** Garage oder Wohnzimmer? Drei Aufgaben warten darauf.\n2. **Beamer ausleihen:** Emre ist dran. Ohne Beamer kein Testlauf.\n3. **Einladungen verschicken:** Drei Leute wissen noch nichts.',
		askPlan: 'Was gehört alles zum Testlauf?',
		plan: 'Testlauf in kleinen Schritten',
		planSteps: ['Beamer anschließen', 'Ton in der letzten Reihe prüfen', 'Popcorn vorkosten'],
		planItem: 'Verlängerungskabel',
		planAnswer: 'Schau mal, ob das so passt.'
	},
	en: {
		film: 'Movie night',
		talk: 'Volcano talk',
		room: 'My room, but good',
		currency: 'GBP',
		projector: 'Borrow a projector',
		projectorText: 'Emre’s uncle has one. He just doesn’t know yet.',
		screen: 'Build the screen',
		sheet: 'Find a bed sheet',
		wood: 'Saw the wood',
		staple: 'Staple the sheet on',
		invite: 'Send the invites',
		inviteText:
			'Who has been told:\n\n- [x] Lina\n- [x] Samir\n- [x] Theo\n- [ ] Nora\n- [ ] The new girl in 8b\n- [ ] Theo’s brother (sigh)\n',
		snacks: 'Get the snacks',
		place: 'Sort out a place',
		where: 'Where do we watch?',
		garage: 'Garage',
		garageText: 'Lots of space, but cold',
		living: 'Living room',
		livingText: 'Warm, but has parents in it',
		clear: 'Clear out the garage',
		blankets: 'Collect blankets',
		parents: 'Send the parents out',
		test: 'Test run: picture and sound',
		pick: 'Pick a film without a fight',
		neighbours: 'Warn the neighbours',
		playlist: 'Playlist for before',
		buy: [
			['Popcorn kernels', 2, 199],
			['Crisps', 6, 150],
			['Lemonade, crate', 1, 899],
			['Gummy bears', 4, 100]
		],
		staples: ['Staples', 1, 299],
		comment: '@Emre have you asked your uncle?',
		reply: 'Yes! I can pick it up on Friday.',
		talkTasks: ['Narrow it down', 'Find pictures', 'Make the slides', 'Practise out loud, with a timer', 'Test the model volcano (outside!)'],
		roomTasks: ['Throw things out', 'Pick a colour', 'Paint the wall', 'Move the desk to the window', 'Hang up the fairy lights'],
		ask: 'What’s left to do before movie night?',
		answer:
			'These three matter most:\n\n1. **Sort out a place:** garage or living room? Three tasks are waiting for that.\n2. **Borrow a projector:** Emre is on it. No projector, no test run.\n3. **Send the invites:** three people still don’t know.',
		askPlan: 'What do we need to do for the test run?',
		plan: 'The test run in small steps',
		planSteps: ['Connect the projector', 'Check the sound in the back row', 'Taste the popcorn'],
		planItem: 'Extension lead',
		planAnswer: 'Have a look and see if that works for you.'
	}
};

export const people = ['mila', 'emre', 'zoe', 'finn'];
const nameOf = (who) => who[0].toUpperCase() + who.slice(1);
export const account = (who) => ({ email: `${who}@example.org`, name: nameOf(who) });

/** Someone who talks to the API. */
async function person(browser, base, who) {
	const context = await browser.newContext({ baseURL: base, extraHTTPHeaders: { Origin: base } });
	const login = await context.request.post('/auth/dev-login', { data: account(who) });
	if (!login.ok()) throw new Error(`dev login of ${who}: ${login.status()}`);
	const call = async (method, path, data) => {
		const answer = await context.request.fetch(`/api/v1${path}`, { method, data });
		if (!answer.ok()) throw new Error(`${method} ${path}: ${answer.status()} ${await answer.text()}`);
		return answer.status() === 204 ? null : answer.json();
	};
	return { context, call, id: (await call('GET', '/me')).id };
}

async function picture(browser, person, svg) {
	const page = await browser.newPage({ viewport: { width: 384, height: 384 } });
	await page.setContent(`<body style="margin:0">${svg}`);
	const buffer = await page.screenshot();
	await page.close();
	const answer = await person.context.request.put('/api/v1/me/avatar', {
		multipart: { file: { name: 'face.png', mimeType: 'image/png', buffer } }
	});
	if (!answer.ok()) throw new Error(`avatar: ${answer.status()}`);
}

/** The day `days` from now, and the first Saturday that is at least that far away. */
const day = (days) => new Date(Date.now() + days * 864e5).toLocaleDateString('sv-SE');
function saturday(days) {
	const d = new Date(Date.now() + days * 864e5);
	d.setDate(d.getDate() + ((6 - d.getDay() + 7) % 7));
	return d.toLocaleDateString('sv-SE');
}

/** Fills an empty instance. Returns the refs of the tasks by the names used here, and the texts. */
export async function fill(browser, base, locale) {
	const t = texts[locale];
	const who = {};
	for (const p of people) {
		who[p] = await person(browser, base, p);
		await picture(browser, who[p], faces[p]);
	}
	const { mila, emre, zoe, finn } = who;
	const refs = {};
	const ids = {};

	async function project(owner, key, name, color, target, members) {
		const { id } = await owner.call('POST', '/projects', { key, name, locale, currency: t.currency, target_date: target });
		await owner.call('PATCH', `/projects/${id}`, { color });
		for (const m of members) await owner.call('PUT', `/projects/${id}/members/${m.id}`, { role: 'member' });
		const { statuses } = await owner.call('GET', `/projects/${id}`);
		// Idea, to be refined, ready, in progress, done.
		const [idea, refine, ready, active, done] = statuses.map((s) => s.id);
		return { id, status: { idea, refine, ready, active, done } };
	}
	async function task(p, by, name, title, status, more = {}) {
		const made = await by.call('POST', `/projects/${p.id}/tasks`, { title, status_id: p.status[status], ...more });
		if (name) ((refs[name] = made.ref), (ids[name] = made.id));
		return made.id;
	}

	const film = await project(mila, 'FILM', t.film, 'lavender', saturday(12), [emre, zoe, finn]);
	await task(film, mila, 'neighbours', t.neighbours, 'done', { assignee_ids: [zoe.id] });
	await task(film, mila, 'projector', t.projector, 'active', {
		assignee_ids: [emre.id],
		priority: 'high',
		planned_start_date: day(-1),
		due_date: day(4),
		description: t.projectorText
	});
	await task(film, mila, 'snacks', t.snacks, 'ready', { assignee_ids: [finn.id], planned_start_date: day(6), due_date: day(9) });
	await task(film, mila, 'screen', t.screen, 'ready', { priority: 'high', assignee_ids: [mila.id, finn.id], planned_start_date: day(0), due_date: day(6) });
	const sub = { parent_id: ids.screen };
	await task(film, mila, 'sheet', t.sheet, 'done', { ...sub, assignee_ids: [mila.id] });
	await task(film, mila, 'wood', t.wood, 'ready', { ...sub, assignee_ids: [finn.id], planned_start_date: day(1), due_date: day(3) });
	await task(film, mila, 'staple', t.staple, 'ready', { ...sub, assignee_ids: [mila.id], planned_start_date: day(4), due_date: day(6) });
	await task(film, mila, 'place', t.place, 'ready', { assignee_ids: [zoe.id], priority: 'high', due_date: day(3) });
	await task(film, mila, 'invite', t.invite, 'active', { assignee_ids: [mila.id], description: t.inviteText, planned_start_date: day(-2), due_date: day(5) });
	await task(film, mila, 'clear', t.clear, 'ready', { assignee_ids: [zoe.id, emre.id], planned_start_date: day(6), due_date: day(9) });
	await task(film, mila, 'blankets', t.blankets, 'ready', { assignee_ids: [finn.id] });
	await task(film, mila, 'parents', t.parents, 'ready', { assignee_ids: [mila.id] });
	await task(film, mila, 'test', t.test, 'ready', { assignee_ids: [emre.id], planned_start_date: day(8), due_date: day(10) });
	await task(film, mila, 'pick', t.pick, 'idea');
	await task(film, mila, 'playlist', t.playlist, 'idea');

	for (const [waits, blocker] of [['staple', 'wood'], ['staple', 'sheet'], ['test', 'projector'], ['test', 'screen']])
		await mila.call('POST', `/tasks/${ids[waits]}/dependencies`, { blocked_by_id: ids[blocker] });
	const decision = await zoe.call('POST', `/tasks/${ids.place}/decisions`, {
		question: t.where,
		options: [
			{ title: t.garage, description: t.garageText },
			{ title: t.living, description: t.livingText }
		]
	});
	const [garage, living] = decision.options.map((o) => o.id);
	for (const [name, option] of [['clear', garage], ['blankets', garage], ['parents', living]])
		await mila.call('POST', `/tasks/${ids[name]}/option-dependencies`, { option_id: option });
	for (const [name, quantity, unit_price_cents] of t.buy)
		await finn.call('POST', `/tasks/${ids.snacks}/shopping-items`, { name, quantity, unit_price_cents });
	const [name, quantity, unit_price_cents] = t.staples;
	await mila.call('POST', `/tasks/${ids.staple}/shopping-items`, { name, quantity, unit_price_cents });
	await mila.call('POST', `/tasks/${ids.projector}/comments`, { body: t.comment });
	await emre.call('POST', `/tasks/${ids.projector}/comments`, { body: t.reply });

	const states = ['done', 'active', 'ready', 'ready', 'idea'];
	const talk = await project(mila, 'TALK', t.talk, 'peach', day(20), [zoe]);
	for (const [i, title] of t.talkTasks.entries())
		await task(talk, mila, null, title, states[i], { assignee_ids: [i % 2 ? zoe.id : mila.id] });
	const room = await project(mila, 'ROOM', t.room, 'lagoon', null, []);
	for (const [i, title] of t.roomTasks.entries()) await task(room, mila, null, title, states[i]);

	// `as.zoe('POST', …)`: for a picture that needs something to have happened.
	const as = Object.fromEntries(people.map((p) => [p, who[p].call]));

	/**
	 * Has the assistant there while `during` runs, with the scripted model as its provider. The other
	 * pictures show the app without it, as it is when nobody has set it up.
	 */
	async function withAssistant(during) {
		const key = 'scripted';
		const say = (when, reply) => ({ when, reply });
		const rules = [
			say(t.ask, { calls: [{ name: 'get_todo', input: { project: 'FILM' } }] }),
			say('result:get_todo', { text: t.answer }),
			say(t.askPlan, {
				calls: [
					{
						name: 'propose_changes',
						input: {
							summary: t.plan,
							operations: [
								...t.planSteps.map((title) => ({ op: 'create_task', parent: refs.test, title })),
								{ op: 'add_shopping_item', task: refs.test, name: t.planItem }
							]
						}
					}
				]
			}),
			say('result:propose_changes', { text: t.planAnswer })
		];
		const answer = await mila.context.request.put('/dev/fake-llm/fake/script', { data: { key, rules } });
		if (!answer.ok()) throw new Error(`script of the assistant: ${answer.status()}`);
		await mila.call('PUT', '/assistant/config', {
			providers: [{ kind: 'anthropic', base_url: `${base}/dev/fake-llm/anthropic`, key }],
			write_access: 'ask'
		});
		try {
			return await during();
		} finally {
			await mila.call('PUT', '/assistant/config', { providers: [] });
		}
	}
	return { refs, ids, decision, t, as, withAssistant };
}
