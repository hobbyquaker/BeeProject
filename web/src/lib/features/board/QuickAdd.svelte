<script lang="ts">
	/**
	 * The quick-add below the head of a column: type a title, Enter creates the task at the top,
	 * and the field stays open for the next one. From a card's menu it writes subtasks of a task.
	 */
	import { CornerDownLeft, Plus } from '@lucide/svelte';
	import { tick } from 'svelte';
	import type { Status } from '$lib/api';
	import { Button, Input, Kbd, ProjectMark, Select } from '$lib/components/ui';
	import { getBoard } from './context';
	import { m } from './messages';

	let { status }: { status: Status } = $props();

	const board = getBoard();
	const open = $derived(board.addingIn === status.id);
	const parent = $derived(open ? board.addingTo : null);
	let title = $state('');
	let input = $state<HTMLInputElement | null>(null);
	let opener = $state<HTMLElement | null>(null);

	$effect(() => {
		if (open && input) input.focus({ preventScroll: false });
	});

	async function submit() {
		const text = title.trim();
		if (!text) return;
		title = '';
		const ok = await board.create(status.id, text);
		// Give the words back if it did not work, unless something new was typed meanwhile.
		if (!ok && !title) title = text;
	}

	let box = $state<HTMLElement>();
	/** Nothing written and the focus is somewhere else: neither in here nor in the list of projects. */
	function left() {
		requestAnimationFrame(() => {
			const now = document.activeElement;
			if (title.trim() || !box || box.contains(now) || now?.closest('[role=listbox]')) return;
			void close(false);
		});
	}

	async function close(refocus: boolean) {
		if (board.addingIn === status.id) board.addingIn = null;
		if (refocus) {
			await tick();
			opener?.focus();
		}
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'Enter' && !e.isComposing) {
			e.preventDefault();
			void submit();
		} else if (e.key === 'Escape') {
			e.preventDefault();
			e.stopPropagation();
			title = '';
			void close(true);
		}
	}
</script>

<div class="shrink-0 px-2 pb-1.5" data-no-drag bind:this={box} onfocusout={() => open && left()}>
	{#if open}
		{#if parent}
			<p class="mb-1.5 line-clamp-2 px-1 text-xs text-muted">
				{m('board.add.subtaskOf', { title: parent.title })}
			</p>
		{/if}
		{#if board.all && !parent}
			<Select
				value={board.addProject}
				items={board.addProjects.map((p) => ({ value: p.id, label: p.name }))}
				aria-label={m('board.add.project')}
				class="mb-1.5"
				onchange={(id) => {
					board.addProject = id;
					// The list gives the focus back to its button first.
					setTimeout(() => input?.focus());
				}}
			>
				{#snippet item(it)}
					{const p = $derived(board.addProjects.find((x) => x.id === it.value))}
					{#if p}<ProjectMark project={p} as="chip" />{/if}
					<span class="truncate">{it.label}</span>
				{/snippet}
			</Select>
		{/if}
		<Input
			bind:value={title}
			bind:ref={input}
			aria-label={parent
				? m('board.add.subtaskOf', { title: parent.title })
				: m('board.add.in', { status: status.name })}
			placeholder={m('board.add.placeholder')}
			autocomplete="off"
			enterkeyhint="done"
			maxlength={300}
			{onkeydown}
		>
			{#snippet trailing()}
				<button
					type="button"
					tabindex="-1"
					aria-label={m(parent ? 'board.add.submitSubtask' : 'board.add.submit')}
					class="flex size-6 items-center justify-center rounded text-subtle hover:bg-hover hover:text-fg touch:size-8 {title.trim()
						? ''
						: 'invisible'}"
					onpointerdown={(e) => e.preventDefault()}
					onclick={submit}
				>
					<CornerDownLeft size={14} aria-hidden="true" />
				</button>
			{/snippet}
		</Input>
		<p class="mt-1.5 flex items-center gap-1 px-1 text-[0.6875rem] text-subtle touch:hidden">
			<Kbd keys="Enter" />
			{m('board.add.hint', { esc: 'Esc' })}
		</p>
	{:else}
		<Button
			bind:ref={opener}
			variant="ghost"
			size="sm"
			icon={Plus}
			block
			class="!justify-start text-subtle"
			aria-label={m('board.add.in', { status: status.name })}
			onclick={() => (board.addingIn = status.id)}
		>
			{m('board.add')}
		</Button>
	{/if}
</div>
