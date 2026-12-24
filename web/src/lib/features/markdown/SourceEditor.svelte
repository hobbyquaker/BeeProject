<script lang="ts">
	/**
	 * The Markdown mode of `<MarkdownEditor>`: the source in a text field, a preview, a toolbar and
	 * `@name` completion. Files and the frame around it belong to the parent.
	 */
	import { autoPlacement, computePosition, offset, shift } from '@floating-ui/dom';
	import {
		Bold,
		Code,
		FileSymlink,
		FileText,
		Heading,
		ImagePlus,
		Italic,
		Link,
		List,
		ListChecks,
		ListOrdered,
		Quote,
		Strikethrough
	} from '@lucide/svelte';
	import { tick } from 'svelte';
	import type { Attachment } from 'svelte/attachments';
	import { Avatar, IconButton, Tabs } from '$lib/components/ui';
	import type { IconComponent } from '$lib/components/ui';
	import { currentProject } from '$lib/stores';
	import { caretRect } from './caret';
	import {
		continueList,
		inCodeBlock,
		indentList,
		insertBlocks,
		insertLink,
		isUrl,
		mapPosition,
		toggleCode,
		toggleLines,
		toggleWrap,
		type Edit,
		type TextState
	} from './edit';
	import Markdown from './Markdown.svelte';
	import {
		linkMarkdown,
		linkQuery,
		linkSearch,
		type LinksFn,
		type LinkTarget
	} from './links.svelte';
	import { matchPeople, mentionQuery, type Person } from './mentions';
	import { t } from './messages';

	interface Props {
		value: string;
		people?: readonly Person[];
		links?: LinksFn;
		/** Whether files can be added (the parent uploads them). */
		files: boolean;
		/** Placeholders of uploads that are over; undo skips them. */
		settled: readonly string[];
		onpick: () => void;
		onfiles: (files: File[]) => void;
		/** Ctrl/Cmd+Enter; `false` when nobody listens. */
		onsubmit: () => boolean;
		oncancel?: () => void;
		id: string;
		label?: string;
		hint?: string;
		error?: string | null;
		placeholder?: string;
		rows: number;
		maxRows: number;
		disabled: boolean;
		autofocus: boolean;
		'aria-label'?: string;
	}
	let {
		value = $bindable(''),
		people,
		links,
		files,
		settled,
		onpick,
		onfiles,
		onsubmit,
		oncancel,
		id,
		label,
		hint,
		error,
		placeholder,
		rows,
		maxRows,
		disabled,
		autofocus,
		'aria-label': ariaLabel
	}: Props = $props();
	let tab = $state<'write' | 'preview'>('write');
	let area = $state<HTMLTextAreaElement>();
	let popup = $state<HTMLUListElement>();
	let previewHeight = $state(0);
	const topLayer = typeof HTMLElement !== 'undefined' && 'showPopover' in HTMLElement.prototype;
	const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);

	// ---- Text ------------------------------------------------------------------------------

	const selection = (): TextState => ({
		value,
		start: area?.selectionStart ?? value.length,
		end: area?.selectionEnd ?? value.length
	});

	/**
	 * Replace a range. Goes through the browser's editing command where possible, because that is
	 * what keeps Ctrl+Z working.
	 */
	function replace(from: number, to: number, insert: string) {
		const el = area;
		if (el && document.activeElement === el && value === el.value) {
			el.setSelectionRange(from, to);
			const done =
				from === to && !insert
					? true
					: document.execCommand?.(insert ? 'insertText' : 'delete', false, insert);
			if (!done) {
				el.setRangeText(insert, from, to, 'end');
				value = el.value;
			}
		} else {
			value = value.slice(0, from) + insert + value.slice(to);
		}
	}

	function apply(edit: Edit | null): boolean {
		if (!edit || !area) return false;
		area.focus();
		replace(edit.from, edit.to, edit.insert);
		area.setSelectionRange(edit.start, edit.end);
		return true;
	}

	async function run(make: (s: TextState) => Edit) {
		if (disabled) return;
		if (tab === 'preview') {
			tab = 'write';
			await tick();
		}
		apply(make(selection()));
	}

	// Grow with the text.
	$effect(() => {
		void value;
		const el = area;
		if (!el || tab !== 'write') return;
		const style = getComputedStyle(el);
		const line = parseFloat(style.lineHeight) || 22;
		const pad = parseFloat(style.paddingTop) + parseFloat(style.paddingBottom);
		// Measuring shrinks the field for a moment; keep the page where it is.
		const holder = el.parentElement!;
		holder.style.minHeight = `${holder.offsetHeight}px`;
		el.style.height = 'auto';
		const max = line * maxRows + pad;
		el.style.height = `${Math.min(el.scrollHeight, max)}px`;
		el.style.overflowY = el.scrollHeight > max ? 'auto' : 'hidden';
		holder.style.minHeight = '';
	});

	// Once for each field: the props arrive as one object, so any of them runs this again, and the
	// caret would leave the place where one has tapped in the meantime (B-15).
	let started: HTMLTextAreaElement | undefined;
	$effect(() => {
		if (!autofocus || !area || area === started) return;
		started = area;
		area.focus();
		area.setSelectionRange(area.value.length, area.value.length);
	});

	function select(next: 'write' | 'preview') {
		if (next === 'preview') previewHeight = area?.offsetHeight ?? 0;
		query = null;
		tab = next;
	}

	// ---- Keys ------------------------------------------------------------------------------

	let shift_ = false;

	/**
	 * Attached to the element itself, not delegated: Escape has to stop here, before a dialog
	 * around the editor hears it on the document.
	 */
	const keys: Attachment<HTMLTextAreaElement> = (el) => {
		el.addEventListener('keydown', onkeydown);
		el.addEventListener('beforeinput', onbeforeinput);
		return () => {
			el.removeEventListener('keydown', onkeydown);
			el.removeEventListener('beforeinput', onbeforeinput);
		};
	};

	function onkeydown(e: KeyboardEvent) {
		shift_ = e.shiftKey;
		if (e.isComposing) return;
		const stop = () => {
			e.preventDefault();
			e.stopPropagation();
		};
		if (listed) {
			if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
				stop();
				active = (active + (e.key === 'ArrowDown' ? 1 : -1) + count) % count;
				return;
			}
			if ((e.key === 'Enter' && !e.ctrlKey && !e.metaKey) || (e.key === 'Tab' && !e.shiftKey)) {
				stop();
				choose(active);
				return;
			}
			if (e.key === 'Escape') {
				stop();
				dismissedAt = (listed === 'people' ? query : linkAt)!.from;
				query = null;
				linkAt = null;
				return;
			}
		}
		if (e.key === 'Escape') {
			if (!oncancel) return;
			stop();
			oncancel();
			return;
		}
		if (e.key === 'Tab' && !e.ctrlKey && !e.altKey && !e.metaKey) {
			if (apply(indentList(selection(), e.shiftKey ? -1 : 1))) stop();
			return;
		}
		if (!(isMac ? e.metaKey : e.ctrlKey) || e.altKey) return;
		if (e.key === 'Enter') {
			if (onsubmit()) stop();
			return;
		}
		if (e.shiftKey) return;
		const tool = tools.find((x) => x.key === e.key.toLowerCase());
		if (tool) {
			stop();
			void run(tool.edit);
		}
	}

	/** Enter, also from the keyboard of a phone, which sends no usable key event. */
	function onbeforeinput(e: InputEvent) {
		if (e.inputType !== 'insertLineBreak' || shift_ || e.isComposing || !e.cancelable) return;
		const edit = continueList(selection());
		if (!edit) return;
		e.preventDefault();
		apply(edit);
	}

	// ---- Toolbar ---------------------------------------------------------------------------

	interface Tool {
		id: string;
		icon: IconComponent;
		key?: string;
		edit: (s: TextState) => Edit;
	}
	const tools: Tool[] = [
		{ id: 'heading', icon: Heading, edit: (s) => toggleLines(s, 'heading') },
		{ id: 'bold', icon: Bold, key: 'b', edit: (s) => toggleWrap(s, '**') },
		{ id: 'italic', icon: Italic, key: 'i', edit: (s) => toggleWrap(s, '_') },
		{ id: 'strike', icon: Strikethrough, edit: (s) => toggleWrap(s, '~~') },
		{ id: 'link', icon: Link, key: 'k', edit: (s) => insertLink(s) },
		{ id: 'task', icon: ListChecks, edit: (s) => toggleLines(s, 'task') },
		{ id: 'bullet', icon: List, edit: (s) => toggleLines(s, 'bullet') },
		{ id: 'ordered', icon: ListOrdered, edit: (s) => toggleLines(s, 'ordered') },
		{ id: 'quote', icon: Quote, edit: (s) => toggleLines(s, 'quote') },
		{ id: 'code', icon: Code, key: 'e', edit: toggleCode }
	];
	/** One Tab stop for the whole toolbar; the arrow keys move inside it. */
	let tabStop = $state(0);

	function ontoolbarkey(e: KeyboardEvent & { currentTarget: HTMLElement }) {
		const buttons = [...e.currentTarget.querySelectorAll('button')];
		const at = buttons.indexOf(document.activeElement as HTMLButtonElement);
		const to = { ArrowRight: at + 1, ArrowLeft: at - 1, Home: 0, End: buttons.length - 1 }[e.key];
		if (at < 0 || to === undefined) return;
		e.preventDefault();
		tabStop = (to + buttons.length) % buttons.length;
		buttons[tabStop].focus();
	}

	// ---- Mentions --------------------------------------------------------------------------

	let query = $state<{ from: number; query: string } | null>(null);
	let active = $state(0);
	/** Escape closes the list for this @ until another one is typed. */
	let dismissedAt: number | null = null;
	const all = $derived(people ?? currentProject.users);
	const matches = $derived.by(() => {
		if (!query) return [];
		const found = matchPeople(all, query.query);
		// The whole name is there: nothing to complete, Enter is Enter again.
		return found.length === 1 && found[0].name.toLowerCase() === query.query.toLowerCase()
			? []
			: found;
	});

	function oninput(e: Event) {
		const type = (e as InputEvent).inputType;
		if (type === 'historyUndo' || type === 'historyRedo') {
			// Never stop at a placeholder whose upload is over: nothing would replace it any more.
			if (settled.some((p) => value.includes(p))) {
				queueMicrotask(() => document.execCommand(type === 'historyUndo' ? 'undo' : 'redo'));
			}
		}
		lookForMention();
	}

	/** `[[` completion, when the host offers targets (`links`). */
	let linkAt = $state<{ from: number; query: string } | null>(null);
	const search = linkSearch(() => links);
	$effect(() => search.search(linkAt ? linkAt.query : null));
	const listed = $derived<'people' | 'links' | null>(
		query && matches.length ? 'people' : linkAt && search.items.length ? 'links' : null
	);
	const count = $derived(listed === 'people' ? matches.length : search.items.length);

	function lookForMention() {
		if (!area || area.selectionStart !== area.selectionEnd) {
			query = null;
			linkAt = null;
			return;
		}
		const caret = area.selectionStart;
		const typed = (all.length ? mentionQuery(area.value, caret) : null) ?? null;
		const link = !typed && links ? linkQuery(area.value, caret) : null;
		const next = typed ?? link;
		if (!next || next.from !== dismissedAt) dismissedAt = null;
		const show = next && dismissedAt === null && !inCodeBlock(area.value, next.from) ? next : null;
		if (show?.query !== (query ?? linkAt)?.query) active = 0;
		query = typed ? show : null;
		linkAt = link ? show : null;
	}

	function choose(index: number) {
		if (listed === 'people') mention(matches[index]);
		else if (listed === 'links') linkTo(search.items[index]);
	}

	function linkTo(target: LinkTarget) {
		if (!linkAt || !area) return;
		const insert = linkMarkdown(target);
		const caret = linkAt.from + insert.length;
		apply({ from: linkAt.from, to: area.selectionStart, insert, start: caret, end: caret });
		linkAt = null;
	}

	/** The toolbar button: the same list, as if `[[` had been typed. */
	async function startLink() {
		if (disabled) return;
		if (tab === 'preview') {
			tab = 'write';
			await tick();
		}
		const s = selection();
		apply({ from: s.start, to: s.end, insert: '[[', start: s.start + 2, end: s.start + 2 });
		lookForMention();
	}

	function mention(person: Person) {
		if (!query || !area) return;
		const to = area.selectionStart;
		const insert = `@${person.name} `;
		const caret = query.from + insert.length;
		apply({ from: query.from, to, insert, start: caret, end: caret });
		query = null;
	}

	$effect(() => {
		const anchor = listed === 'people' ? query : listed === 'links' ? linkAt : null;
		void count;
		if (!anchor || !popup || !area) return;
		const el = area;
		const at = anchor.from;
		const reference = {
			contextElement: el,
			getBoundingClientRect() {
				const box = el.getBoundingClientRect();
				const caret = caretRect(el, at);
				return new DOMRect(box.left + caret.left, box.top + caret.top, 1, caret.height);
			}
		};
		// In the top layer, so no scrolling dialog cuts it off, and still a child of the editor, so
		// a dialog does not take a click in it for one outside.
		if (popup.isConnected && !popup.matches('[data-open]')) {
			popup.showPopover?.();
			popup.dataset.open = '';
		}
		void computePosition(reference, popup, {
			strategy: 'fixed',
			placement: 'bottom-start',
			middleware: [
				offset(4),
				autoPlacement({ allowedPlacements: ['bottom-start', 'top-start'], padding: 8 }),
				shift({ padding: 8 })
			]
		}).then(({ x, y }) => {
			if (popup) Object.assign(popup.style, { left: `${x}px`, top: `${y}px`, opacity: '1' });
		});
	});

	// ---- Files -----------------------------------------------------------------------------

	/** Put the placeholders of new uploads into the text: at the point of a drop, or at the caret. */
	export async function insertUploads(placeholders: string[], point?: { x: number; y: number }) {
		if (tab === 'preview') {
			tab = 'write';
			await tick();
		}
		let at: number | undefined;
		if (point && area && document.elementFromPoint(point.x, point.y) === area) {
			const found = document.caretPositionFromPoint?.(point.x, point.y);
			if (found?.offsetNode === area) at = found.offset;
		}
		const where = at === undefined ? selection() : { value, start: at, end: at };
		apply(insertBlocks(where, placeholders));
	}

	/** Swap the placeholder for the result without disturbing whoever is typing. */
	export function settle(placeholder: string, markdown: string | null) {
		const from = value.indexOf(placeholder);
		if (from < 0) return; // deleted meanwhile, or the host took the text away
		let to = from + placeholder.length;
		if (markdown === null && value[to] === '\n') to++;
		const insert = markdown ?? '';
		const { start, end } = selection();
		const scroll = area?.scrollTop ?? 0;
		replace(from, to, insert);
		if (!area) return;
		const move = (pos: number) => mapPosition(pos, from, to, insert.length);
		const restore = () => {
			area?.setSelectionRange(move(start), move(end));
			if (area) area.scrollTop = scroll;
		};
		if (area.value === value) restore();
		else void tick().then(restore);
	}

	export function focus() {
		area?.focus();
	}

	function onpaste(e: ClipboardEvent) {
		const data = e.clipboardData;
		if (!data) return;
		const text = data.getData('text/plain');
		// Office programs put a picture of the text next to the text: then the text is meant.
		if (files && data.files.length && !text) {
			e.preventDefault();
			onfiles([...data.files]);
			return;
		}
		const s = selection();
		const chosen = s.value.slice(s.start, s.end);
		if (chosen.trim() && !chosen.includes('\n') && !isUrl(chosen) && isUrl(text)) {
			e.preventDefault();
			apply(insertLink(s, text));
		}
	}
