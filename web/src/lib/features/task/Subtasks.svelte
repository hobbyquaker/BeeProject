<script lang="ts">
	/** The subtasks: tick them off, change their status, add more in one go, put them in order. */
	import { GitFork, GripVertical, Plus } from '@lucide/svelte';
	import { tick } from 'svelte';
	import { flip } from 'svelte/animate';
	import { api, type Id, type Task } from '$lib/api';
	import { Button, ProgressBar, StatusDot } from '$lib/components/ui';
	import { graphHref } from '$lib/features/graph/links';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { t } from './messages';
	import { usePanel } from './panel.svelte';
	import Section from './Section.svelte';
	import { positionAt, Sortable } from './sortable.svelte';
	import { pastedLines } from './paste';
	import StatusChip from './StatusChip.svelte';
	import StatusTick from './StatusTick.svelte';
	import TaskRow from './TaskRow.svelte';

	let { task }: { task: Task } = $props();
	const panel = usePanel();
	const subtasks = $derived(panel.detail.subtasks);
	const done = $derived(subtasks.filter((s) => s.status_category === 'done').length);
	const progress = $derived(t('subtasks.progress', { done, count: subtasks.length }));

	let announcement = $state('');
	let title = $state('');
	/** Typed and sent, but not answered yet. */
	let adding = $state.raw<{ key: number; title: string }[]>([]);
	let next = 0;

	const sortable = new Sortable(
		() => subtasks.map((s) => s.id),
		(order, id) => {
			const at = order.indexOf(id);
			const items = order.map((x) => tasks.get(x)!);
			const undo = tasks.patch(id, { position: positionAt(items, at) });
			void panel.detail.change(
				() =>
					api.tasks
						.move(id, { before_task_id: order[at + 1] ?? null })
						.then((moved) => tasks.set(moved)),
				{ undo }
			);
		}
	);
	const shown = $derived(sortable.sort(subtasks));

	function add(lines: string[]) {
		const { id, project_id } = task;
		for (const line of lines) {
			const entry = { key: next++, title: line };
			adding = [...adding, entry];
			void panel.detail
				.change(() => api.tasks.create(project_id, { title: line, parent_id: id }))
				.then((created) => {
					if (created) tasks.set(created);
					// Not saved: give the text back rather than losing it.
					else if (!title) title = line;
					adding = adding.filter((x) => x !== entry);
				});
		}
	}
	function submit() {
		const text = title.trim();
		if (!text) return;
		title = '';
		add([text]);
	}
	function onpaste(e: ClipboardEvent) {
		const lines = pastedLines(e.clipboardData?.getData('text/plain') ?? '');
		if (lines.length < 2 || title.trim()) return;
		e.preventDefault();
		add(lines);
	}
	function onkeydown(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'Enter') {
			e.preventDefault();
			submit();
		} else if (e.key === 'Escape' && title) {
			e.preventDefault();
			e.stopPropagation();
			title = '';
		}
	}
	async function moveByKey(e: KeyboardEvent, id: Id, name: string) {
		const handle = e.currentTarget as HTMLElement;
		const to = sortable.key(e, id);
		if (to === null) return;
		await tick();
		handle.focus(); // the row moved in the document, which drops the focus
		announcement = t('subtasks.moved', { title: name, position: to + 1, count: subtasks.length });
	}
</script>

<Section
	id="subtasks"
	title={t('subtasks.title')}
	meta={subtasks.length ? progress : null}
	metaAlways
>
	{#snippet actions()}
		{#if subtasks.length}
			<Button
				size="sm"
				variant="ghost"
				icon={GitFork}
				href={graphHref(task.ref)}
				aria-label={t('subtasks.graph')}
			>
				<span class="sm:hidden">{t('deps.title')}</span>
				<span class="max-sm:hidden">{t('subtasks.graph')}</span>
			</Button>
		{/if}
	{/snippet}
	{#if subtasks.length}
		<ProgressBar value={done} max={subtasks.length} label={progress} class="mb-3" />
	{/if}
	<div class="overflow-hidden rounded-lg border border-line">
		{#if subtasks.length || adding.length}
			<ul bind:this={sortable.list} class="relative divide-y divide-line">
				{#each shown as sub (sub.id)}
					<li
						data-id={sub.id}
						data-subtask={sub.id}
						animate:flip={{ duration: 160 }}
						class="bg-surface {sortable.dragging === sub.id ? 'z-10 bg-raised shadow-md' : ''}"
					>
						<TaskRow task={sub} bare>
							{#snippet before()}
								{#if panel.canEdit && subtasks.length > 1}
									<button
										type="button"
										class="relative z-1 -mr-1.5 -ml-2 flex h-6 w-4 shrink-0 cursor-grab touch-none items-center justify-center rounded-xs text-subtle opacity-0 transition-opacity group-hover/row:opacity-100 before:absolute before:-inset-y-2.5 before:-right-0.5 before:-left-2 focus-visible:opacity-100 active:cursor-grabbing touch:opacity-60"
										aria-label={t('subtasks.move', { title: sub.title })}
										onpointerdown={(e) => sortable.start(e, sub.id)}
										onkeydown={(e) => void moveByKey(e, sub.id, sub.title)}
									>
										<GripVertical size={14} aria-hidden="true" />
									</button>
								{/if}
							{/snippet}
							{#snippet mark()}
								<StatusTick
									task={sub}
									canEdit={panel.canEdit}
									onclick={() => void panel.toggle(sub)}
								/>
							{/snippet}
							{#snippet status()}
								<StatusChip
									task={sub}
									canEdit={panel.canEdit}
									bind:open={
										() => panel.subtaskMenu === sub.id,
										(open) => {
											if (open) panel.subtaskMenu = sub.id;
											else if (panel.subtaskMenu === sub.id) panel.subtaskMenu = null;
										}
									}
									onchange={(status) => void panel.setStatus(sub, status)}
								/>
							{/snippet}
						</TaskRow>
					</li>
				{/each}
			</ul>
			{#each adding as entry (entry.key)}
				<div
					class="flex min-h-9 items-center gap-2.5 border-t border-line px-3 text-sm text-muted opacity-60 touch:min-h-12"
				>
					<StatusDot
						category={task.status_category === 'done' ? 'ready' : task.status_category}
						size={17}
						label=""
					/>
					<span class="truncate">{entry.title}</span>
				</div>
			{/each}
		{/if}
		{#if panel.canEdit}
			<label
				class="flex min-h-9 cursor-text items-center gap-2.5 px-3 text-subtle transition-colors focus-within:bg-hover hover:bg-hover touch:min-h-12 {subtasks.length ||
				adding.length
					? 'border-t border-line'
					: ''}"
			>
				<span class="flex size-5 shrink-0 items-center justify-center">
					<Plus size={16} aria-hidden="true" />
				</span>
				<input
					bind:value={title}
					type="text"
					maxlength="500"
					placeholder={t('subtasks.add')}
					aria-label={t('subtasks.add')}
					enterkeyhint="done"
					autocomplete="off"
					class="min-w-0 flex-1 bg-transparent py-1.5 text-sm text-fg outline-none placeholder:text-subtle focus-visible:outline-none touch:text-base"
					{onpaste}
					{onkeydown}
				/>
			</label>
		{/if}
	</div>
	<span class="sr-only" aria-live="polite">{announcement}</span>
</Section>
