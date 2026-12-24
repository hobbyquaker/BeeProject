<script lang="ts" module>
	export interface EditorStart {
		title: string;
		body: string;
		note?: string;
		/** null for a new page. */
		base: { revision: string; title: string; body: string } | null;
		parent?: string;
	}
	export interface EditorResult {
		title: string;
		body: string;
		note: string;
		parent: string;
	}
</script>

<script lang="ts">
	/**
	 * Writing a page: title, text and, if one likes, what was changed. What is typed is kept as a
	 * draft on the device all the time, so leaving is never a loss; only "Discard" throws it away.
	 */
	import { ChevronDown } from '@lucide/svelte';
	import { onDestroy, onMount, tick, untrack, type Snippet } from 'svelte';
	import { Button, confirm, Input, Popover, toast } from '$lib/components/ui';
	import { MarkdownEditor } from '$lib/features/markdown';
	import { frame as phoneFrame, inPhoneFrame } from '$lib/features/mobile/phone.svelte';
	import { t as core } from '$lib/i18n/index.svelte';
	import { viewport } from '$lib/stores/viewport.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { dropDraft, keepDraft } from './drafts';
	import { linkTargets } from './links';
	import { t } from './messages';
	import PagePicker from './PagePicker.svelte';
	import { blockText } from './text';
	import { uploadMedia } from './upload';
	import { wiki } from './wiki.svelte';

	interface Props {
		start: EditorStart;
		/** Under which name the draft is kept. */
		draftKey: string;
		/**
		 * Saves; throwing keeps the editor open and shows why. False: not saved, but the host goes on
		 * with the text (a conflict), so the draft stays.
		 */
		onsave: (result: EditorResult) => Promise<boolean>;
		/** Instead of "Save". */
		saveLabel?: string;
		/** Leave without saving; the draft is gone by then. */
		onclose: () => void;
		/** Messages above the text (somebody else changed the page). */
		notice?: Snippet;
	}
	let { start, draftKey, saveLabel, onsave, onclose, notice }: Props = $props();

	const initial = untrack(() => start);
	const isNew = initial.base === null;
	let title = $state(initial.title);
	let body = $state(initial.body);
	let note = $state(initial.note ?? '');
	let parent = $state(initial.parent ?? '');
	let uploading = $state(false);
	let saving = $state(false);
	let error = $state<string | null>(null);
	let titleError = $state<string | null>(null);
	let picking = $state(false);
	let kept = $state(false);
	let titleField = $state<HTMLTextAreaElement>();

	const base = initial.base ?? { title: initial.title, body: initial.body };
	const dirty = $derived(title !== base.title || body !== base.body);
	const parentTitle = $derived(
		parent ? (wiki.index.get(parent)?.node.title ?? parent) : t('edit.top')
	);

	// ---- The draft ---------------------------------------------------------------------------

	let over = false;
	let timer: ReturnType<typeof setTimeout> | undefined;
	function keep() {
		clearTimeout(timer);
		if (over) return;
		// A picture on its way is a line without an address: nothing to come back to.
		const text = body.replace(/^!\[[^\]\n]*\]\(\)\n?/gm, '');
		if (dirty) kept = keepDraft(draftKey, { title, body: text, note, base: initial.base, parent });
		else {
			dropDraft(draftKey);
			kept = false;
		}
	}
	$effect(() => {
		void [title, body, note, parent];
		clearTimeout(timer);
		timer = setTimeout(keep, 500);
	});
	onDestroy(() => {
		clearTimeout(timer);
		if (over || !untrack(() => dirty)) return;
		keep();
		toast.info(t('draft.kept'), { description: t('draft.keptHint') });
	});

	// ---- Saving and leaving --------------------------------------------------------------------

	async function save() {
		if (saving) return;
		error = null;
		titleError = title.trim() ? null : t('edit.titleMissing');
		if (titleError) {
			titleField?.focus();
			return;
		}
		if (uploading) return;
		saving = true;
		keep();
		over = true;
		try {
			if (await onsave({ title: title.trim(), body, note: note.trim(), parent }))
				dropDraft(draftKey);
		} catch (e) {
			over = false;
			error = errorMessage(e);
			keep();
		} finally {
			saving = false;
		}
	}

	async function cancel() {
		if (dirty) {
			const ok = await confirm({
				title: t('edit.discardTitle'),
				body: t('edit.discardBody'),
				confirmLabel: t('edit.discard'),
				cancelLabel: t('edit.keep'),
				danger: true
			});
			if (!ok) return;
		}
		over = true;
		dropDraft(draftKey);
		onclose();
	}

	function onkeydown(e: KeyboardEvent) {
		if ((e.ctrlKey || e.metaKey) && !e.altKey && e.key.toLowerCase() === 's') {
			e.preventDefault();
			void save();
		}
	}

	// ---- The size ------------------------------------------------------------------------------

	/** The text fills the window and scrolls by itself: toolbar and buttons are always there. */
	let rows = $state(14);
	let frame = $state<HTMLElement>();
	let noticeHeight = $state(0);
	$effect(() => {
		void noticeHeight;
		void tick().then(measure);
	});
	const LINE = 24.75;
	const onPhone = inPhoneFrame();
	/** With the keyboard up the note below the text has to be scrolled to. */
	const below = $derived(onPhone && phoneFrame.typing ? 112 : onPhone ? 215 : 190);
	$effect(() => {
		void below;
		measure();
	});
	function measure() {
		const view = document.getElementById('wiki-scroll');
		if (!view || !frame) return;
		const above = frame.getBoundingClientRect().top - view.getBoundingClientRect().top;
		const room = view.clientHeight - (above + view.scrollTop) - below;
		rows = Math.max(onPhone ? 6 : 9, Math.floor(room / LINE));
	}
	/**
	 * Start at the top of the text, not at its end, or where one was reading. The simple mode may
	 * still be loading. With a finger one first goes to the line one means: the keyboard waits.
	 */
	function begin(tries = 40) {
		if (!frame) return;
		const area = frame.querySelector<HTMLElement>('textarea, [contenteditable="true"]');
		if (!area) {
			if (tries && document.activeElement === document.body) setTimeout(begin, 50, tries - 1);
			return;
		}
		if (readingAt) {
			const block = [...area.children].find((el) => blockText(el) === readingAt);
			if (block) stayAt(block, area);
		}
		if (viewport.isTouch) return;
		area.focus({ preventScroll: true });
		if (area instanceof HTMLTextAreaElement) area.setSelectionRange(0, 0);
	}
	/** Pictures above push the place down as they arrive, for a moment. */
	function stayAt(block: Element, area: HTMLElement) {
		// Only the text scrolls: title and buttons stay where they are.
		const box = area.closest('.overflow-y-auto') ?? area;
		const go = () => {
			box.scrollTop += block.getBoundingClientRect().top - box.getBoundingClientRect().top - 8;
		};
		const done = new AbortController();
		area.addEventListener('load', go, { signal: done.signal, capture: true });
		for (const type of ['touchstart', 'pointerdown', 'wheel', 'keydown'])
			window.addEventListener(type, () => done.abort(), { signal: done.signal, capture: true });
		setTimeout(() => done.abort(), 2000);
		go();
	}
	const readingAt = wiki.readingAt;
	wiki.readingAt = null;
	onMount(() => {
		// The window, and on a phone the tabs that go and the keyboard that comes.
		const watch = new ResizeObserver(measure);
		const view = document.getElementById('wiki-scroll');
		if (view) watch.observe(view);
		void tick().then(() => {
			measure();
			if (!title) titleField?.focus();
			else begin();
		});
		return () => watch.disconnect();
	});

	function growTitle(el: HTMLTextAreaElement) {
		$effect(() => {
			void title;
			el.style.height = 'auto';
			el.style.height = `${el.scrollHeight}px`;
		});
	}
