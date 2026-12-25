<script lang="ts">
	/** The items of one task in the overview, headed by the task. */
	import { isOver } from '$lib/features/decisions/need';
	import NotNeeded from '$lib/features/decisions/NotNeeded.svelte';
	import { ArrowUp, Plus } from '@lucide/svelte';
	import type { ShoppingGroup, ShoppingItem } from '$lib/api';
	import {
		Assignees,
		Badge,
		Card,
		IconButton,
		PriorityIcon,
		StatusDot,
		TaskRef,
		Tooltip
	} from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import AddItem from './AddItem.svelte';
	import ItemRow from './ItemRow.svelte';
	import type { Sum } from './logic';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { t } from './messages';
	import type { ProjectShopping } from './store.svelte';
	import SumLabel from './SumLabel.svelte';

	interface Props {
		group: ShoppingGroup;
		/** The sum to show in the head. */
		total: Sum;
		shop: ProjectShopping;
		onchange: (item: ShoppingItem) => void;
	}
	let { group, total, shop, onchange }: Props = $props();

	let adding = $state(false);
	const task = $derived(group.task);
	const status = $derived(currentProject.status(task.status_id));
	const done = $derived(isOver(task));
</script>

<Card padding="none" class="overflow-hidden">
	<header class="flex items-start gap-2.5 px-3 pt-3 pb-2.5 sm:px-4">
		<PriorityIcon priority={group.effective_priority} class="mt-0.5" />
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
				<TaskRef ref={task.ref} {done} />
				<span class="inline-flex items-center gap-1">
					<StatusDot category={task.status_category} color={status?.color} size={12} />
					{status?.name ?? core(`category.${task.status_category}`)}
				</span>
				{#if task.not_needed}<NotNeeded reason={task.not_needed} />{/if}
				{#if task.blocked}<Badge tone="warning" size="sm">{t('group.blocked')}</Badge>{/if}
				{#if group.effective_priority !== task.priority}
					<Tooltip text={t('group.boosted')}>
						<span class="inline-flex text-accent-text" role="img" aria-label={t('group.boosted')}>
							<ArrowUp size={13} aria-hidden="true" />
						</span>
					</Tooltip>
				{/if}
			</div>
		</div>
		<Assignees users={task.assignees} tooltip />
		<SumLabel {total} currency={currentProject.currency} />
		{#if currentProject.canEdit}
			<IconButton
				icon={Plus}
				size="sm"
				label={t('group.addTo', { ref: task.ref })}
				aria-expanded={adding}
				class="-mt-1 touch:-mt-2.5"
				onclick={() => (adding = !adding)}
			/>
		{/if}
	</header>
	<ul class="divide-y divide-line border-t border-line">
		{#each group.items as item (item.id)}
			<li>
				<ItemRow
					{item}
					{shop}
					{onchange}
					currency={currentProject.currency}
					canEdit={currentProject.canEdit}
				/>
			</li>
		{/each}
	</ul>
	{#if adding}
		<div class="border-t border-line">
			<AddItem taskId={task.id} {shop} currency={currentProject.currency} bind:open={adding} />
		</div>
	{/if}
</Card>
