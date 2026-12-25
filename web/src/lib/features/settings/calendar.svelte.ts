/**
 * The person's calendar link (item 99). The server tells the link once, when it is made; it is kept here,
 * in memory only, until the app is closed or somebody else signs in.
 */
import { api, type CalendarFeed, type CalendarFeedUpdate } from '$lib/api';
import { session } from '$lib/stores/session.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { settings } from './settings.svelte';

let feed = $state.raw<CalendarFeed | null>(null);
let url = $state.raw<string | null>(null);
let loaded = $state(false);
let error = $state.raw<unknown>(null);
let owner = 0;
/** Counts what was begun: an answer that something newer has overtaken is dropped. */
let turn = 0;

function adopt(): void {
	if (owner === session.ownerId) return;
	owner = session.ownerId;
	feed = null;
	url = null;
	loaded = false;
	error = null;
}

async function load(): Promise<void> {
	adopt();
	const mine = ++turn;
	try {
		const answer = await api.calendar.get();
		if (mine !== turn) return;
		// Another device made a new link or ended it: the one held here is dead.
		if (answer.feed?.created_at !== feed?.created_at) url = null;
		feed = answer.feed;
		loaded = true;
		error = null;
	} catch (e) {
		if (mine === turn) error = e;
	}
}

/** Runs a change; a failure is told, and what the server has is shown again. */
async function change(run: () => Promise<void>): Promise<boolean> {
	const mine = ++turn;
	try {
		await run();
		return true;
	} catch (e) {
		toast.error(e);
		if (mine === turn) await load();
		return false;
	}
}

export const calendar = {
	get feed(): CalendarFeed | null {
		return feed;
	},
	/** The link, if it was made since the app was opened. */
	get url(): string | null {
		return url;
	},
	get loaded(): boolean {
		return loaded;
	},
	get error(): unknown {
		return error;
	},
	load,
	/** A new link; the one before stops working. */
	create: () =>
		change(async () => {
			const answer = await api.calendar.create();
			feed = answer.feed;
			url = answer.url ?? null;
		}),
	remove: () =>
		change(async () => {
			await api.calendar.remove();
			feed = null;
			url = null;
		}),
	/** What the calendar shows: seen at once, then saved. */
	update: (data: CalendarFeedUpdate) => {
		if (feed) feed = { ...feed, ...data };
		return change(async () => {
			await api.calendar.update(data);
			settings.noteSaved();
		});
	}
};

/** The address that makes iPhone, iPad and Mac offer to subscribe instead of downloading a file. */
export function webcal(link: string): string {
	return link.replace(/^https?:/, 'webcal:');
}

/** Whether the device's own calendar takes a `webcal:` address (an iPad says it is a Macintosh). */
export function takesWebcal(userAgent: string = navigator.userAgent): boolean {
	return /iPhone|iPad|iPod|Macintosh/.test(userAgent);
}