</script>

<svelte:window {onkeydown} />

<div class="mx-auto flex w-full max-w-[56rem] flex-col px-4 pb-8 sm:px-8">
	<div
		class="sticky top-0 z-20 -mx-4 flex items-center gap-2 bg-canvas/90 px-4 py-3 backdrop-blur-md sm:-mx-8 sm:px-8"
	>
		<div class="flex min-w-0 flex-1 items-center gap-1.5 text-[0.8125rem] text-subtle">
			{#if isNew}
				<span class="shrink-0 phone:sr-only">{t('edit.where')}</span>
				<Popover bind:open={picking} label={t('edit.where')}>
					{#snippet trigger(props)}
						<Button {...props} size="sm" iconRight={ChevronDown} class="min-w-0 !shrink">
							<span class="truncate">{parentTitle}</span>
						</Button>
					{/snippet}
					<div class="w-80 max-w-full p-2">
						<PagePicker
							bind:value={parent}
							label={t('edit.where')}
							onpick={() => (picking = false)}
						/>
					</div>
				</Popover>
			{:else if kept && dirty}
				<span class="truncate" role="status">{t('draft.saved')}</span>
			{/if}
		</div>
		<Button variant="ghost" onclick={cancel} disabled={saving}>{core('common.cancel')}</Button>
		<Button
			variant="primary"
			onclick={save}
			loading={saving}
			disabled={uploading}
			title={uploading ? t('edit.uploading') : undefined}
		>
			{saveLabel ?? t(isNew ? 'edit.create' : 'edit.save')}
		</Button>
	</div>

	<div bind:offsetHeight={noticeHeight}>{@render notice?.()}</div>
	{#if error}
		<p class="mb-3 rounded-lg bg-danger-soft px-3.5 py-2.5 text-sm text-danger-text" role="alert">
			{error}
		</p>
	{/if}

	<textarea
		bind:this={titleField}
		bind:value={title}
		{@attach growTitle}
		rows="1"
		maxlength="200"
		aria-label={t('edit.titleLabel')}
		aria-invalid={titleError ? 'true' : undefined}
		placeholder={t('edit.titlePlaceholder')}
		class="mt-1 block w-full resize-none overflow-hidden border-0 bg-transparent text-[2rem] leading-tight font-bold tracking-[-0.022em] text-fg outline-none placeholder:text-subtle/60 phone:text-[1.625rem]"
		oninput={() => {
			title = title.replace(/\s*\n\s*/g, ' ');
			titleError = null;
		}}
		onkeydown={(e) => {
			if (e.key !== 'Enter' || e.isComposing) return;
			e.preventDefault();
			if (e.ctrlKey || e.metaKey) void save();
			else frame?.querySelector<HTMLElement>('textarea, [contenteditable="true"]')?.focus();
		}}></textarea>
	{#if titleError}
		<p class="mt-1 text-xs text-danger-text" role="alert">{titleError}</p>
	{/if}

	<div bind:this={frame} class="mt-4 [--editor-top:4.25rem]">
		<MarkdownEditor
			bind:value={body}
			bind:uploading
			upload={uploadMedia}
			links={linkTargets}
			{rows}
			maxRows={rows}
			placeholder={t('edit.bodyPlaceholder')}
			aria-label={t('edit.body')}
			onsubmit={save}
			oncancel={cancel}
		/>
	</div>

	{#if !isNew}
		<Input
			bind:value={note}
			label={t('edit.note')}
			placeholder={t('edit.notePlaceholder')}
			maxlength={200}
			class="mt-4"
			onkeydown={(e) => {
				if (e.key === 'Enter' && !e.isComposing) void save();
			}}
		/>
	{/if}
</div>
