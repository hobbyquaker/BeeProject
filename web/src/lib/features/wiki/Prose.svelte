<script lang="ts">
	/**
	 * The text of a page: rendered markdown with anchors at its headings. `onoutline` gets the
	 * headings for a table of contents.
	 */
	import './wiki.css';
	import { Markdown } from '$lib/features/markdown';
	import { t } from './messages';
	import { outline, type Heading } from './outline';
	import { fitTables, unfitTables } from './paper';

	interface Props {
		source: string;
		/** Makes checkboxes clickable (see Markdown). */
		onchange?: (source: string) => unknown;
		/** Before the ids of the headings, when several pages are on screen. */
		prefix?: string;
		anchors?: boolean;
		onoutline?: (headings: Heading[], root: HTMLElement) => void;
		/** A link to a heading was clicked: in the text, or the heading's own (`own`). */
		onanchor?: (id: string, own: boolean) => void;
		class?: string;
	}
	let {
		source,
		onchange,
		prefix = '',
		anchors = false,
		onoutline,
		onanchor,
		class: className = ''
	}: Props = $props();

	let root = $state<HTMLElement>();

	$effect(() => {
		const el = root;
		if (!el) return;
		let last = '';
		const label = t('page.anchor');
		const read = () => {
			const found = outline(el, prefix);
			if (anchors) {
				for (const h of el.querySelectorAll<HTMLElement>('.md > [id]:is(h1, h2, h3, h4, h5, h6)')) {
					if (h.querySelector('.wiki-anchor')) continue;
					const a = document.createElement('a');
					a.className = 'wiki-anchor';
					a.href = `#${h.id}`;
					a.setAttribute('aria-label', label);
					h.append(a);
				}
			}
			const now = JSON.stringify(found);
			if (now === last) return;
			last = now;
			onoutline?.(found, el);
		};
		read();
		// The text is put into the page by script, also when it changes.
		const watch = new MutationObserver(read);
		watch.observe(el, { childList: true, subtree: true });
		return () => watch.disconnect();
	});

	/** Ctrl+P on an open page; the print view has fitted its tables long before. */
	function beforeprint() {
		if (!root || root.closest('.wiki-paper')) return;
		root.classList.add('wiki-printing');
		fitTables(root);
	}
	function afterprint() {
		if (!root?.classList.contains('wiki-printing')) return;
		root.classList.remove('wiki-printing');
		unfitTables(root);
	}

	/** Before the Markdown component, which jumps to footnotes only. */
	function onclickcapture(e: MouseEvent) {
		const link = (e.target as Element).closest<HTMLAnchorElement>('a[href^="#"]');
		if (!link || !onanchor || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey) return;
		const id = decodeURIComponent(link.getAttribute('href')!.slice(1));
		const goal = root?.querySelector(`[id="${CSS.escape(id)}"]`);
		if (!goal || !/^H\d$/.test(goal.tagName)) return;
		e.preventDefault();
		e.stopPropagation();
		onanchor(id, link.classList.contains('wiki-anchor'));
	}
</script>

<svelte:window onbeforeprint={beforeprint} onafterprint={afterprint} />

<div bind:this={root} class="wiki-prose {className}" {onclickcapture} role="presentation">
	<Markdown {source} {onchange} />
</div>
