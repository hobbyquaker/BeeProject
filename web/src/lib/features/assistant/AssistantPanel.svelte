<script lang="ts" module>
	/** The last wish to write that was granted. */
	let granted = 0;
</script>

<script lang="ts">
	/**
	 * The assistant beside the page: a conversation with the model an admin has set up. What it says
	 * comes in as it is written, every step it takes is one quiet line, every change a card. `full`:
	 * over the whole screen; `area`: a tab of the phone layout. All state is in `chat`.
	 */
	import {
		ChevronDown,
		Ellipsis,
		Globe,
		Paperclip,
		Pencil,
		SquarePen,
		Trash2
	} from '@lucide/svelte';
	import { onMount, tick, untrack } from 'svelte';
	import { page } from '$app/state';
	import { SidePanel } from '$lib/components/shell';
	import {
		confirm,
		Dialog,
		ErrorState,
		FormActions,
		IconButton,
		Input,
		Menu,
		MenuItem,
		Popover,
		Skeleton,
		toast
	} from '$lib/components/ui';
	import { onWake } from '$lib/features/mobile/device.svelte';
	import { assistant } from './assistant.svelte';
	import { chat } from './chat.svelte';
	import ChatList from './ChatList.svelte';
	import Composer from './Composer.svelte';
	import EmptyChat from './EmptyChat.svelte';
	import { files } from './files.svelte';
	import { failure } from './logic';
	import Messages from './Messages.svelte';
	import { t } from './messages';

	let { full = false, area = false }: { full?: boolean; area?: boolean } = $props();

	const title = $derived(chat.current?.title || firstQuestion() || t('chats.untitled'));
	function firstQuestion(): string {
		const first = chat.shown.items.find((i) => i.kind === 'user');
		if (first?.kind !== 'user') return '';
		return (first.text || first.files.map((f) => f.filename).join(', ')).slice(0, 80);
	}

	onMount(() => {
		void chat.start().then(() => chat.refresh());
		return onWake((away) => {
			if (away > 5000) void chat.refresh();
		});
	});

	// ── the newest line stays in view, unless somebody has scrolled up to read ──
	let body = $state<HTMLElement>();
	let content = $state<HTMLElement>();
	let atEnd = true;
	/** An empty conversation is read from its top. */
	const toEnd = () => body && (body.scrollTop = chat.shown.items.length ? body.scrollHeight : 0);
	function onscroll() {
		if (body) atEnd = body.scrollHeight - body.scrollTop - body.clientHeight < 48;
	}
	$effect(() => {
		if (!content || !body) return;
		const watch = new ResizeObserver(() => atEnd && toEnd());
		watch.observe(content);
		watch.observe(body);
		return () => watch.disconnect();
	});
	// One's own message is always worth seeing; so is the end of a conversation just opened.
	const asked = $derived(chat.shown.items.filter((i) => i.kind === 'user').length);
	$effect(() => {
		void asked;
		void chat.current?.id;
		atEnd = true;
		void tick().then(toEnd);
	});

	let composer = $state<Composer>();
	$effect(() => {
		const wish = assistant.focus;
		// Coming by the tab one may only want to read: the keyboard would take half of it, and the tabs.
		if (area && wish === granted) return;
		granted = wish;
		untrack(() => void tick().then(() => composer?.focus()));
	});

	function begin() {
		chat.fresh();
		composer?.focus();
	}

	// ── rename and delete ──
	let renaming = $state(false);
	let name = $state('');
	let busy = $state(false);
	async function rename(e: SubmitEvent) {
		e.preventDefault();
		if (!chat.current || !name.trim()) return;
		busy = true;
		try {
			await chat.rename(chat.current.id, name.trim());
			renaming = false;
		} catch (err) {
			toast.error(failure(err));
		} finally {
			busy = false;
		}
	}
	async function remove() {
		const id = chat.current?.id;
		if (!id) return;
		const ok = await confirm({
			title: t('chats.deleteTitle'),
			body: t('chats.deleteBody'),
			danger: true,
			confirmLabel: t('chats.delete')
		});
		if (!ok) return;
		try {
			await chat.remove(id);
		} catch (err) {
			toast.error(failure(err));
		}
	}

	/** Over the whole screen the panel covers what a link in an answer leads to. */
	function onclick(e: MouseEvent) {
		if (!full || e.metaKey || e.ctrlKey) return;
		const link = (e.target as Element).closest('a');
		if (link && !link.target && link.origin === location.origin && !link.hash) assistant.hide();
	}

	// ── files dropped anywhere on the panel ──
	let dropping = $state(false);
	function drops(el: HTMLElement) {
		const ctl = new AbortController();
		/** Entering a child comes before leaving its parent. */
		let depth = 0;
		const on = (
			type: 'dragenter' | 'dragover' | 'dragleave' | 'drop',
			run: (e: DragEvent) => void
		) =>
			el.addEventListener(
				type,
				(e) => files.possible && e.dataTransfer?.types.includes('Files') && run(e),
				{ signal: ctl.signal }
			);
		on('dragenter', () => (dropping = ++depth > 0));
		on('dragleave', () => (dropping = --depth > 0));
		on('dragover', (e) => {
			e.preventDefault();
			e.dataTransfer!.dropEffect = 'copy';
		});
		on('drop', (e) => {
			e.preventDefault();
			depth = 0;
			dropping = false;
			files.add([...e.dataTransfer!.files]);
			composer?.focus();
		});
		return () => ctl.abort();
	}
	const failed = $derived(chat.error !== null && !chat.current && chat.list.length === 0);