</script>

<div class="flex flex-wrap items-end justify-between gap-x-3 border-b border-line px-1.5">
	<Tabs
		value={tab}
		onchange={select}
		label={t('tab.label')}
		tabs={[
			{ value: 'write', label: t('tab.write') },
			{ value: 'preview', label: t('tab.preview') }
		]}
		listClass="border-b-0 pb-px"
	/>
	<div
		role="toolbar"
		tabindex="-1"
		aria-label={t('toolbar.label')}
		aria-controls={id}
		class="flex min-w-0 [scrollbar-width:none] items-center gap-0.5 overflow-x-auto py-1 max-sm:-mx-1.5 max-sm:w-[calc(100%+0.75rem)] max-sm:border-t max-sm:border-line max-sm:[mask-image:linear-gradient(to_left,transparent,black_2rem)] max-sm:pr-6 max-sm:pl-1.5 {tab ===
		'preview'
			? 'max-sm:hidden sm:invisible'
			: ''}"
		onkeydown={ontoolbarkey}
	>
		{#if files}
			<IconButton
				icon={ImagePlus}
				label={t('toolbar.image')}
				size="sm"
				tooltipSide="top"
				tabindex={tabStop === 0 ? 0 : -1}
				{disabled}
				onclick={onpick}
			/>
			<span class="mx-1 h-4 w-px shrink-0 bg-line" aria-hidden="true"></span>
		{/if}
		{#each tools as tool, i (tool.id)}
			{const at = $derived(files ? i + 1 : i)}
			<IconButton
				icon={tool.icon}
				label={t(`toolbar.${tool.id}` as Parameters<typeof t>[0])}
				shortcut={tool.key ? `Mod ${tool.key.toUpperCase()}` : undefined}
				size="sm"
				tooltipSide="top"
				tabindex={tabStop === at ? 0 : -1}
				{disabled}
				onmousedown={(e: MouseEvent) => e.preventDefault()}
				onclick={() => run(tool.edit)}
			/>
		{/each}
		{#if links}
			<IconButton
				icon={FileSymlink}
				label={t('toolbar.pageLink')}
				size="sm"
				tooltipSide="top"
				tabindex={tabStop === tools.length + (files ? 1 : 0) ? 0 : -1}
				{disabled}
				onmousedown={(e: MouseEvent) => e.preventDefault()}
				onclick={startLink}
			/>
		{/if}
	</div>
</div>

<div class={tab === 'preview' ? 'hidden' : ''}>
	<textarea
		bind:this={area}
		bind:value
		{@attach keys}
		{id}
		{rows}
		{disabled}
		{placeholder}
		class="block w-full resize-none bg-transparent px-3 py-2.5 text-[0.9375rem] leading-relaxed text-fg outline-none placeholder:text-subtle touch:text-base"
		aria-label={ariaLabel ?? (label ? undefined : t('editor.label'))}
		aria-invalid={error ? 'true' : undefined}
		aria-describedby={error || hint ? `${id}-msg` : undefined}
		aria-autocomplete={all.length ? 'list' : undefined}
		aria-controls={listed ? `${id}-people` : undefined}
		aria-activedescendant={listed ? `${id}-person-${active}` : undefined}
		{oninput}
		onclick={lookForMention}
		onkeyup={(e) => {
			if (/^(Arrow(Left|Right)|Home|End)$/.test(e.key)) lookForMention();
		}}
		onblur={() => {
			query = null;
			linkAt = null;
		}}
		{onpaste}></textarea>
</div>
{#if tab === 'preview'}
	<div class="px-3 py-2.5" style="min-height: {previewHeight}px">
		{#if value.trim()}
			<Markdown source={value} {people} onchange={(v) => (value = v)} />
		{:else}
			<p class="text-sm text-subtle">{t('preview.empty')}</p>
		{/if}
	</div>
{/if}

{#if listed}
	<ul
		bind:this={popup}
		id="{id}-people"
		popover={topLayer ? 'manual' : undefined}
		role="listbox"
		aria-label={listed === 'people' ? t('editor.people') : t('toolbar.pageLink')}
		class="bee-popover fixed inset-auto top-0 left-0 m-0 w-max max-w-[min(20rem,calc(100vw-1rem))] min-w-44 p-1"
		style="opacity: 0"
	>
		{#if listed === 'people'}
			{#each matches as person, i (person.id)}
				<!-- The keyboard stays in the text field, which handles the keys. -->
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<li
					id="{id}-person-{i}"
					role="option"
					aria-selected={i === active}
					data-highlighted={i === active ? '' : undefined}
					class="bee-menu-item"
					onpointerenter={() => (active = i)}
					onmousedown={(e) => e.preventDefault()}
					onclick={() => mention(person)}
				>
					<Avatar user={{ avatar_url: null, ...person }} size="sm" />
					<span class="truncate">{person.name}</span>
				</li>
			{/each}
		{:else}
			{#each search.items as target, i (target.href + target.title)}
				{const Icon = $derived(target.icon ?? FileText)}
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<li
					id="{id}-person-{i}"
					role="option"
					aria-selected={i === active}
					data-highlighted={i === active ? '' : undefined}
					class="bee-menu-item"
					onpointerenter={() => (active = i)}
					onmousedown={(e) => e.preventDefault()}
					onclick={() => linkTo(target)}
				>
					<Icon size={16} class="shrink-0 text-muted" strokeWidth={1.9} aria-hidden="true" />
					<span class="truncate">{target.title}</span>
					{#if target.hint}
						<span class="ml-auto truncate pl-3 text-xs text-subtle">{target.hint}</span>
					{/if}
				</li>
			{/each}
		{/if}
	</ul>
{/if}
