<script lang="ts" module>
	import type { Component } from 'svelte';

	/**
	 * The WYSIWYG editor and ProseMirror under it: loaded when the first editor opens in simple
	 * mode, so pages without an editor (and people who write Markdown) do not pay for it.
	 */
	// eslint-disable-next-line @typescript-eslint/no-explicit-any
	let rich: Promise<Component<any, any, any>> | undefined;
	const loadRich = () =>
		(rich ??= import('./wysiwyg/Wysiwyg.svelte').then(
			(m) => m.default,
			(e) => {
				rich = undefined; // offline, or a new version was deployed: try again next time
				throw e;
			}
		));
</script>

<script lang="ts">
	/**
	 * A text field for formatted text. Two ways to write, one stored format (markdown):
	 * **simple** shows the text as it will look, with a toolbar like a word processor; **markdown**
	 * is the source with a preview. People pick once (bottom left) and the choice is remembered.
	 * Pictures by drag and drop, paste or picker, `@name` completion, in both.
	 *
	 *   <MarkdownEditor bind:value={text} label="Description" upload={createUploader(projectId, taskId)} />
	 *   <MarkdownEditor bind:value={text} bind:uploading onsubmit={send} oncancel={close}>
	 *     {#snippet actions()}<Button variant="primary" disabled={uploading} onclick={send}>Send</Button>{/snippet}
	 *   </MarkdownEditor>
	 */
	import { ChevronDown, CircleAlert, ImagePlus, X } from '@lucide/svelte';
	import { onDestroy, tick, type Snippet } from 'svelte';
	import {
		Button,
		Field,
		IconButton,
		Menu,
		MenuRadioGroup,
		Skeleton,
		Spinner
	} from '$lib/components/ui';
	import { formatDateTime, t as core } from '$lib/i18n/index.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import Markdown from './Markdown.svelte';
	import type { LinksFn } from './links.svelte';
	import type { Person } from './mentions';
	import { t } from './messages';
	import { editorMode, type EditorMode } from './mode.svelte';
	import SourceEditor from './SourceEditor.svelte';
	import type { UploadFn } from './upload';

	interface Props {
		value: string;
		/** Uploads a file and returns its markdown (`createUploader`). Without it: no pictures. */
		upload?: UploadFn;
		/** Who can be mentioned. Default: the members of the open project. */
		people?: readonly Person[];
		/**
		 * Link completion: typing `[[` (or the toolbar button) lists what this returns for the text
		 * typed so far; choosing one puts in a link to it. Without it there is no such list.
		 */
		links?: LinksFn;
		/** True while files are uploading: disable your save button. Ctrl+Enter waits by itself. */
		uploading?: boolean;
		/** Ctrl/Cmd+Enter. */
		onsubmit?: (value: string) => void;
		/** Escape. Without it, Escape does what it does around the editor (close a dialog). */
		oncancel?: () => void;
		label?: string;
		hint?: string;
		error?: string | null;
		optional?: boolean;
		placeholder?: string;
		/** Lines at the start and at most, before the text scrolls. */
		rows?: number;
		maxRows?: number;
		disabled?: boolean;
		/** Put the caret at the end of the text when it appears. */
		autofocus?: boolean;
		id?: string;
		/** Accessible name when there is no visible label. */
		'aria-label'?: string;
		/** Buttons in the bottom row, on the right. */
		actions?: Snippet;
		class?: string;
	}
	const uid = $props.id();
	let {
		value = $bindable(''),
		upload,
		people,
		links,
		uploading = $bindable(false),
		onsubmit,
		oncancel,
		label,
		hint,
		error,
		optional,
		placeholder,
		rows = 5,
		maxRows = 24,
		disabled = false,
		autofocus = false,
		id = uid,
		'aria-label': ariaLabel,
		actions,
		class: className = ''
	}: Props = $props();

	// ---- The two modes -----------------------------------------------------------------------

	/** What both modes offer to the code around them. */
	interface Mode {
		insertUploads(placeholders: string[], point?: { x: number; y: number }): void | Promise<void>;
		settle(placeholder: string, markdown: string | null): void;
		focus(): void;
	}
	let picker = $state<HTMLInputElement>();
	let source = $state<Mode>();
	let simple = $state<Mode>();
	// eslint-disable-next-line @typescript-eslint/no-explicit-any
	let Rich = $state.raw<Component<any, any, any> | null>(null);
	/** Why this text is edited as markdown although the person prefers simple. */
	let fallback = $state<'unsupported' | 'offline' | null>(null);
	const mode = $derived<EditorMode>(fallback ? 'markdown' : editorMode.current);
	const active = $derived(mode === 'simple' ? (Rich ? simple : undefined) : source);

	$effect(() => {
		if (mode !== 'simple' || Rich) return;
		let alive = true;
		loadRich().then(
			(component) => alive && (Rich = component),
			() => alive && (fallback = 'offline')
		);
		return () => (alive = false);
	});

	let modeMenu = $state(false);

	async function choose(next: EditorMode) {
		modeMenu = false;
		const had = !!document.activeElement && !!frame?.contains(document.activeElement);
		fallback = null;
		editorMode.set(next);
		await tick();
		// The menu gives the focus back to its button first.
		if (had) setTimeout(() => active?.focus(), 80);
	}

	// ---- Files -----------------------------------------------------------------------------

	interface Job {
		file: File;
		name: string;
		placeholder: string;
	}
	interface Failure {
		id: number;
		file: File;
		name: string;
		message: string;
	}
	const PARALLEL = 3;
	let frame = $state<HTMLDivElement>();
	let jobs = $state.raw<Job[]>([]);
	let failures = $state.raw<Failure[]>([]);
	let waiting = $state(false);
	let dragDepth = $state(0);
	let running = 0;
	let failureId = 0;
	const queue: Job[] = [];
	/** Placeholders of uploads that are over, with what came of them. Undo must not bring them back. */
	const results = new Map<string, string | null>();
	let settled = $state.raw<string[]>([]);
	const abort = new AbortController();
	onDestroy(() => {
		abort.abort();
		uploading = false;
	});

	const hasFiles = (e: DragEvent) => !!e.dataTransfer?.types.includes('Files');

	function placeholderFor(name: string): string {
		const text = t('placeholder.uploading', { name: name.replace(/[[\]\\`]/g, '') });
		const taken = (p: string) =>
			value.includes(p) || results.has(p) || jobs.some((j) => j.placeholder === p);
		let placeholder = `![${text}]()`;
		for (let n = 2; taken(placeholder); n++) placeholder = `![${text} (${n})]()`;
		return placeholder;
	}

	/** Pasted screenshots are all called image.png: give them a name that says something. */
	function named(file: File): File {
		if (!/^image\.\w+$/.test(file.name)) return file;
		const date = formatDateTime(new Date()).replace(/:/g, '.');
		const name = t('pasted.name', { date }) + file.name.slice(5);
		return new File([file], name, { type: file.type });
	}

	async function addFiles(files: readonly File[], point?: { x: number; y: number }) {
		if (!upload || disabled || !files.length) return;
		const added: Job[] = [];
		for (const file of files) {
			const job = { file, name: file.name, placeholder: placeholderFor(file.name) };
			added.push(job);
			jobs = [...jobs, job];
		}
		uploading = true;
		const placeholders = added.map((j) => j.placeholder);
		if (active) await active.insertUploads(placeholders, point);
		else value = [value.trimEnd(), ...placeholders].filter(Boolean).join('\n\n') + '\n';
		queue.push(...added);
		work();
	}

	function work() {
		while (running < PARALLEL && queue.length) {
			const job = queue.shift()!;
			running++;
			void transfer(job).finally(() => {
				running--;
				jobs = jobs.filter((j) => j !== job);
				uploading = jobs.length > 0;
				if (!uploading) waiting = false;
				work();
			});
		}
	}

	async function transfer(job: Job) {
		try {
			const markdown = await upload!(job.file, abort.signal);
			if (!abort.signal.aborted) settle(job.placeholder, markdown);
		} catch (e) {
			if (abort.signal.aborted) return;
			settle(job.placeholder, null);
			failures = [
				...failures,
				{ id: ++failureId, file: job.file, name: job.name, message: errorMessage(e) }
			];
		}
	}

	/** Swap the placeholder for the result, in whichever mode is open right now. */
	function settle(placeholder: string, markdown: string | null) {
		results.set(placeholder, markdown);
		settled = [...settled, placeholder];
		if (active) return active.settle(placeholder, markdown);
		// Between two modes: the text itself.
		const from = value.indexOf(placeholder);
		if (from < 0) return;
		let to = from + placeholder.length;
		if (markdown === null && value[to] === '\n') to++;
		value = value.slice(0, from) + (markdown ?? '') + value.slice(to);
	}

	function retry(failure: Failure) {
		dismiss(failure);
		void addFiles([failure.file]);
	}
	function dismiss(failure: Failure) {
		failures = failures.filter((f) => f !== failure);
	}

	function ondrop(e: DragEvent) {
		dragDepth = 0;
		if (!upload || disabled || !hasFiles(e)) return;
		e.preventDefault();
		void addFiles([...e.dataTransfer!.files], { x: e.clientX, y: e.clientY });
	}

	/** A file that misses the field must not replace the page with itself. */
	function guard(e: DragEvent) {
		if (!upload || e.defaultPrevented || !hasFiles(e)) return;
		e.preventDefault();
		if (e.type === 'dragover') e.dataTransfer!.dropEffect = 'none';
	}

	/** Ctrl/Cmd+Enter in either mode. With files on their way it waits for them. */
	function submit(): boolean {
		if (!onsubmit) return false;
		if (jobs.length) waiting = true;
		else onsubmit(value);
		return true;
	}

	const shared = $derived({
		people,
		links,
		id,
		label,
		hint,
		error,
		placeholder,
		rows,
		maxRows,
		disabled,
		autofocus,
		'aria-label': ariaLabel,
		files: !!upload,
		onpick: () => picker?.click(),
		onfiles: (files: File[]) => void addFiles(files.map(named)),
		onsubmit: submit,
		oncancel
	});
</script>

<svelte:window ondragover={guard} ondrop={guard} />

<Field for={id} {label} {hint} {error} {optional} class={className}>
	<!-- svelte-ignore a11y_no_static_element_interactions -->
	<div
		bind:this={frame}
		class="bee-control relative {disabled ? 'opacity-55' : ''}"
		aria-invalid={error ? 'true' : undefined}
		ondragenter={(e) => {
			if (upload && !disabled && hasFiles(e)) dragDepth++;
		}}
		ondragleave={(e) => {
			if (hasFiles(e)) dragDepth = Math.max(0, dragDepth - 1);
		}}
		ondragover={(e) => {
			if (!upload || disabled || !hasFiles(e)) return;
			e.preventDefault();
			e.dataTransfer!.dropEffect = 'copy';
		}}
		{ondrop}
	>
		{#if mode === 'markdown'}
			<SourceEditor bind:this={source} bind:value {...shared} {settled} />
		{:else if Rich}
			<Rich
				bind:this={simple}
				bind:value
				{...shared}
				{results}
				onunsupported={() => (fallback = 'unsupported')}
			/>
		{:else}
			<!-- The editor is on its way (a moment, once): the text is already there to read. -->
			<div class="flex h-[2.3125rem] items-center gap-1.5 border-b border-line px-2 touch:h-12">
				<Skeleton class="h-5 w-20" /><Skeleton class="h-5 w-32" /><Skeleton class="h-5 w-24" />
			</div>
			<div
				class="px-3 py-2.5"
				style="min-height: calc({rows} * 1.65 * 0.9375rem + 1.25rem)"
				aria-busy="true"
			>
				<Markdown source={value} {people} />
			</div>
		{/if}

		{#if fallback}
			<p class="mx-1.5 mb-1 rounded-md bg-info-soft px-2.5 py-1.5 text-[0.8125rem] text-info-text">
				{t(fallback === 'offline' ? 'mode.offline' : 'mode.unsupported')}
			</p>
		{/if}

		{#if failures.length}
			<ul class="flex flex-col gap-1 px-1.5 pb-1.5" role="alert">
				{#each failures as failure (failure.id)}
					<li
						class="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-md bg-danger-soft py-1 pr-1 pl-2.5 text-[0.8125rem] text-danger-text"
					>
						<CircleAlert size={15} class="shrink-0" aria-hidden="true" />
						<span class="min-w-0 flex-1 basis-52 py-0.5 [overflow-wrap:anywhere]">
							<strong class="font-semibold">{t('error.upload', { name: failure.name })}</strong>
							{failure.message}
						</span>
						<Button size="sm" variant="ghost" onclick={() => retry(failure)}>
							{core('common.retry')}
						</Button>
						<IconButton
							size="sm"
							icon={X}
							label={core('common.dismiss')}
							onclick={() => dismiss(failure)}
						/>
					</li>
				{/each}
			</ul>
		{/if}

		<div
			class="flex min-h-9 flex-wrap items-center justify-between gap-x-2 gap-y-1 py-1 pr-3 pl-1 text-xs text-subtle"
		>
			<Menu side="top" bind:open={modeMenu}>
				{#snippet trigger(props)}
					<Button
						{...props}
						size="sm"
						variant="ghost"
						iconRight={ChevronDown}
						{disabled}
						aria-label={t('mode.label', { mode: t(`mode.${mode}`) })}
						class="!h-7 !px-2 !text-xs !font-medium !text-subtle hover:!text-fg touch:!h-9"
					>
						{t(`mode.${mode}`)}
					</Button>
				{/snippet}
				<MenuRadioGroup
					value={mode}
					label={t('mode.heading')}
					onchange={choose}
					options={[
						{ value: 'simple', label: t('mode.simple.long') },
						{ value: 'markdown', label: t('mode.markdown.long') }
					]}
				/>
			</Menu>
			<span class="flex min-w-0 flex-1 items-center gap-2" aria-live="polite">
				{#if waiting}
					<Spinner size={13} label={null} />{t('editor.waiting')}
				{:else if jobs.length}
					<Spinner size={13} label={null} />{t('editor.uploading', { count: jobs.length })}
				{:else if upload}
					<span class="truncate phone:hidden">{t('editor.hint')}</span>
				{/if}
			</span>
			{#if actions}
				<div class="ml-auto flex items-center gap-2">{@render actions()}</div>
			{/if}
		</div>

		{#if dragDepth > 0}
			<div
				class="pointer-events-none absolute inset-0 z-20 flex animate-fade-in items-center justify-center gap-2 rounded-[inherit] border-2 border-dashed border-accent bg-surface/85 text-sm font-medium text-fg"
			>
				<ImagePlus size={20} class="text-accent-text" aria-hidden="true" />
				{t('editor.drop')}
			</div>
		{/if}
	</div>
	{#if upload}
		<input
			bind:this={picker}
			type="file"
			accept="image/*"
			multiple
			hidden
			tabindex="-1"
			aria-hidden="true"
			onchange={(e) => {
				void addFiles([...(e.currentTarget.files ?? [])]);
				e.currentTarget.value = '';
			}}
		/>
	{/if}
</Field>
