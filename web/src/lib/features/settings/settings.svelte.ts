/**
 * The signed-in user's settings on the server (D-29). The app layout calls `start()` after the
 * sign-in; the page binds to `value` and saves every change with `update()`.
 */
import { api, type UserSettings, type UserSettingsUpdate } from '$lib/api';
import { i18n, type Locale } from '$lib/i18n/index.svelte';
import { session } from '$lib/stores/session.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { browserTimezone } from './schedule';

let value = $state.raw<UserSettings | null>(null);
let error = $state.raw<unknown>(null);
let pending = $state(0);
/** Counts what was saved, for the "Saved" next to the heading. */
let saves = $state(0);
let queue: Promise<unknown> = Promise.resolve();
/** Another person may sign in: answers for the one before are dropped. */
let turn = 0;
/** Whose settings `value` holds. */
let owner = 0;

/** Forgets those of the person before. The same person's stay: a page may show them already. */
function adopt(): void {
	if (owner === session.ownerId) return;
	owner = session.ownerId;
	turn++;
	value = null;
	error = null;
	saves = 0;
}

function merge(base: UserSettings, data: UserSettingsUpdate): UserSettings {
	return {
		...base,
		...data,
		email_kinds: { ...base.email_kinds, ...data.email_kinds },
		push_kinds: { ...base.push_kinds, ...data.push_kinds }
	};
}

export const settings = {
	get value(): UserSettings | null {
		return value;
	},
	get error(): unknown {
		return error;
	},
	get saving(): boolean {
		return pending > 0;
	},
	get saves(): number {
		return saves;
	},
	/** Something that is saved elsewhere (the assistant) was: the page says so, too. */
	noteSaved(): void {
		saves++;
	},
	async load(): Promise<void> {
		adopt();
		const mine = turn;
		try {
			const answer = await api.settings.get();
			if (mine !== turn || pending > 0) return;
			value = answer;
			error = null;
		} catch (e) {
			if (mine === turn) error = e;
		}
	},
	/** Shown at once, saved one after another. A failure puts back what the server has. */
	async update(data: UserSettingsUpdate, opts: { quiet?: boolean } = {}): Promise<boolean> {
		const mine = turn;
		if (value) value = merge(value, data);
		pending++;
		const call = queue.then(() => api.settings.update(data));
		queue = call.catch(() => undefined);
		try {
			const answer = await call;
			pending--;
			if (mine !== turn) return true;
			if (pending === 0) value = answer;
			if (!opts.quiet) saves++;
			return true;
		} catch (e) {
			pending--;
			if (mine !== turn) return false;
			if (!opts.quiet) toast.error(e);
			void settings.load();
			return false;
		}
	},
	/**
	 * After the sign-in. What the server does not know yet it learns from this browser; a browser
	 * in which no language was ever chosen takes the one chosen elsewhere.
	 */
	async start(): Promise<void> {
		await settings.load();
		const known = value as UserSettings | null;
		if (!known) return;
		if (known.initialized) {
			if (!i18n.chosen) i18n.set(known.locale);
			return;
		}
		await settings.update(
			{ locale: i18n.locale, timezone: browserTimezone() ?? known.timezone },
			{ quiet: true }
		);
	}
};

/** The language of the interface, and with it that of the e-mails. */
export function setLocale(locale: Locale): void {
	i18n.set(locale);
	void settings.update({ locale }, { quiet: true });
}
