<script lang="ts">
	/**
	 * The simple mode of `<MarkdownEditor>`: the text as it will look, a toolbar like a word
	 * processor, tables, pictures, checklists. What it reads and writes is markdown (`document.ts`).
	 * Loaded on demand by the parent, with ProseMirror.
	 */
	import '../markdown.css';
	import './wysiwyg.css';
	import { autoUpdate, computePosition, flip, offset, shift } from '@floating-ui/dom';
	import {
		Bold,
		BetweenHorizontalEnd,
		BetweenVerticalEnd,
		ChevronDown,
		CodeXml,
		ExternalLink,
		FileSymlink,
		FileText,
		Heading1,
		Heading2,
		Heading3,
		ImagePlus,
		Italic,
		Link,
		LinkOff,
		List,
		ListChecks,
		ListOrdered,
		Minus,
		Pilcrow,
		Plus,
		Redo2,
		Strikethrough,
		Table,
		TableColumnsSplit,
		TableRowsSplit,
		TextAlignCenter,
		TextAlignEnd,
		TextAlignStart,
		TextQuote,
		Trash2,
		Undo2
	} from '@lucide/svelte';
	import { redoDepth, undoDepth } from 'prosemirror-history';
	import { EditorState, NodeSelection, TextSelection, type Command } from 'prosemirror-state';
	import { EditorView } from 'prosemirror-view';
	import { onMount, untrack } from 'svelte';
	import {
		Avatar,
		Button,
		IconButton,
		Input,
		Menu,
		MenuItem,
		MenuSeparator
	} from '$lib/components/ui';
	import type { IconComponent } from '$lib/components/ui';
	import { currentProject, projects } from '$lib/stores';
	import { linkQuery, linkSearch, type LinksFn } from '../links.svelte';
	import { matchPeople, mentionNames, mentionQuery, type Person } from '../mentions';
	import { t } from '../messages';
	import { renderMarkdown } from '../render';
	import { parseInline } from './convert';
	import { parseDocument, serializeDocument, type Source } from './document';
	import * as ed from './editor';
	import { schema } from './schema';

	interface Props {
		value: string;
		people?: readonly Person[];
		links?: LinksFn;
		files: boolean;
		/** Placeholders of uploads that are over, with their result. Undo must not bring them back. */
		results: ReadonlyMap<string, string | null>;
		onpick: () => void;
		onfiles: (files: File[]) => void;
		onsubmit: () => boolean;
		oncancel?: () => void;
		/** The text cannot be edited here without changing it: the parent opens it as markdown. */
		onunsupported: () => void;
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
		results,
		onpick,
		onfiles,
		onsubmit,
		oncancel,
		onunsupported,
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

	const n = schema.nodes;
	const m = schema.marks;
	const topLayer = typeof HTMLElement !== 'undefined' && 'showPopover' in HTMLElement.prototype;

	let host = $state<HTMLDivElement>();
	let view = $state.raw<EditorView>();
	/** Counts every change of the editor's state: what the toolbar shows hangs on it. */
	let rev = $state(0);
	let focused = $state(false);
	let source: Source;
	/** The text the document stands for; anything else in `value` came from outside. */
	let emitted = untrack(() => value);

	const all = $derived(people ?? currentProject.users);
	const lookups = $derived<ed.Lookups>({
		names: mentionNames(all),
		projectKeys: [
			...projects.list.map((p) => p.key),
			...(currentProject.project ? [currentProject.project.key] : [])
		],
		placeholder: placeholder ?? t('simple.placeholder')
	});

	// ---- The document ----------------------------------------------------------------------

	function read(text: string): EditorState | null {
		const parsed = parseDocument(text);
		// The promise of this mode: a text that is only opened stays as it is, to the byte.
		if (serializeDocument(parsed.doc, parsed) !== text) return null;
		source = parsed;
		return EditorState.create({ doc: ed.withTrailing(parsed.doc), plugins });
	}

	const plugins = ed.plugins({
		submit: () => onsubmit(),
		link: () => openLink(),
		lookups: () => lookups
	});

	onMount(() => {
		const state = read(value);
		if (!state || !host) {
			onunsupported();
			return;
		}
		const created = new EditorView(host, {
			state,
			editable: () => !disabled,
			attributes: () => ({
				id,
				class: 'md bee-wysiwyg',
				role: 'textbox',
				'aria-multiline': 'true',
				'aria-label': ariaLabel ?? label ?? t('editor.label'),
				...(error ? { 'aria-invalid': 'true' } : {}),
				...(error || hint ? { 'aria-describedby': `${id}-msg` } : {})
			}),
			nodeViews: { raw_block: rawView, table: ed.tableView },
			dispatchTransaction(tr) {
				created.updateState(created.state.apply(tr));
				if (tr.docChanged) {
					resettle(created);
					const text = serializeDocument(created.state.doc, source);
					emitted = text;
					if (text !== value) value = text;
				}
				rev++;
				lookAround(created);
			},
			handleKeyDown: onkey,
			handlePaste(v, event) {
				const data = event.clipboardData;
				if (!data) return false;
				const text = data.getData('text/plain');
				if (files && data.files.length && !text) {
					onfiles([...data.files]);
					return true;
				}
				// An address pasted onto a few words makes them a link.
				const sel = v.state.selection;
				const { from, to, empty } = sel;
				const href = /^(https?:\/\/|www\.)\S+$/i.test(text.trim()) ? ed.cleanHref(text) : null;
				if (
					href &&
					!empty &&
					sel.$from.sameParent(sel.$to) &&
					sel.$from.parent.type !== n.code_block
				)
					return ed.setLink(from, to, href)(v.state, v.dispatch);
				return false;
			},
			clipboardTextParser(text, context) {
				// Plain text may well be markdown (from a chat, a README): read it as such.
				if (context.parent.type === n.code_block) return null as never;
				return ed.sliceOf(text);
			},
			handleClickOn(v, _pos, node, nodePos, event) {
				// The box of a checklist item is drawn left of it.
				if (node.type !== n.list_item || node.attrs.checked === null || !v.editable) return false;
				const li = v.nodeDOM(nodePos);
				if (event.target !== li || event.clientX >= (li as Element).getBoundingClientRect().left)
					return false;
				v.dispatch(v.state.tr.setNodeMarkup(nodePos, null, { checked: !node.attrs.checked }));
				return true;
			},
			handleClick(_v, _pos, event) {
				const link = (event.target as Element).closest?.('a[href]');
				if (link && (event.metaKey || event.ctrlKey)) {
					window.open(link.getAttribute('href')!, '_blank', 'noopener,noreferrer');
					return true;
				}
				return false;
			},
			handleDOMEvents: {
				focus: () => void (focused = true),
				// Not at once: when the editor is taken away while it has the focus (Escape in a
				// comment), the browser sends the blur in the middle of Svelte's update, where state
				// must not be written (state_unsafe_mutation).
				blur: () =>
					queueMicrotask(() => {
						if (view?.hasFocus()) return; // it came back in the meantime
						focused = false;
						suggest = null;
					}),
				// Never follow a link while editing.
				click: (_v, event) => {
					if ((event.target as Element).closest?.('a')) event.preventDefault();
				}
			}
		});
		view = created;
		if (autofocus) focus(true);
		// The label belongs to a `div`, which a label cannot focus by itself.
		const labelEl = document.querySelector<HTMLLabelElement>(`label[for="${CSS.escape(id)}"]`);
		const onlabel = () => focus();
		labelEl?.addEventListener('click', onlabel);
		return () => {
			labelEl?.removeEventListener('click', onlabel);
			created.destroy();
			view = undefined;
		};
	});

	// The text changed from outside (the host emptied it, a live update, the other mode).
	$effect(() => {
		const text = value;
		const v = view;
		if (!v || text === emitted) return;
		untrack(() => {
			const state = read(text);
			if (!state) return onunsupported();
			emitted = text;
			const at = Math.min(v.state.selection.head, state.doc.content.size);
			v.updateState(state);
			v.dispatch(v.state.tr.setSelection(TextSelection.near(v.state.doc.resolve(at))));
		});
	});

	// Compared by content: the props arrive as one object, so without that any of them (the height,
	// when the phone's tabs make room for the keyboard) would run these effects. And an update of the
	// editor writes its own selection back: in the moment after a tap, when the browser has placed the
	// caret but not yet reported it (Firefox), that takes the caret away from the finger.
	const lookupsNow = $derived(JSON.stringify(lookups));
	const attributesNow = $derived(
		JSON.stringify([disabled, error, hint, ariaLabel ?? label ?? t('editor.label')])
	);
	$effect(() => {
		void lookupsNow;
		const v = view;
		untrack(() => v?.dispatch(v.state.tr.setMeta(ed.lookupsKey, true)));
	});
	$effect(() => {
		void attributesNow;
		const v = view;
		untrack(() => v?.setProps({}));
	});

	export function focus(atEnd = false) {
		const v = view;
		if (!v) return;
		if (atEnd) v.dispatch(v.state.tr.setSelection(TextSelection.atEnd(v.state.doc)));
		v.focus();
	}

	function run(command: Command) {
		const v = view;
		if (!v || disabled) return;
		command(v.state, v.dispatch, v);
		v.focus();
	}
	/** After a menu: it hands the focus to its button first, then the text gets it back. */
	function runLater(command: Command | (() => void)) {
		const v = view;
		if (!v || disabled) return;
		if (command.length === 0) (command as () => void)();
		else (command as Command)(v.state, v.dispatch, v);
		setTimeout(() => v.focus(), 60);
	}

	/** A block the editor does not open: shown as the page will show it, or as its source. */
	function rawView(node: import('prosemirror-model').Node) {
		const dom = document.createElement('div');
		dom.className = 'md-raw-block';
		dom.contentEditable = 'false';
		const note = document.createElement('span');
		note.className = 'md-raw-note';
		note.textContent = t('raw.note');
		dom.append(note);
		const shown = document.createElement('div');
		shown.className = 'md';
		shown.append(renderMarkdown(node.attrs.source as string));
		if (shown.textContent?.trim() || shown.querySelector('img, hr, table')) dom.append(shown);
		else {
			const pre = document.createElement('pre');
			pre.textContent = node.attrs.source as string;
			dom.append(pre);
		}
		return { dom, ignoreMutation: () => true };
	}

	// ---- Uploads ---------------------------------------------------------------------------

	const altOf = (placeholder: string) => placeholder.slice(2, -3);
	const pendingImage = (alt: string) => n.image.create({ src: '', alt });

	/** Put the placeholders of new uploads into the text: at the point of a drop, or at the caret. */
	export function insertUploads(placeholders: string[], point?: { x: number; y: number }) {
		const v = view;
		if (!v) return;
		const state = v.state;
		let at_ = state.selection.$from;
		const dropped = point ? v.posAtCoords({ left: point.x, top: point.y }) : null;
		if (dropped) at_ = state.doc.resolve(dropped.pos);
		const images = placeholders.flatMap((p, i) =>
			i ? [n.hard_break.create({ kind: 'soft' }), pendingImage(altOf(p))] : [pendingImage(altOf(p))]
		);
		const tr = state.tr;
		const cell = at_.parent.type === n.table_cell || at_.parent.type === n.table_header;
		if (cell || !at_.parent.isTextblock || at_.parent.type === n.code_block) {
			if (cell) tr.insert(at_.pos, images);
			else {
				// Between blocks, or in code: a paragraph of its own after it.
				const at = at_.depth ? at_.after(at_.depth) : at_.pos;
				tr.insert(at, n.paragraph.create(null, images));
			}
		} else if (at_.parent.content.size === 0 && at_.parent.type === n.paragraph) {
			tr.insert(at_.pos, images);
		} else {
			const at = at_.after(at_.depth);
			tr.insert(at, n.paragraph.create(null, images));
			const end = at + 2 + images.reduce((sum, x) => sum + x.nodeSize, 0);
			if (end >= tr.doc.content.size) tr.insert(end, n.paragraph.create());
			tr.setSelection(TextSelection.near(tr.doc.resolve(end)));
		}
		v.dispatch(tr.scrollIntoView());
		v.focus();
	}

	/** Swap a placeholder for what the upload returned (`null`: it failed, the placeholder goes). */
	export function settle(placeholder: string, markdown: string | null) {
		const v = view;
		if (!v) return;
		const alt = altOf(placeholder);
		const hits: { pos: number; lonely: boolean }[] = [];
		v.state.doc.descendants((node, pos, parent) => {
			if (node.type === n.image && !node.attrs.src && node.attrs.alt === alt)
				hits.push({ pos, lonely: parent?.type === n.paragraph && parent.childCount === 1 });
			return true;
		});
		if (!hits.length) return;
		const tr = v.state.tr.setMeta('addToHistory', false);
		for (const hit of hits.reverse()) {
			if (markdown !== null) tr.replaceWith(hit.pos, hit.pos + 1, parseInline(markdown));
			else if (hit.lonely) tr.delete(hit.pos - 1, hit.pos + 2);
			else tr.delete(hit.pos, hit.pos + 1);
		}
		v.dispatch(tr);
	}

	/** Undo and redo can bring a placeholder back whose upload is long over: settle it again. */
	function resettle(v: EditorView) {
		if (!results.size) return;
		const again: string[] = [];
		v.state.doc.descendants((node) => {
			if (node.type !== n.image || node.attrs.src) return true;
			const placeholder = `![${node.attrs.alt as string}]()`;
			if (results.has(placeholder)) again.push(placeholder);
			return true;
		});
		for (const placeholder of again) settle(placeholder, results.get(placeholder)!);
	}

	// ---- The toolbar -----------------------------------------------------------------------

	interface Shown {
		strong: boolean;
		em: boolean;
		strike: boolean;
		link: boolean;
		block: ed.BlockKind;
		list: ed.ListKind | null;
		table: boolean;
		align: string | null;
		undo: boolean;
		redo: boolean;
	}
	const shown = $derived.by<Shown | null>(() => {
		void rev;
		const s = view?.state;
		if (!s) return null;
		return {
			strong: ed.markActive(s, m.strong),
			em: ed.markActive(s, m.em),
			strike: ed.markActive(s, m.strike),
			link: !!ed.linkAround(s),
			block: ed.blockKind(s),
			list: ed.listKind(s),
			table: ed.inTable(s),
			align: ed.table.alignOf(s),
			undo: undoDepth(s) > 0,
			redo: redoDepth(s) > 0
		};
	});

	interface Tool {
		id: string;
		icon: IconComponent;
		label: string;
		shortcut?: string;
		active?: boolean;
		off?: boolean;
		run: () => void;
		/** A thin line before this one. */
		gap?: boolean;
	}
	const tools = $derived<Tool[]>([
		{
			id: 'bold',
			icon: Bold,
			label: t('toolbar.bold'),
			shortcut: 'Mod B',
			active: shown?.strong,
			run: () => run(ed.toggleStrong)
		},
		{
			id: 'italic',
			icon: Italic,
			label: t('toolbar.italic'),
			shortcut: 'Mod I',
			active: shown?.em,
			run: () => run(ed.toggleEm)
		},
		{
			id: 'strike',
			icon: Strikethrough,
			label: t('toolbar.strike'),
			active: shown?.strike,
			run: () => run(ed.toggleStrike)
		},
		{
			id: 'bullet',
			icon: List,
			label: t('toolbar.bullet'),
			active: shown?.list === 'bullet',
			run: () => run(ed.toggleList('bullet')),
			gap: true
		},
		{
			id: 'ordered',
			icon: ListOrdered,
			label: t('toolbar.ordered'),
			active: shown?.list === 'ordered',
			run: () => run(ed.toggleList('ordered'))
		},
		{
			id: 'task',
			icon: ListChecks,
			label: t('toolbar.task'),
			active: shown?.list === 'task',
			run: () => run(ed.toggleList('task'))
		},
		{
			id: 'link',
			icon: Link,
			label: t('toolbar.link'),
			shortcut: 'Mod K',
			active: shown?.link,
			run: () => openLink(),
			gap: true
		},
		...(links
			? [
					{
						id: 'page',
						icon: FileSymlink,
						label: t('toolbar.pageLink'),
						run: () => run((state, dispatch) => (dispatch?.(state.tr.insertText('[[')), true))
					}
				]
			: []),
		...(files
			? [{ id: 'image', icon: ImagePlus, label: t('toolbar.image'), run: () => onpick() }]
			: []),
		{ id: 'table', icon: Table, label: t('insert.table'), run: () => run(ed.insertTable()) }
	]);

	const styles: { kind: ed.BlockKind; icon: IconComponent; class: string }[] = [
		{ kind: 'paragraph', icon: Pilcrow, class: '' },
		{ kind: 'h1', icon: Heading1, class: 'text-lg font-bold tracking-tight' },
		{ kind: 'h2', icon: Heading2, class: 'text-base font-semibold' },
		{ kind: 'h3', icon: Heading3, class: 'text-[0.9375rem] font-semibold' }
	];
	const styleName = (kind: ed.BlockKind) =>
		t(`style.${kind === 'h4' || kind === 'h5' || kind === 'h6' ? 'h3' : kind}`);

	interface Insert {
		id: string;
		icon: IconComponent;
		label: string;
		words: string;
		run: Command | (() => void);
	}
	const inserts = $derived<Insert[]>([
		...styles.slice(1).map((s) => ({
			id: s.kind,
			icon: s.icon,
			label: t(`style.${s.kind as 'h1' | 'h2' | 'h3'}`),
			words: 'heading title überschrift titel',
			run: ed.setBlock(s.kind)
		})),
		{
			id: 'bullet',
			icon: List,
			label: t('insert.bullet'),
			words: 'list bullets liste aufzählung punkte',
			run: ed.toggleList('bullet')
		},
		{
			id: 'ordered',
			icon: ListOrdered,
			label: t('insert.ordered'),
			words: 'numbered list nummerierte liste zahlen',
			run: ed.toggleList('ordered')
		},
		{
			id: 'task',
			icon: ListChecks,
			label: t('insert.task'),
			words: 'checklist todo task checkliste aufgaben haken',
			run: ed.toggleList('task')
		},
		{
			id: 'table',
			icon: Table,
			label: t('insert.table'),
			words: 'table tabelle',
			run: ed.insertTable()
		},
		...(files
			? [
					{
						id: 'image',
						icon: ImagePlus,
						label: t('insert.image'),
						words: 'picture image photo bild foto',
						run: () => onpick()
					}
				]
			: []),
		{
			id: 'quote',
			icon: TextQuote,
			label: t('insert.quote'),
			words: 'quote zitat',
			run: ed.toggleQuote
		},
		{
			id: 'rule',
			icon: Minus,
			label: t('insert.rule'),
			words: 'divider line rule trennlinie linie strich',
			run: ed.insertRule
		},
		{
			id: 'code',
			icon: CodeXml,
			label: t('insert.code'),
			words: 'code block',
			run: ed.insertCode
		}
	]);
	/** What the "+" button offers: everything that has no button of its own. */
	const extras = $derived(inserts.filter((i) => ['quote', 'rule', 'code'].includes(i.id)));

	/** One Tab stop for the whole toolbar; the arrow keys move inside it. */
	let tabStop = $state(0);
	function ontoolbarkey(e: KeyboardEvent & { currentTarget: HTMLElement }) {
		const buttons = [...e.currentTarget.querySelectorAll<HTMLElement>('button:not(:disabled)')];
		const at = buttons.indexOf(document.activeElement as HTMLElement);
		const to = { ArrowRight: at + 1, ArrowLeft: at - 1, Home: 0, End: buttons.length - 1 }[e.key];
		if (at < 0 || to === undefined) return;
		e.preventDefault();
		tabStop = (to + buttons.length) % buttons.length;
		buttons[tabStop].focus();
	}
	/** Keep the caret (and the keyboard of a phone) where it is while a button is pressed. */
	const keep = (e: Event) => e.preventDefault();

	// ---- Completion: @name and the "/" menu --------------------------------------------------

	let suggest = $state<{ kind: 'people' | 'insert' | 'links'; from: number; query: string } | null>(
		null
	);
	const search = linkSearch(() => links);
	$effect(() => search.search(suggest?.kind === 'links' ? suggest.query : null));
	let active = $state(0);
	let popup = $state<HTMLUListElement>();
	/** Escape closes the list for this @ or / until another one is typed. */
	let dismissedAt: number | null = null;

	const people_ = $derived.by(() => {
		if (suggest?.kind !== 'people') return [];
		const found = matchPeople(all, suggest.query);
		// The whole name is there: nothing to complete, Enter is Enter again.
		return found.length === 1 && found[0].name.toLowerCase() === suggest.query.toLowerCase()
			? []
			: found;
	});
	const options = $derived.by(() => {
		if (suggest?.kind !== 'insert') return [];
		const q = suggest.query.toLowerCase();
		return inserts.filter(
			(i) => i.label.toLowerCase().includes(q) || i.words.split(' ').some((w) => w.startsWith(q))
		);
	});
	const count = $derived(
		suggest?.kind === 'people'
			? people_.length
			: suggest?.kind === 'links'
				? search.items.length
				: options.length
	);

	function lookAround(v: EditorView) {
		const { $from: from_, empty } = v.state.selection;
		let next: typeof suggest = null;
		if (empty && v.hasFocus() && from_.parent.isTextblock && from_.parent.type !== n.code_block) {
			const before = from_.parent.textBetween(0, from_.parentOffset, undefined, '\ufffc');
			const coded = !!m.code.isInSet(from_.marks());
			const person = all.length && !coded ? mentionQuery(before, before.length) : null;
			const slash =
				from_.parent.type === n.paragraph && !coded && !ed.inTable(v.state)
					? /(?:^|[\s\ufffc])\/([\p{L}\p{N}]{0,20})$/u.exec(before)
					: null;
			if (person)
				next = { kind: 'people', from: from_.pos - person.query.length - 1, query: person.query };
			else if (slash)
				next = { kind: 'insert', from: from_.pos - slash[1].length - 1, query: slash[1] };
			else {
				const page = links && !coded ? linkQuery(before, before.length) : null;
				if (page)
					next = { kind: 'links', from: from_.pos - page.query.length - 2, query: page.query };
			}
		}
		if (!next || next.from !== dismissedAt) dismissedAt = null;
		if (next && dismissedAt !== null) next = null;
		if (next?.query !== suggest?.query || next?.kind !== suggest?.kind) active = 0;
		suggest = next;
	}

	function pick(index: number) {
		const v = view;
		if (!v || !suggest) return;
		const { from } = suggest;
		const to = v.state.selection.from;
		if (suggest.kind === 'people') {
			const person = people_[index];
			if (person) v.dispatch(v.state.tr.insertText(`@${person.name} `, from, to));
		} else if (suggest.kind === 'links') {
			const target = search.items[index];
			if (!target) return;
			const href = ed.cleanHref(target.href);
			const text = target.insert ?? target.title;
			const marks = target.insert || !href ? [] : [m.link.create({ href })];
			v.dispatch(
				v.state.tr.replaceWith(from, to, schema.text(text, marks)).removeStoredMark(m.link)
			);
		} else {
			const option = options[index];
			if (!option) return;
			v.dispatch(v.state.tr.delete(from, to));
			if (option.run.length === 0) (option.run as () => void)();
			else (option.run as Command)(v.state, v.dispatch, v);
		}
		suggest = null;
		v.focus();
	}

	function onkey(v: EditorView, e: KeyboardEvent): boolean {
		if (e.isComposing) return false;
		const stop = () => {
			e.preventDefault();
			e.stopPropagation();
			return true;
		};
		if (suggest && count) {
			if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
				active = (active + (e.key === 'ArrowDown' ? 1 : -1) + count) % count;
				return stop();
			}
			if ((e.key === 'Enter' && !e.ctrlKey && !e.metaKey) || (e.key === 'Tab' && !e.shiftKey)) {
				pick(active);
				return stop();
			}
			if (e.key === 'Escape') {
				dismissedAt = suggest.from;
				suggest = null;
				return stop();
			}
		}
		if (e.key === 'Escape' && oncancel) {
			// Stops here, before a dialog around the editor hears it.
			oncancel();
			return stop();
		}
		return false;
	}

	/** A floating panel at a place in the text, in the top layer so that nothing cuts it off. */
	function float(el: HTMLElement, rect: () => DOMRect, placement: 'bottom-start' | 'top-end') {
		const v = view;
		if (!v) return;
		if (topLayer && el.isConnected && !el.matches(':popover-open')) el.showPopover();
		const reference = { contextElement: v.dom, getBoundingClientRect: rect };
		return autoUpdate(reference, el, () => {
			void computePosition(reference, el, {
				strategy: 'fixed',
				placement,
				middleware: [offset(6), flip({ padding: 8 }), shift({ padding: 8 })]
			}).then(({ x, y }) =>
				Object.assign(el.style, { left: `${x}px`, top: `${y}px`, opacity: '1' })
			);
		});
	}
	const rectAt = (pos: number) => () => {
		const v = view!;
		const at = v.coordsAtPos(Math.min(pos, v.state.doc.content.size));
		return new DOMRect(at.left, at.top, 1, at.bottom - at.top);
	};

	$effect(() => {
		if (!suggest || !count || !popup) return;
		return float(popup, rectAt(suggest.from), 'bottom-start');
	});
	$effect(() => {
		void active;
		popup?.querySelector('[data-highlighted]')?.scrollIntoView({ block: 'nearest' });
	});

	// ---- Links -----------------------------------------------------------------------------

	let link = $state<{
		from: number;
		to: number;
		text: string;
		href: string;
		existing: boolean;
		/** The text can be changed here too: it is plain text in one line. */
		plain: boolean;
		invalid: boolean;
	} | null>(null);
	let linkPanel = $state<HTMLFormElement>();

	function openLink() {
		const v = view;
		if (!v || disabled) return;
		const s = v.state;
		const around = ed.linkAround(s);
		const { from, to, $from: from_, $to: to_ } = s.selection;
		if (!around && (!from_.sameParent(to_) || !from_.parent.isTextblock)) return;
		if (from_.parent.type === n.code_block) return;
		const range = around ?? { from, to, href: '' };
		let plain = true;
		s.doc.nodesBetween(range.from, range.to, (node) => {
			if (node.isInline && !node.isText) plain = false;
		});
		link = {
			from: range.from,
			to: range.to,
			text: s.doc.textBetween(range.from, range.to, ' '),
			href: range.href,
			existing: !!around,
			plain,
			invalid: false
		};
	}

	function closeLink(refocus = true) {
		link = null;
		if (refocus) view?.focus();
	}

	function applyLink(e: SubmitEvent) {
		e.preventDefault();
		const v = view;
		if (!v || !link) return;
		const href = ed.cleanHref(link.href);
		if (!href) {
			link.invalid = true;
			return;
		}
		ed.setLink(
			link.from,
			link.to,
			href,
			link.plain ? link.text.trim() : undefined
		)(v.state, v.dispatch);
		closeLink();
	}

	function removeLink() {
		const v = view;
		if (!v || !link) return;
		ed.setLink(link.from, link.to, null)(v.state, v.dispatch);
		closeLink();
	}

	$effect(() => {
		if (!link || !linkPanel) return;
		const panel = linkPanel;
		const stop = float(panel, rectAt(link.from), 'bottom-start');
		const field = panel.querySelector<HTMLInputElement>(
			link.text || !link.plain ? 'input[name=href]' : 'input[name=text]'
		);
		setTimeout(() => field?.focus(), 0);
		const outside = (e: PointerEvent) => {
			if (!panel.contains(e.target as Node)) closeLink(false);
		};
		document.addEventListener('pointerdown', outside, true);
		return () => {
			stop?.();
			document.removeEventListener('pointerdown', outside, true);
		};
	});

	// ---- Tables ----------------------------------------------------------------------------

	let tableBar = $state<HTMLDivElement>();
	const inTable = $derived(!!shown?.table && focused && !disabled);

	$effect(() => {
		void rev;
		const v = view;
		if (!inTable || !tableBar || !v) return;
		const at = v.domAtPos(v.state.selection.from).node;
		const el = (at instanceof Element ? at : at.parentElement)?.closest('.md-table');
		if (!el) return;
		return float(tableBar, () => el.getBoundingClientRect(), 'top-end');
	});

	const tableTools = $derived<Tool[]>([
		{
			id: 'row',
			icon: BetweenHorizontalEnd,
			label: t('table.addRow'),
			run: () => run(ed.table.addRow)
		},
		{
			id: 'column',
			icon: BetweenVerticalEnd,
			label: t('table.addColumn'),
			run: () => run(ed.table.addColumn)
		},
		{
			id: 'left',
			icon: TextAlignStart,
			label: t('table.alignLeft'),
			active: !shown?.align || shown.align === 'left',
			run: () => run(ed.table.align(null)),
			gap: true
		},
		{
			id: 'center',
			icon: TextAlignCenter,
			label: t('table.alignCenter'),
			active: shown?.align === 'center',
			run: () => run(ed.table.align('center'))
		},
		{
			id: 'right',
			icon: TextAlignEnd,
			label: t('table.alignRight'),
			active: shown?.align === 'right',
			run: () => run(ed.table.align('right'))
		},
		{
			id: 'delrow',
			icon: TableRowsSplit,
			label: t('table.deleteRow'),
			run: () => run(ed.table.deleteRow),
			gap: true
		},
		{
			id: 'delcolumn',
			icon: TableColumnsSplit,
			label: t('table.deleteColumn'),
			run: () => run(ed.table.deleteColumn)
		},
		{ id: 'remove', icon: Trash2, label: t('table.remove'), run: () => run(ed.table.remove) }
	]);

	// A picture that is clicked is selected as a whole; nothing more to do here.
	void NodeSelection;
