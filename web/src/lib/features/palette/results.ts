/** Which results the palette shows and in which order. Pure, so it can be tested. */
import type { Project } from '$lib/api';
import { match } from './match';
import type { Command, PaletteItem } from './sources.svelte';

export interface ResultGroup {
	id: string;
	label: string;
	items: PaletteItem[];
}

/** From here on a command or project was clearly meant, and stands above the tasks. */
const STRONG = 0.7;
/** Below it only scattered letters matched: a guess, for when there is nothing better. */
const GUESS = 0.4;

export interface Found {
	id: string;
	label: string;
	items: PaletteItem[];
}

export function rank<T extends PaletteItem & { keywords?: string }>(
	query: string,
	items: readonly T[],
	limit: number
): { items: T[]; best: number } {
	const hits = items
		.map((item, i) => ({ item, i, m: match(query, item.label, item.keywords) }))
		.filter((x) => x.m !== null)
		.sort((a, b) => b.m!.score - a.m!.score || a.i - b.i)
		.slice(0, limit);
	return {
		items: hits.map(({ item, m }) => ({ ...item, ranges: m!.ranges })),
		best: hits[0]?.m!.score ?? 0
	};
}

/**
 * Commands and projects are known at once; what the server finds comes a moment later and must
 * not push them away. So the clearly meant ones stand on top, then the server's results, then
 * the vague ones. A ref ("BAD-12") always means the task.
 */
export function arrange(
	query: string,
	local: {
		commands: readonly Command[];
		projects: readonly (PaletteItem & { keywords?: string })[];
	},
	found: readonly Found[],
	labels: { commands: string; projects: string }
): ResultGroup[] {
	const commands = rank(query, local.commands, 6);
	const projects = rank(query, local.projects, 5);
	const own = [
		{ id: 'projects', label: labels.projects, ...projects },
		{ id: 'commands', label: labels.commands, ...commands }
	].sort((a, b) => b.best - a.best);
	const isRef = /^[a-z][a-z0-9]{1,5}-\d*$/i.test(query.trim());
	const strong = isRef ? [] : own.filter((g) => g.best >= STRONG);
	const certain = own.some((g) => g.best >= GUESS) || found.some((g) => g.items.length > 0);
	const vague = own.filter((g) => !strong.includes(g) && (!certain || g.best >= GUESS));
	return [...strong, ...found, ...vague]
		.filter((g) => g.items.length > 0)
		.map(({ id, label, items }) => ({ id, label, items }));
}

export function projectItem(p: Project, href: string): PaletteItem & { keywords: string } {
	return {
		id: `project:${p.key}`,
		label: p.name,
		hint: p.key,
		project: p,
		keywords: p.key,
		href,
		recent: { kind: 'project', id: p.key, label: p.name }
	};
}
