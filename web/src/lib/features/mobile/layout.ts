/**
 * Which address belongs to which layout. Every page of a project exists in both: `/p/BAD/todo` in
 * the desktop shell and `/m/BAD/todo` in the phone frame. A link may name either; the app layout
 * sends it to the one that fits the device (see `phone.svelte.ts`), with query and hash kept, so
 * `?task=BAD-12` opens that task everywhere.
 */
import { ALL, showsAll } from '$lib/components/shell/nav';
import { parseTaskRef } from '$lib/utils/project';

/** The project views that exist in both layouts, under the same name. */
export const SHARED_VIEWS: readonly string[] = [
	'todo',
	'shopping',
	'decisions',
	'board',
	'timeline',
	'graph',
	'contractors',
	'settings'
];

/** The views of the bar at the top of the project, by how often they are needed. */
export const PROJECT_VIEWS = [
	'todo',
	'board',
	'shopping',
	'decisions',
	'timeline',
	'graph',
	'contractors'
] as const;
export type PhoneView = (typeof PROJECT_VIEWS)[number];
export const isProjectView = (view: string | null | undefined): view is PhoneView =>
	(PROJECT_VIEWS as readonly string[]).includes(view ?? '');

/**
 * Where a swipe over the content leads to the view beside it. The others have a use of their own for
 * it: rows that are swiped (todo), cards (decisions), columns (board), a wide area (timeline, graph).
 */
export const SWIPED_VIEWS: readonly PhoneView[] = ['shopping', 'contractors'];

/** The views of the bar for a project, or those that can show all of them at once. */
export const viewsOf = (key: string): readonly PhoneView[] =>
	key === ALL ? PROJECT_VIEWS.filter(showsAll) : PROJECT_VIEWS;

/** The view left or right of this one in the bar. */
export function besideView(view: PhoneView, step: -1 | 1): PhoneView | null {
	return PROJECT_VIEWS[PROJECT_VIEWS.indexOf(view) + step] ?? null;
}

/** What only the phone frame has, and the view that stands in for it on the desktop. */
const PHONE_ONLY: Record<string, string> = { more: 'board', notifications: 'board' };

export type Address = Pick<URL, 'pathname' | 'search' | 'hash'>;

const trim = (pathname: string) => pathname.replace(/\/+$/, '') || '/';

/** The phone address of a desktop page, or `null` if it has none of its own (or is one already). */
export function toPhone(url: Address): string | null {
	const path = trim(url.pathname);
	const rest = url.search + url.hash;
	if (path === '/') return '/m' + rest;
	const task = /^\/t\/([^/]+)$/.exec(path);
	if (task) {
		const ref = decodeURIComponent(task[1]).toUpperCase();
		const key = parseTaskRef(ref)?.key;
		return key ? `/m/${key}/todo?task=${encodeURIComponent(ref)}` : null;
	}
	const every = /^\/all(?:\/([^/]+))?$/.exec(path);
	if (every) return showsAll(every[1]) ? `/m/all/${every[1]}${rest}` : `/m/all${rest}`;
	const view = /^\/p\/([^/]+)\/([^/]+)$/.exec(path);
	if (view && SHARED_VIEWS.includes(view[2])) return `/m/${view[1]}/${view[2]}${rest}`;
	return null;
}

/** The desktop address of a phone page, or `null` for any other page. */
export function toDesktop(url: Address): string | null {
	const path = trim(url.pathname);
	if (path !== '/m' && !path.startsWith('/m/')) return null;
	const rest = url.search + url.hash;
	const [, , key, view] = path.split('/');
	if (!key || key === 'projects' || key === 'more') return '/' + (key ? rest : '');
	if (key === ALL) {
		const target = PHONE_ONLY[view] ?? view ?? 'todo';
		return `/all/${showsAll(target) ? target : 'board'}${rest}`;
	}
	if (!view) return `/p/${key}/todo${rest}`;
	const target = PHONE_ONLY[view] ?? view;
	return SHARED_VIEWS.includes(target) ? `/p/${key}/${target}${rest}` : `/p/${key}/board`;
}

/** Where this address has to go in the wanted layout; `null` when it is right as it is. */
export function layoutRedirect(url: Address, phone: boolean): string | null {
	return phone ? toPhone(url) : toDesktop(url);
}

/** The administration of the instance, for admins (D-40). */
export const isAdmin = (pathname: string): boolean => /^\/admin\/?$/.test(pathname);
/** The person's own settings (item 67) or the administration; project settings are a view of the project. */
export const isSettings = (pathname: string): boolean =>
	/^\/settings\/?$/.test(pathname) || isAdmin(pathname);
export const isWiki = (pathname: string): boolean => /^\/wiki(\/|$)/.test(pathname);

/**
 * The wiki belongs to no project and has the same address on every device, so its links can be passed
 * around and stand in its pages. Only the frame around it differs (the app layout chooses it).
 * The same goes for the person's own settings, which e-mails link to, and for the administration.
 */
export const sameInBoth = (pathname: string): boolean => isWiki(pathname) || isSettings(pathname);

/** The part of a phone address after the project: `todo`, `more` …; `null` outside a project. */
export function phoneView(pathname: string): string | null {
	return /^\/m\/[^/]+\/([^/]+)/.exec(pathname)?.[1] ?? null;
}

/** The tabs at the bottom (D-33). The assistant lies over the page of another area. */
export type Area = 'project' | 'wiki' | 'assistant' | 'more';

/** The area an address belongs to. */
export function areaOf(pathname: string): Exclude<Area, 'assistant'> {
	if (isWiki(pathname)) return 'wiki';
	const view = phoneView(pathname);
	if (view) return isProjectView(view) ? 'project' : 'more';
	return isSettings(pathname) || trim(pathname) === '/m/more' ? 'more' : 'project';
}

/** The path of the wiki page an address shows; `null` for the overview, the search and such. */
export function wikiPage(pathname: string): string | null {
	if (!isWiki(pathname)) return null;
	const path = decodeURIComponent(trim(pathname).slice('/wiki/'.length));
	return path && !path.startsWith('_') ? path : null;
}