</script>

{#snippet button(tool: Tool, index: number, side: 'top' | 'bottom')}
	{#if tool.gap}<span class="mx-1 h-4 w-px shrink-0 bg-line" aria-hidden="true"></span>{/if}
	<IconButton
		icon={tool.icon}
		label={tool.label}
		shortcut={tool.shortcut}
		size="sm"
		tooltipSide={side}
		tabindex={index < 0 || tabStop === index ? 0 : -1}
		disabled={disabled || tool.off}
		aria-pressed={tool.active === undefined ? undefined : tool.active}
		class={tool.active ? '!bg-accent-soft !text-accent-text' : ''}
		onmousedown={keep}
		onclick={tool.run}
	/>
{/snippet}

<div
	role="toolbar"
	tabindex="-1"
	aria-label={t('toolbar.label')}
	aria-controls={id}
	class="z-10 flex [scrollbar-width:none] items-center gap-0.5 overflow-x-auto rounded-t-[inherit] border-b border-line bg-surface px-1.5 py-1 phone:sticky phone:top-[var(--editor-top,0px)] phone:[mask-image:linear-gradient(to_left,transparent,black_2rem)] phone:pr-6"
	onkeydown={ontoolbarkey}
>
	<Menu>
		{#snippet trigger(props)}
			<Button
				{...props}
				size="sm"
				variant="ghost"
				iconRight={ChevronDown}
				{disabled}
				tabindex={tabStop === 0 ? 0 : -1}
				aria-label="{t('style.label')}: {styleName(shown?.block ?? 'paragraph')}"
				class="!justify-between !px-2 !font-medium sm:w-[8.25rem]"
			>
				{styleName(shown?.block ?? 'paragraph')}
			</Button>
		{/snippet}
		{#each styles as style (style.kind)}
			<MenuItem icon={style.icon} onselect={() => runLater(ed.setBlock(style.kind))}>
				<span class={style.class}>{styleName(style.kind)}</span>
			</MenuItem>
		{/each}
	</Menu>
	<span class="mx-1 h-4 w-px shrink-0 bg-line" aria-hidden="true"></span>
	{#each tools as tool, i (tool.id)}
		{@render button(tool, i + 1, 'top')}
	{/each}
	<Menu>
		{#snippet trigger(props)}
			<IconButton
				{...props}
				icon={Plus}
				label={t('toolbar.insert')}
				size="sm"
				tooltipSide="top"
				tabindex={tabStop === tools.length + 1 ? 0 : -1}
				{disabled}
			/>
		{/snippet}
		{#each extras as item (item.id)}
			<MenuItem icon={item.icon} onselect={() => runLater(item.run)}>{item.label}</MenuItem>
		{/each}
		<MenuSeparator />
		<MenuItem icon={CodeXml} shortcut="Mod E" onselect={() => runLater(ed.toggleCode)}>
			{t('toolbar.code')}
		</MenuItem>
	</Menu>
	<span class="mx-1 h-4 w-px shrink-0 bg-line sm:ml-auto" aria-hidden="true"></span>
	{@render button(
		{
			id: 'undo',
			icon: Undo2,
			label: t('toolbar.undo'),
			shortcut: 'Mod Z',
			off: !shown?.undo,
			run: () => run(ed.undo)
		},
		tools.length + 2,
		'top'
	)}
	{@render button(
		{
			id: 'redo',
			icon: Redo2,
			label: t('toolbar.redo'),
			off: !shown?.redo,
			run: () => run(ed.redo)
		},
		tools.length + 3,
		'top'
	)}
</div>

<div
	bind:this={host}
	class="bee-wysiwyg-host overflow-y-auto"
	style="--rows: {rows}; --max-rows: {maxRows}"
	aria-controls={count ? `${id}-suggest` : undefined}
></div>

{#if suggest && count}
	<ul
		bind:this={popup}
		id="{id}-suggest"
		popover={topLayer ? 'manual' : undefined}
		role="listbox"
		aria-label={suggest.kind === 'people'
			? t('editor.people')
			: suggest.kind === 'links'
				? t('toolbar.pageLink')
				: t('toolbar.insert')}
		class="bee-popover fixed inset-auto top-0 left-0 m-0 max-h-72 w-max max-w-[min(20rem,calc(100vw-1rem))] min-w-48 overflow-y-auto p-1"
		style="opacity: 0"
	>
		{#if suggest.kind === 'people'}
			{#each people_ as person, i (person.id)}
				<!-- The keyboard stays in the text, which handles the keys. -->
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<li
					role="option"
					aria-selected={i === active}
					data-highlighted={i === active ? '' : undefined}
					class="bee-menu-item"
					onpointerenter={() => (active = i)}
					onmousedown={keep}
					onclick={() => pick(i)}
				>
					<Avatar user={{ avatar_url: null, ...person }} size="sm" />
					<span class="truncate">{person.name}</span>
				</li>
			{/each}
		{:else if suggest.kind === 'links'}
			{#each search.items as target, i (target.href + target.title)}
				{const Icon = $derived(target.icon ?? FileText)}
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<li
					role="option"
					aria-selected={i === active}
					data-highlighted={i === active ? '' : undefined}
					class="bee-menu-item"
					onpointerenter={() => (active = i)}
					onmousedown={keep}
					onclick={() => pick(i)}
				>
					<Icon size={16} class="shrink-0 text-muted" strokeWidth={1.9} aria-hidden="true" />
					<span class="truncate">{target.title}</span>
					{#if target.hint}
						<span class="ml-auto truncate pl-3 text-xs text-subtle">{target.hint}</span>
					{/if}
				</li>
			{/each}
		{:else}
			{#each options as option, i (option.id)}
				{const Icon = $derived(option.icon)}
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<li
					role="option"
					aria-selected={i === active}
					data-highlighted={i === active ? '' : undefined}
					class="bee-menu-item"
					onpointerenter={() => (active = i)}
					onmousedown={keep}
					onclick={() => pick(i)}
				>
					<Icon size={16} class="shrink-0 text-muted" strokeWidth={1.9} aria-hidden="true" />
					<span class="truncate">{option.label}</span>
				</li>
			{/each}
		{/if}
	</ul>
{/if}

{#if link}
	<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
	<form
		bind:this={linkPanel}
		popover={topLayer ? 'manual' : undefined}
		aria-label={t('link.title')}
		class="bee-popover fixed inset-auto top-0 left-0 m-0 flex w-[min(22rem,calc(100vw-1rem))] flex-col gap-2.5 p-3"
		style="opacity: 0"
		onsubmit={applyLink}
		onkeydown={(e) => {
			if (e.key !== 'Escape') return;
			// Only the panel closes, not a dialog around the editor.
			e.preventDefault();
			e.stopPropagation();
			closeLink();
		}}
	>
		{#if link.plain}
			<Input name="text" label={t('link.text')} bind:value={link.text} size="sm" />
		{/if}
		<Input
			name="href"
			label={t('link.url')}
			bind:value={link.href}
			size="sm"
			placeholder={t('link.placeholder')}
			inputmode="url"
			autocapitalize="off"
			autocomplete="off"
			spellcheck={false}
			error={link.invalid ? t('link.invalid') : null}
			oninput={() => link && (link.invalid = false)}
		/>
		<div class="flex items-center gap-1.5">
			{#if link.existing}
				<IconButton
					icon={LinkOff}
					label={t('link.remove')}
					size="sm"
					tooltipSide="bottom"
					onclick={removeLink}
				/>
				{#if ed.cleanHref(link.href)}
					<IconButton
						icon={ExternalLink}
						label={t('link.open')}
						size="sm"
						tooltipSide="bottom"
						href={ed.cleanHref(link.href) ?? undefined}
						target="_blank"
						rel="noopener noreferrer"
					/>
				{/if}
			{/if}
			<Button type="submit" size="sm" variant="primary" class="ml-auto">{t('link.apply')}</Button>
		</div>
	</form>
{/if}

{#if inTable}
	<div
		bind:this={tableBar}
		popover={topLayer ? 'manual' : undefined}
		role="toolbar"
		aria-label={t('table.label')}
		class="bee-popover fixed inset-auto top-0 left-0 m-0 flex items-center gap-0.5 overflow-visible p-1"
		style="opacity: 0"
	>
		{#each tableTools as tool (tool.id)}
			{@render button(tool, -1, 'top')}
		{/each}
	</div>
{/if}
