/**
 * Link completion: typing `[[` offers pages (or whatever the host knows) to link to.
 *
 *   <MarkdownEditor links={(query, signal) => api.wiki.search(query, { signal }).then(toTargets)} />
 */
import type { IconComponent } from '$lib/components/ui';

export interface LinkTarget {
	/** The text of the link, and the row in the list. */
	title: string;
	href: string;
	/** A second, quieter text in the row (where the page lives). */
	hint?: string;
	icon?: IconComponent;
	/** Plain text to put in instead of a link, e.g. a task ref like BAD-12. */
	insert?: string;
}

export type LinksFn = (query: string, signal: AbortSignal) => Promise<LinkTarget[]>;

/** What is being typed after `[[`: `null` when the caret is not in such a place. */
export function linkQuery(text: string, caret: number): { from: number; query: string } | null {
	const found = /\[\[([^[\]\n\ufffc]{0,60})$/.exec(text.slice(Math.max(0, caret - 64), caret));
	return found ? { from: caret - found[0].length, query: found[1] } : null;
}

/** The markdown of a chosen target. */
export function linkMarkdown(target: LinkTarget): string {
	if (target.insert) return target.insert;
	const title = target.title.replace(/[\\[\]`*_<]/g, '\\$&');
	const href = /[\s()<>]/.test(target.href) ? `<${target.href.replace(/[<>]/g, '')}>` : target.href;
	return `[${title}](${href})`;
}

/** Asks the host for targets as the query changes; an answer to an older query is dropped. */
export function linkSearch(fn: () => LinksFn | undefined, max = 8) {
	let items = $state.raw<LinkTarget[]>([]);
	let asked: string | null = null;
	let running: AbortController | undefined;
	return {
		get items(): LinkTarget[] {
			return items;
		},
		/** `null`: nothing is being completed. */
		search(query: string | null) {
			if (query === asked) return;
			asked = query;
			running?.abort();
			const links = fn();
			if (query === null || !links) {
				items = [];
				return;
			}
			const mine = (running = new AbortController());
			links(query, mine.signal).then(
				(found) => {
					if (!mine.signal.aborted) items = found.slice(0, max);
				},
				() => {
					if (!mine.signal.aborted) items = [];
				}
			);
		},
		stop() {
			running?.abort();
		}
	};
}
