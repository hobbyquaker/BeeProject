<script lang="ts">
	/** The bookings of one task in the overview, headed by the task. */
	import { Plus } from '@lucide/svelte';
	import { Avatar, Card, IconButton, PriorityIcon, StatusDot, TaskRef } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import CommissionForm from './CommissionForm.svelte';
	import CommissionRow from './CommissionRow.svelte';
	import { createData, type Group } from './logic';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { t } from './messages';
	import { addAsSubtask } from './moves.svelte';
	import type { CommissionData } from './store.svelte';

	let { group, store }: { group: Group; store: CommissionData } = $props();

	let adding = $state(false);
	const task = $derived(group.task);
	const status = $derived(currentProject.status(task.status_id));
	const canEdit = $derived(currentProject.canEdit);
	const currency = $derived(currentProject.currency);
</script>

<Card padding="none" class="overflow-hidden">
	<header class="flex items-start gap-2.5 px-3.5 pt-3 pb-2.5 sm:px-4">
		<PriorityIcon priority={task.priority} class="mt-0.5" />
		<div class="min-w-0 flex-1">
			<h3 class="leading-5 font-semibold">
				<a href={taskPanel.href(task.ref)} class="group/title text-fg hover:text-accent-text">
					<TaskTitle
						{task}
						parent={group.parent}
						wrap
						parentClass="text-muted group-hover/title:text-accent-text"
					/>
				</a>
			</h3>
			<div class="mt-0.5 flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs text-muted">
				<TaskRef ref={task.ref} done={task.status_category === 'done'} />
				<span class="inline-flex items-center gap-1">
					<StatusDot category={task.status_category} color={status?.color} size={12} />
					{status?.name ?? core(`category.${task.status_category}`)}
				</span>
			</div>
		</div>
		{#if task.assignee}<Avatar user={task.assignee} tooltip />{/if}
		{#if canEdit}
			<IconButton
				icon={Plus}
				size="sm"
				label={t('group.addTo', { ref: task.ref })}
				aria-expanded={adding}
				class="-mt-1 -mr-1.5 touch:-mt-2.5"
				onclick={() => (adding = !adding)}
			/>
		{/if}
	</header>
	<ul class="divide-y divide-line border-t border-line">
		{#each group.commissions as c (c.id)}
			<li><CommissionRow commission={c} {store} {currency} {canEdit} /></li>
		{/each}
	</ul>
	{#if adding}
		<div class="border-t border-line bg-sunken/60 p-3.5 sm:p-4">
			<CommissionForm
				taskId={task.id}
				{currency}
				splittable={task.parent_id === null}
				onsave={async (d, asSubtask) => {
					if (asSubtask) await addAsSubtask(store, task, createData(d));
					else await store.add(task.id, createData(d));
					adding = false;
				}}
				oncancel={() => (adding = false)}
			/>
		</div>
	{/if}
</Card>
