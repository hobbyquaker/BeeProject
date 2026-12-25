/**
 * The views of a project, in the order and grouping of the navigation. One list for the
 * sidebar, the command palette (task 15) and the phone layout (task 23).
 */
import {
	CalendarRange,
	GitFork,
	HardHat,
	ListTodo,
	Scale,
	Settings,
	ShoppingCart,
	SquareKanban
} from '@lucide/svelte';
import type { CoreKey } from '$lib/i18n/index.svelte';
import type { IconComponent } from '$lib/components/ui/types';

export type ProjectView =
	'board' | 'todo' | 'timeline' | 'graph' | 'shopping' | 'decisions' | 'contractors' | 'settings';

export interface NavItem {
	view: ProjectView;
	/** Key of the shared dictionary: `t(item.label)`. */
	label: CoreKey;
	icon: IconComponent;
	/** The "go to" shortcut shown as a hint (task 15 registers them). */
	shortcut?: string;
}

export interface NavGroup {
	id: 'work' | 'plan';
	label: CoreKey;
	items: NavItem[];
}

/** Doing the work, then planning around it. Settings stand apart (`settingsItem`). */
export const projectNav: NavGroup[] = [
	{
		id: 'work',
		label: 'nav.work',
		items: [
			{ view: 'board', label: 'nav.board', icon: SquareKanban, shortcut: 'G B' },
			{ view: 'todo', label: 'nav.todo', icon: ListTodo, shortcut: 'G T' },
			{ view: 'timeline', label: 'nav.timeline', icon: CalendarRange, shortcut: 'G L' },
			{ view: 'graph', label: 'nav.graph', icon: GitFork, shortcut: 'G G' }
		]
	},
	{
		id: 'plan',
		label: 'nav.plan',
		items: [
			{ view: 'shopping', label: 'nav.shopping', icon: ShoppingCart, shortcut: 'G S' },
			{ view: 'decisions', label: 'nav.decisions', icon: Scale, shortcut: 'G D' },
			{ view: 'contractors', label: 'nav.contractors', icon: HardHat, shortcut: 'G P' }
		]
	}
];

export const settingsItem: NavItem = {
	view: 'settings',
	label: 'nav.settings',
	icon: Settings,
	shortcut: 'G E'
};

export const allProjectViews: NavItem[] = [...projectNav.flatMap((g) => g.items), settingsItem];

/** `projectHref(ALL, 'todo')` is the view over all projects. */
export function projectHref(key: string, view: ProjectView = 'board'): string {
	return key === ALL ? `/all/${view}` : `/p/${key}/${view}`;
}

/** Stands for a project's key where a view shows all projects (keys are written in capitals). */
export const ALL = 'all';

/** The views that can show all projects at once (D-41). */
export const ALL_VIEWS: readonly ProjectView[] = ['board', 'todo', 'timeline', 'graph'];
export const showsAll = (view: string | null | undefined): view is ProjectView =>
	(ALL_VIEWS as readonly string[]).includes(view ?? '');

/** Does this address show all projects at once (desktop or phone layout)? */
export const isAllProjects = (pathname: string): boolean => /^(\/m)?\/all(\/|$)/.test(pathname);

/** The key of the project an address belongs to: `null` for the wiki, the settings, the overview, `/all/…`. */
export function projectKeyIn(pathname: string): string | null {
	if (isAllProjects(pathname)) return null;
	const m = /^\/(?:p\/([^/]+)|m\/([^/]+)\/[^/]+|t\/([^/]+)-\d+\/?$)/.exec(pathname);
	const key = m?.[1] ?? m?.[2] ?? m?.[3];
	return key ? decodeURIComponent(key).toUpperCase() : null;
}

/** Which view a pathname shows (desktop or phone layout), or `null` outside a project. */
export function viewFromPath(pathname: string): ProjectView | null {
	const m = /^\/(?:[pm]\/[^/]+|all)\/([^/]+)/.exec(pathname);
	const v = m?.[1] as ProjectView | undefined;
	return v && allProjectViews.some((i) => i.view === v) ? v : null;
}
