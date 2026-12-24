<script lang="ts">
	/**
	 * Markdown (GitHub flavour), rendered safely and made to be read.
	 *
	 *   <Markdown source={task.description} />
	 *   <Markdown source={task.description} onchange={(text) => save(text)} />   // clickable checklists
	 *   <Markdown source={comment.body} size="sm" />
	 *
	 * Task refs (BAD-12) of the user's projects become links, `@Full Name` of a project member a
	 * mention. Both work by themselves inside a project; pass `people`, `projectKeys` or `taskHref`
	 * to say otherwise. Empty text renders nothing.
	 */
	import './markdown.css';
	import { onDestroy, untrack } from 'svelte';
	import { page } from '$app/state';
	import { currentProject, projects, session, taskPanel, tasks } from '$lib/stores';
	import Lightbox, { type LightboxImage } from './Lightbox.svelte';
	import { mentionNames, type Person } from './mentions';
	import { t } from './messages';
	import { RenderedView } from './patch';
	import { renderMarkdown, toggleTask } from './render';
	import { watchTable } from './tables';

	interface Props {
		source: string | null | undefined;
		/**
		 * Makes the task list checkboxes clickable; gets the whole new text. The box flips at once.
		 * Return the promise of the save: if it fails, the box flips back.
		 */
		onchange?: (source: string) => unknown;
		/** Who can be mentioned. Default: the members of the open project. */
		people?: readonly Person[];
		/** Projects whose refs become links. Default: all projects of the user. */
		projectKeys?: readonly string[];
		/** Where a task ref leads. Default: the task panel inside a project, `/t/{ref}` elsewhere. */
		taskHref?: (ref: string) => string;
		/** `md` (15 px) for descriptions, `sm` (14 px) for comments and notes in lists. */
		size?: 'sm' | 'md';
		class?: string;
	}
	const uid = $props.id();
	let {
		source,
		onchange,
		people,
		projectKeys,
		taskHref,
		size = 'md',
		class: className = ''
	}: Props = $props();

	/** The text as shown: the source, or the source with a box just clicked. */
	let text = $derived(source ?? '');
	const names = $derived(mentionNames(people ?? currentProject.users));
	const keys = $derived(
		projectKeys ?? [
			...projects.list.map((p) => p.key),
			...(currentProject.project ? [currentProject.project.key] : [])
		]
	);
	const inProject = $derived(/\/[pm]\/\[key\]/.test(page.route.id ?? ''));
	const href = $derived(
		taskHref ?? ((ref: string) => (inProject ? taskPanel.href(ref) : `/t/${ref}`))
	);

	let root = $state<HTMLElement>();
	let images = $state.raw<LightboxImage[]>([]);
	let shown = $state<number | null>(null);
	let opener: HTMLElement | null = null;
	/** The buttons of the `images`, in the same order. */
	let buttons: HTMLElement[] = [];
	let view: RenderedView | undefined;
	let language = '';

	$effect(() => {
		const el = root;
		const opts = {
			names,
			projectKeys: keys,
			taskHref: href,
			meId: session.user?.id,
			interactive: !!onchange,
			docId: uid
		};
		const labels = { copy: t('code.copy'), notes: t('footnotes.label') };
		if (!el) return;
		// This runs whenever a project, a member or the address changes, mostly without any effect on
		// the text. What stays the same keeps its nodes, and with them focus and scroll position.
		const content = renderMarkdown(text, opts);
		untrack(() => {
			const focused = el.contains(document.activeElement)
				? (document.activeElement as HTMLElement).dataset.line
				: undefined;
			// The script's own words are in the nodes, so another language starts anew.
			const words = JSON.stringify(labels);
			if (view?.root !== el || language !== words) {
				const fresh: RenderedView = new RenderedView(el, (part) => enhance(part, labels, fresh));
				view = fresh;
				language = words;
			}
			if (!view.update(content)) return;
			collectImages(el);
			watchTables(el);
			if (focused && !el.contains(document.activeElement))
				el.querySelector<HTMLElement>(`input[data-line="${focused}"]`)?.focus();
		});
	});

	/** The pictures for the lightbox. If it is open, it stays at its picture. */
	function collectImages(el: HTMLElement) {
		const open = shown === null ? undefined : { button: buttons[shown], src: images[shown]?.src };
		buttons = [...el.querySelectorAll<HTMLElement>('.md-image')];
		images = buttons.map((button) => {
			const img = button.querySelector('img');
			return { src: img?.getAttribute('src') ?? '', alt: img?.alt ?? '' };
		});
		if (!open) return;
		let at = buttons.indexOf(open.button);
		if (at < 0) at = images.findIndex((image) => image.src === open.src);
		shown = at < 0 ? null : at;
	}

	let unwatch: (() => void)[] = [];
	function watchTables(el: HTMLElement) {
		for (const stop of unwatch) stop();
		unwatch = [...el.querySelectorAll<HTMLElement>('.md-table')].map((table) => {
			const heads = [...table.querySelectorAll('th')].map((th) => th.textContent?.trim());
			const name = heads.filter(Boolean).slice(0, 3).join(', ');
			return watchTable(table, name ? t('table.region', { name }) : t('table.regionPlain'));
		});
	}
	onDestroy(() => {
		for (const stop of unwatch) stop();
	});

	/** What needs script: broken images, names for buttons, copy buttons, highlighting. */
	function enhance(
		content: DocumentFragment,
		labels: { copy: string; notes: string },
		view: RenderedView
	) {
		for (const img of content.querySelectorAll('img')) {
			const name = img.alt || t('image.unnamed');
			const button = img.closest('button');
			button?.setAttribute('aria-label', t('image.open', { name }));
			img.addEventListener('error', () => {
				const note = document.createElement('span');
				note.className = 'md-broken';
				note.textContent = t('image.broken', { name });
				view.swap(button ?? img, note);
			});
		}
		content.querySelector('.footnotes')?.setAttribute('aria-label', labels.notes);
		for (const block of content.querySelectorAll('.md-code')) {
			const copy = document.createElement('button');
			copy.type = 'button';
			copy.className = 'md-copy';
			copy.textContent = labels.copy;
			block.append(copy);
		}
		const code = [...content.querySelectorAll<HTMLElement>('code[data-lang]')];
		if (code.length) {
			import('./highlight').then(
				({ highlight }) => code.forEach(highlight),
				() => {} // offline: the code stays readable without colours
			);
		}
	}

	function onclick(e: MouseEvent) {
		const target = e.target as Element;
		const image = target.closest<HTMLElement>('.md-image');
		if (image) {
			opener = image;
			shown = buttons.indexOf(image);
			return;
		}
		const copy = target.closest('.md-copy');
		if (copy) {
			const code = copy.parentElement?.querySelector('code')?.textContent ?? '';
			void navigator.clipboard?.writeText(code).then(() => {
				copy.textContent = t('code.copied');
				setTimeout(() => (copy.textContent = t('code.copy')), 1500);
			});
			return;
		}
		const link = target.closest('a');
		if (!link || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
		const to = link.getAttribute('href') ?? '';
		if (to.startsWith('#')) {
			// A footnote and back, without an entry in the history.
			e.preventDefault();
			const goal = root?.querySelector<HTMLElement>(`[id="${CSS.escape(to.slice(1))}"]`);
			goal?.scrollIntoView({ block: 'center', behavior: 'smooth' });
			if (goal) goal.tabIndex = -1;
			goal?.focus({ preventScroll: true });
		} else if (link.dataset.ref && !taskHref && inProject) {
			e.preventDefault();
			void taskPanel.open(link.dataset.ref);
		}
	}

	/** The title of a task on its ref, looked up only when somebody points at it. */
	function onpointerover(e: PointerEvent) {
		const link = (e.target as Element).closest<HTMLElement>('a[data-ref]');
		if (link) link.title = tasks.byRef(link.dataset.ref!)?.title ?? '';
	}

	async function onboxchange(e: Event) {
		const box = e.target as HTMLInputElement;
		if (box.dataset.line === undefined || !onchange) return;
		const next = toggleTask(text, Number(box.dataset.line));
		text = next;
		try {
			await onchange(next);
		} catch {
			// The host tells what went wrong; here only the box goes back, unless more has happened.
			if (text === next) text = toggleTask(next, Number(box.dataset.line));
		}
	}
</script>

{#if text.trim()}
	<!-- Everything that reacts in here is a real button, link or input; the handlers are delegated. -->
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div
		bind:this={root}
		class="md {size === 'sm' ? 'md-sm' : ''} {className}"
		{onclick}
		{onpointerover}
		onchange={onboxchange}
	></div>
	<Lightbox {images} bind:index={shown} onclose={() => opener?.focus()} />
{/if}
