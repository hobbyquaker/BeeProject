/**
 * The phone layout's own state: whether it is wanted, what it remembers on this device, and what
 * the view on screen tells the frame around it (its "+" and what "pull to refresh" does).
 */
import { getContext, setContext, untrack } from 'svelte';
import type { IconComponent } from '$lib/components/ui';
import { ALL } from '$lib/components/shell/nav';
import { viewport } from '$lib/stores/viewport.svelte';
import {
	isProjectView,
	layoutRedirect,
	viewsOf,
	type Address,
	type Area,
	type PhoneView
} from './layout';

function read(key: string): string | null {
	try {
		return localStorage.getItem(key);
	} catch {
		return null; // storage blocked
	}
}
function write(key: string, value: string | null) {
	try {
		if (value === null) localStorage.removeItem(key);
		else localStorage.setItem(key, value);
	} catch {
		// not remembered
	}
}

/** A small value kept in the browser, readable as state. */
class Remembered<T extends string> {
	#key: string;
	#value = $state<string | null>(null);
	constructor(key: string) {
		this.#key = key;
		this.#value = read(key);
	}
	get value(): T | null {
		return this.#value as T | null;
	}
	set value(v: T | null) {
		this.#value = v;
		write(this.#key, v);
	}
}

/** `desktop`: the full view was chosen on this phone, until it is taken back. */
const layout = new Remembered<'desktop'>('bee.layout');
/** The project the phone opens with, `ALL` for all of them. */
const project = new Remembered<string>('bee.project');
/** The area the app was left in, and where one was in it: it starts there, and so do the tabs. */
const area = new Remembered<Exclude<Area, 'more'>>('bee.phone.area');
const wikiPath = new Remembered<string>('bee.phone.wiki');
/** The last view of each project, as JSON. */
const views = new Remembered<string>('bee.phone.views');
/** Whether there was an assistant the last time: its tab has its place before the server answers. */
const assistant = new Remembered<'ready'>('bee.phone.assistant');
/** Whose tasks, in the form of the `?who=` parameter. */
const who = new Remembered<string>('bee.phone.who');
/** Keys are written in capitals, `ALL` is not one. */
const nameOf = (key: string) => (key === ALL ? ALL : key.toUpperCase());
function viewsByProject(): Record<string, unknown> {
	try {
		return { ...JSON.parse(views.value ?? '{}') };
	} catch {
		return {};
	}
}

const shoppingBy = new Remembered<'task'>('bee.phone.shopping');
const swipeHint = new Remembered<'seen'>('bee.phone.swipeHint');

/** A phone lying on its side is wider than the breakpoint, but not high. */
const lying =
	typeof window !== 'undefined' && typeof window.matchMedia === 'function'
		? window.matchMedia('(pointer: coarse) and (max-height: 499.98px)')
		: null;

export const phone = {
	/** This device should get the phone layout. */
	get wanted(): boolean {
		return layout.value !== 'desktop' && phone.fits;
	},
	/** The screen is a phone's, whatever was chosen. */
	get fits(): boolean {
		return viewport.isMobile || (lying?.matches ?? false);
	},
	/**
	 * Where a page belongs in the layout for this device; `null`: it is right here. Follows the
	 * address only: turning the phone or resizing a window does not throw one out of the page.
	 */
	elsewhere(url: Address): string | null {
		return untrack(() => layoutRedirect(url, phone.wanted));
	},
	/** The desktop view was chosen on a phone. */
	get desktopChosen(): boolean {
		return layout.value === 'desktop';
	},
	set desktopChosen(on: boolean) {
		layout.value = on ? 'desktop' : null;
	},
	project,
	area,
	wikiPath,
	assistant,
	/** The view a project was left in; the tasks when it is new here. */
	lastView(key: string): PhoneView {
		const view = viewsByProject()[nameOf(key)];
		return typeof view === 'string' && isProjectView(view) && viewsOf(key).includes(view)
			? view
			: 'todo';
	},
	rememberView(key: string, view: PhoneView) {
		if (phone.lastView(key) !== view)
			views.value = JSON.stringify({ ...viewsByProject(), [nameOf(key)]: view });
	},
	who,
	shoppingBy,
	swipeHint
};

/** For views that are the same in both layouts (the wiki): whether the phone frame is around them. */
const FRAME = Symbol('phone frame');
export const provideFrame = () => setContext(FRAME, true);
export const inPhoneFrame = (): boolean => getContext(FRAME) === true;

export interface FabAction {
	label: string;
	/** Instead of the "+". */
	icon?: IconComponent;
	run: () => void;
}

let fab = $state.raw<FabAction | null>(null);
let refresh = $state.raw<(() => Promise<unknown>) | null>(null);
let typing = $state(false);

/** What the view on screen gives to the frame. Both setters return the cleanup for `$effect`. */
export const frame = {
	get fab(): FabAction | null {
		return fab;
	},
	get refresh(): (() => Promise<unknown>) | null {
		return refresh;
	},
	/** A text field has the focus, so the on-screen keyboard is (or will be) up. */
	get typing(): boolean {
		return typing;
	},
	set typing(on: boolean) {
		typing = on;
	},
	onFab(action: FabAction): () => void {
		fab = action;
		return () => {
			if (fab === action) fab = null;
		};
	},
	onRefresh(run: () => Promise<unknown>): () => void {
		refresh = run;
		return () => {
			if (refresh === run) refresh = null;
		};
	}
};
