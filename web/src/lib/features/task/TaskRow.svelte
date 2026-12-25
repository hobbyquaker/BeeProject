<script lang="ts">
	/** A task inside the panel: a subtask, or one on the other end of a dependency. */
	import { Lock } from '@lucide/svelte';
	import type { Snippet } from 'svelte';
	import { isRestricted, type TaskLink } from '$lib/api';
	import { Assignees, PriorityIcon, StatusDot, TaskRef } from '$lib/components/ui';
	import { daysFromToday, formatDay, t as core } from '$lib/i18n/index.svelte';
	import { currentProject, projects } from '$lib/stores/projects.svelte';
	import { isOver } from '$lib/features/decisions/need';
	import NotNeeded from '$lib/features/decisions/NotNeeded.svelte';
	import { usePanel } from './panel.svelte';
	import TaskTitle from './TaskTitle.svelte';

	interface Props {
		task: TaskLink;
		/** Inside the parent's own list: the title without the parent before it. */
		bare?: boolean;
		/** Before the row (a drag handle). */
		before?: Snippet;
		/** Instead of the status mark (a tick). */
		mark?: Snippet;
		/** Before the date and the person (the status in words). */
		status?: Snippet;
		/** After the row (a remove button). */
		after?: Snippet;
	}
	let { task, bare = false, before, mark, status, after }: Props = $props();
	const panel = usePanel();
	const other = $derived(
		!isRestricted(task) && task.project_id !== currentProject.id
			? projects.byId(task.project_id)
			: undefined
	);
</script>

<div
	class="group/row relative flex min-h-9 items-center gap-2.5 px-3 transition-colors hover:bg-hover touch:min-h-12"
>
	{@render before?.()}
	{#if isRestricted(task)}
		<Lock size={14} class="shrink-0 text-subtle" aria-hidden="true" />
		<TaskRef ref={task.ref} />
		<span class="min-w-0 flex-1 truncate text-[0.8125rem] text-muted">
			{core('task.restricted')}
		</span>
	{:else}
		{const done = $derived(isOver(task))}
		{#if mark}
			{@render mark()}
		{:else}
			<StatusDot
				category={task.status_category}
				color={task.project_id === currentProject.id
					? currentProject.status(task.status_id)?.color
					: null}
			/>
		{/if}
		<!-- On a phone the status and the date stand below the title, which needs the width. -->
		<div
			class="flex min-w-0 flex-1 items-center gap-2.5 max-sm:flex-col max-sm:items-start max-sm:gap-0.5 max-sm:py-1.5"
		>
			<!-- The link covers the row; what else can be clicked lies above it. -->
			<a
				href={panel.href(task.ref)}
				class="flex min-w-0 items-center gap-2.5 text-sm outline-none after:absolute after:inset-0 focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:-outline-offset-2 focus-visible:after:outline-ring max-sm:max-w-full max-sm:items-baseline sm:flex-1 sm:py-1.5"
			>
				<TaskRef ref={task.ref} {done} />
				<span
					class="min-w-0 max-sm:line-clamp-2 max-sm:break-words max-sm:hyphens-auto {done
						? 'text-muted line-through decoration-line-strong'
						: 'text-fg'}"
				>
					<TaskTitle {task} {bare} wrap="phone" cap parentClass={done ? '' : 'text-muted'} />
				</span>
				{#if other}
					<span class="shrink-0 text-xs text-subtle max-sm:hidden">{other.name}</span>
				{/if}
			</a>
			{#if status || task.not_needed || (task.due_date && !done)}
				<span class="flex max-w-full shrink-0 items-center gap-2.5">
					{#if task.not_needed}
						<NotNeeded reason={task.not_needed} class="relative z-1" />
					{/if}
					{@render status?.()}
					{#if task.due_date && !done}
						<span
							class="shrink-0 text-xs tabular {daysFromToday(task.due_date) < 0
								? 'text-danger-text'
								: 'text-muted'}"
						>
							{formatDay(task.due_date)}
						</span>
					{/if}
				</span>
			{/if}
		</div>
		<span class="flex shrink-0 items-center gap-2.5 empty:hidden">
			{#if !done}<PriorityIcon priority={task.priority} size={14} />{/if}
			<Assignees users={task.assignees} size="xs" />
		</span>
	{/if}
	{#if after}<span class="absolute right-2 z-1 flex shrink-0 touch:relative touch:right-0">
			{@render after()}
		</span>{/if}
</div>
