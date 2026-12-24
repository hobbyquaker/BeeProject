<script lang="ts">
	/** One result: a task with its status, a project with its tile, or a command with its icon. */
	import { Check } from '@lucide/svelte';
	import { Avatar, Kbd, PriorityIcon, ProjectTile, StatusDot, TaskRef } from '$lib/components/ui';
	import { currentProject } from '$lib/stores/projects.svelte';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { highlight, pieces } from './match';
	import type { PaletteItem } from './sources.svelte';

	interface Props {
		item: PaletteItem;
		id: string;
		active: boolean;
		onpick: (e: MouseEvent) => void;
		onpoint: () => void;
	}
	let { item, id, active, onpick, onpoint }: Props = $props();

	const task = $derived(item.task);
	const ref = $derived(task?.ref ?? item.taskRef);
	const done = $derived(task?.status_category === 'done');
	const Icon = $derived(item.icon);
</script>

{#snippet marked(parts: { text: string; hit: boolean }[])}
	{#each parts as part, i (i)}{#if part.hit}<mark
				class="rounded-[2px] bg-accent-soft font-semibold text-inherit"
			>
				{part.text}
			</mark>{:else}{part.text}{/if}{/each}
{/snippet}

<!-- The keys are handled by the search field, which keeps the focus (aria-activedescendant). -->
<!-- svelte-ignore a11y_click_events_have_key_events -->
<div
	{id}
	role="option"
	tabindex="-1"
	aria-selected={active}
	class="flex min-h-10 cursor-pointer items-center gap-3 rounded-lg px-3 py-1.5 select-none touch:min-h-12 {active
		? 'bg-hover'
		: ''}"
	onclick={onpick}
	onpointermove={() => !active && onpoint()}
>
	<span class="flex w-6 shrink-0 justify-center">
		{#if task}
			<StatusDot
				category={task.status_category}
				color={currentProject.status(task.status_id)?.color}
				size={16}
			/>
		{:else if item.project}
			<ProjectTile project={item.project} size="sm" />
		{:else if Icon}
			<Icon size={17} class={active ? 'text-fg' : 'text-muted'} aria-hidden="true" />
		{/if}
	</span>
	{#if ref}<TaskRef {ref} class="phone:hidden" />{/if}
	<span class="min-w-0 flex-1">
		<span class="block truncate text-sm {done ? 'text-muted' : 'text-fg'}">
			{#if task}
				<TaskTitle {task} parentClass={done ? '' : 'text-muted'}>
					{@render marked(pieces(item.label, item.ranges ?? []))}
					{#snippet parentText(text)}
						{@render marked(pieces(text, highlight(item.query ?? '', text)))}
					{/snippet}
				</TaskTitle>
			{:else}
				{@render marked(pieces(item.label, item.ranges ?? []))}
			{/if}
		</span>
		{#if item.detail?.length}
			<span class="block truncate text-xs text-subtle">{@render marked(item.detail)}</span>
		{/if}
	</span>
	{#if item.hint}
		<span class="max-w-[38%] shrink-0 truncate text-xs text-subtle">{item.hint}</span>
	{/if}
	{#if task}
		{#if task.priority === 'urgent' || task.priority === 'high'}
			<PriorityIcon priority={task.priority} size={14} />
		{/if}
		{#if task.assignee}<Avatar user={task.assignee} size="xs" />{/if}
	{/if}
	{#if item.checked}<Check size={15} class="shrink-0 text-accent-text" aria-hidden="true" />{/if}
	{#if item.shortcut}<Kbd keys={item.shortcut} class="touch:hidden" />{/if}
</div>