</script>

<SidePanel
	label={t('title')}
	resizeLabel={t('panel.resize')}
	{full}
	{area}
	onback={area && page.state.assistant === 'button' ? () => assistant.hide() : undefined}
	bind:width={assistant.width}
	onclose={() => assistant.hide()}
	attach={drops}
>
	{#snippet head()}
		<ChatList align="start">
			{#snippet trigger(props)}
				<button
					{...props}
					type="button"
					class="flex h-9 min-w-0 items-center gap-1.5 rounded-md px-2 text-left hover:bg-hover data-[state=open]:bg-hover touch:h-11"
				>
					<span class="truncate text-sm font-semibold text-fg">{title}</span>
					<ChevronDown size={15} class="shrink-0 text-subtle" aria-hidden="true" />
					<span class="sr-only">{t('chats.all')}</span>
				</button>
			{/snippet}
		</ChatList>
		<span class="flex-1"></span>
		{#if chat.current?.web}
			{const searches = $derived(chat.current.searches)}
			<Popover align="end" label={t('web.title')} class="w-72 p-3.5">
				{#snippet trigger(props)}
					<IconButton {...props} icon={Globe} label={t('web.mark')} class="!text-info-text" />
				{/snippet}
				<h3 class="text-sm font-semibold text-fg">{t('web.title')}</h3>
				<p class="mt-1 text-[0.8125rem] leading-5 text-pretty text-muted">{t('web.text')}</p>
				{#if searches}
					<p class="mt-2 text-xs text-subtle">{t('web.searches', { count: searches })}</p>
				{/if}
			</Popover>
		{/if}
		<IconButton
			icon={SquarePen}
			label={t('chats.new')}
			disabled={!chat.current && !chat.shown.items.length}
			onclick={begin}
		/>
		<Menu align="end">
			{#snippet trigger(props)}
				<IconButton
					{...props}
					icon={Ellipsis}
					label={t('chats.more')}
					tooltip={false}
					disabled={!chat.current}
				/>
			{/snippet}
			<MenuItem
				icon={Pencil}
				onselect={() => {
					name = title;
					renaming = true;
				}}
			>
				{t('chats.rename')}
			</MenuItem>
			<MenuItem icon={Trash2} danger onselect={() => void remove()}>
				{t('chats.deleteThis')}
			</MenuItem>
		</Menu>
	{/snippet}

	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div
		bind:this={body}
		class="min-h-0 flex-1 overflow-y-auto overscroll-contain"
		{onscroll}
		{onclick}
	>
		<div bind:this={content} class="flex min-h-full flex-col px-4 py-4">
			{#if chat.loading && !chat.shown.items.length}
				<div class="flex flex-col gap-3" aria-busy="true">
					<Skeleton class="ml-auto h-9 w-2/3 rounded-2xl" />
					<Skeleton class="h-4 w-full" />
					<Skeleton class="h-4 w-4/5" />
				</div>
			{:else if failed}
				<ErrorState
					error={new Error(chat.error ?? '')}
					size="sm"
					onretry={() => void chat.start()}
				/>
			{:else if !chat.shown.items.length}
				<EmptyChat
					onpick={(text) => {
						chat.text = text;
						composer?.focus();
					}}
				/>
			{:else}
				<Messages />
			{/if}
		</div>
	</div>

	{#if dropping}
		<div
			class="pointer-events-none absolute inset-2 z-20 flex animate-fade-in items-center justify-center rounded-xl border-2 border-dashed border-accent bg-surface/85"
		>
			<p class="flex items-center gap-2 text-sm font-semibold text-accent-text">
				<Paperclip size={18} aria-hidden="true" />
				{t('attach.drop')}
			</p>
		</div>
	{/if}

	{#snippet footer()}
		<Composer bind:this={composer} />
	{/snippet}
</SidePanel>

<Dialog bind:open={renaming} title={t('chats.rename')} size="sm">
	<form class="flex flex-col gap-4" onsubmit={rename}>
		<Input label={t('chats.renameLabel')} bind:value={name} maxlength={120} autocomplete="off" />
		<FormActions
			submit={t('chats.rename')}
			{busy}
			disabled={!name.trim()}
			oncancel={() => (renaming = false)}
		/>
	</form>
</Dialog>
