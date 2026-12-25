/**
 * Where the palette's results come from. The commands, projects and tasks are built in; another
 * feature adds its own source, once, from its module or from a component (the wiki is built in,
 * `wiki-source.ts`, and a good example):
 *
 *   registerPaletteSource({
 *     id: 'provider',
 *     label: () => t('providers'),
 *     async search(query, { signal }) {
 *       const found = await api.contractors.list({ q: query, signal });
 *       return found.map((c) => ({ id: `provider:${c.id}`, label: c.name, icon: Phone, href: … }));
 *     }
 *   });
 *   registerPaletteCommands('provider', () => [
 *     { id: 'provider.new', section: 'actions', label: t('new'), icon: Plus, run: create }
 *   ]);
 */
import { SvelteMap } from 'svelte/reactivity';
import type { Project, TaskSummary } from '$lib/api';
import type { IconComponent } from '$lib/components/ui/types';
import type { RecentEntry } from './recent.svelte';

export interface PaletteItem {
	/** Unique over all sources, e.g. "task:BAD-3". */
	id: string;
	label: string;
	/** Quiet text on the right. */
	hint?: string;
	/** A second line, for what was found inside a text. */
	detail?: { text: string; hit: boolean }[];
	icon?: IconComponent;
	/** Rendered as a task row or with the project's tile instead of the icon. */
	task?: TaskSummary;
	/** The ref of a task of which only the name is known. */
	taskRef?: string;
	project?: Pick<Project, 'id' | 'key' | 'color'>;
	/** Shown as keys. */
	shortcut?: string;
	/** What to highlight in the label. */
	ranges?: [number, number][];
	/** What was searched for, to highlight it in the parent part of a subtask's name. */
	query?: string;
	/** A place to go: opens with Enter, in a new tab with Ctrl/Cmd. */
	href?: string;
	/** Something to do, instead of or before `href`. */
	run?: () => unknown;
	/** The choice that is active now (theme, language). */
	checked?: boolean;
	/** Remember it under "Recent" when it is opened from the palette. */
	recent?: RecentEntry;
}

export type Section = 'actions' | 'go' | 'account';

export interface Command extends PaletteItem {
	section: Section;
	/** Other words to find it by, in both languages. */
	keywords?: string;
	/** Only listed when searched for. */
	searchOnly?: boolean;
}

export interface PaletteSource {
	id: string;
	/** The heading over its results. */
	label: () => string;
	/** Called with a query that is not empty, a moment after the last key. Best result first. */
	search(query: string, opts: { signal: AbortSignal }): Promise<PaletteItem[]>;
	/** Turn a recent entry of this source's kind (`kind` = `id`) into a row again. */
	recall?(entry: RecentEntry): PaletteItem | null;
}

const sources = new SvelteMap<string, PaletteSource>();
const commands = new SvelteMap<string, () => Command[]>();

export function registerPaletteSource(source: PaletteSource): () => void {
	sources.set(source.id, source);
	return () => {
		if (sources.get(source.id) === source) sources.delete(source.id);
	};
}

/** Commands of a feature; the function is reactive and called while the palette is open. */
export function registerPaletteCommands(id: string, list: () => Command[]): () => void {
	commands.set(id, list);
	return () => {
		if (commands.get(id) === list) commands.delete(id);
	};
}

export const palette = {
	get sources(): PaletteSource[] {
		return [...sources.values()];
	},
	get extraCommands(): Command[] {
		return [...commands.values()].flatMap((list) => list());
	}
};
