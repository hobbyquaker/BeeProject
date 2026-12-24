/**
 * The assistant as the rest of the app knows it: whether it is there, whether its panel is open, and
 * the way for a button anywhere on the page to ask it something.
 *
 *   {#if assistant.ready}<Button onclick={() => assistant.ask('…')}>…</Button>{/if}
 *
 * Until an admin has set up a provider `ready` is false and nothing of it is to be seen.
 */
import { goto } from '$app/navigation';
import { page } from '$app/state';
import { api, type AssistantStatus } from '$lib/api';
import { live } from '$lib/stores/live.svelte';
import { chat } from './chat.svelte';

const OPEN_KEY = 'bee.assistant.open';
const WIDTH_KEY = 'bee.assistant.width';

function read(key: string): string | null {
	try {
		return localStorage.getItem(key);
	} catch {
		return null;
	}
}
function write(key: string, value: string) {
	try {
		localStorage.setItem(key, value);
	} catch {
		// not remembered
	}
}

interface ShowOptions {
	from?: 'tab' | 'button';
	write?: boolean;
}

let status = $state.raw<AssistantStatus | null>(null);
let open = $state(false);
let width = $state(Number(read(WIDTH_KEY)) || 420);
/**
 * On a phone it is an area with a tab (D-33). Then being open belongs to the entry in the history, so
 * "back" leads to where one came from, and the page underneath stays as it is, a text in the works
 * included.
 */
let area = $state(false);
/** Counts up when the input should get the focus. */
let focus = $state(0);

export const assistant = {
	get status(): AssistantStatus | null {
		return status;
	},
	get ready(): boolean {
		return status?.ready ?? false;
	},
	get open(): boolean {
		return (area ? page.state.assistant !== undefined : open) && assistant.ready;
	},
	get width(): number {
		return width;
	},
	set width(v: number) {
		width = v;
		write(WIDTH_KEY, String(v));
	},
	get focus(): number {
		return focus;
	},
	/** The phone frame says so while it is there. Returns the cleanup. */
	asArea(): () => void {
		area = true;
		return () => (area = false);
	},
	/** After the sign-in. `beside`: the panel comes back as it was left (not where it covers the page). */
	async start(beside: boolean): Promise<void> {
		open = false;
		status = null;
		chat.forget();
		await assistant.refresh();
		if (beside && read(OPEN_KEY) === '1' && assistant.ready) open = true;
	},
	/** Ask the server what is set up (after an admin changed something, too). */
	async refresh(): Promise<void> {
		try {
			status = await api.assistant.status();
		} catch {
			// An older server, or none right now: what is known stays.
		}
	},
	/** `write: false`: only to look at it, so no keyboard comes up on a phone. */
	show({ from = 'button', write: toWrite = true }: ShowOptions = {}) {
		if (area) {
			if (toWrite) focus++;
			if (page.state.assistant) return;
			void goto(page.url.href, { shallow: true, persistState: true, state: { assistant: from } });
			return;
		}
		open = true;
		focus++;
		write(OPEN_KEY, '1');
	},
	hide() {
		if (area) {
			const from = page.state.assistant;
			if (from === 'start') void goto(page.url.href, { shallow: true, replace: true });
			else if (from) history.back();
			return;
		}
		open = false;
		write(OPEN_KEY, '0');
	},
	toggle() {
		if (assistant.open) assistant.hide();
		else assistant.show();
	},
	/**
	 * Open the panel with a question. It is sent at once, in a new conversation when the open one is
	 * about something already; `send: false` leaves it in the input to be finished.
	 */
	ask(text = '', opts: { send?: boolean } = {}) {
		const send = opts.send ?? text !== '';
		assistant.show({ write: !area || !send });
		void chat.ask(text, send);
	}
};

// An admin changed what it may do, or switched it on or off.
live.on('assistant.status', (now) => (status = now));
live.onReconnect(() => void (status && assistant.refresh()));
