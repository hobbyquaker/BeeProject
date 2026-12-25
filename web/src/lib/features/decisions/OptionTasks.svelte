<script lang="ts">
	/**
	 * The tasks that are only needed if this option is chosen, on the option's card in the task
	 * panel: to open, to take off, and to add (a new one right here, or one there is). Without an
	 * option: those that wait for the decision, whatever is chosen.
	 */
	import { Plus, X } from '@lucide/svelte';
	import {
		api,
		isApiError,
		isRestricted,
		type Decision,
		type DecisionOption,
		type Id,
		type TaskSummary
	} from '$lib/api';
	import { Button, IconButton, Popover, StatusDot, TaskRef } from '$lib/components/ui';
	import TaskPicker from '$lib/features/task/TaskPicker.svelte';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { toast } from '$lib/stores/toasts.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { t } from './messages';
	import { isOver, waitingTasks } from './need';

	interface Props {
		decision: Decision;
		option?: DecisionOption;
		projectId: Id;
		canEdit: boolean;
		/** Something changed: load the decisions again. */
		onchange: () => void;
	}
	let { decision, option, projectId, canEdit, onchange }: Props = $props();

	let open = $state(false);
	let busy = $state(false);
	let error = $state<string | null>(null);
	$effect(() => {
		if (!open) error = null;
	});
	const list = $derived(option ? option.tasks : waitingTasks(decision));
	const linked = $derived(new Set(list.map((x) => x.id)));
	const addLabel = $derived(
		option
			? t('need.addTo', { title: option.title })
			: t('need.addToWhole', { title: decision.question })
	);

	async function add(get: () => Promise<TaskSummary>) {
		if (busy) return;
		busy = true;
		error = null;
		try {
			const task = await get();
			tasks.set(
				await (option
					? api.tasks.addOption(task.id, option.id)
					: api.tasks.addDecision(task.id, decision.id))
			);
			open = false;
			onchange();
		} catch (e) {
			error = isApiError(e, 'dependency_cycle') ? t('need.own') : errorMessage(e);
		}
		busy = false;
	}
	/** Where a new task belongs: beside the one the decision is on, or below it when that one has subtasks. */
	function create(title: string) {
		void add(async () => {
			const holder = tasks.get(decision.task_id) ?? (await api.tasks.get(decision.task_id));
			const parent =
				holder.parent_id ??
				(holder.subtask_count + holder.subtask_not_needed_count > 0 ? holder.id : undefined);
			return api.tasks.create(projectId, { title, parent_id: parent });
		});
	}
	async function remove(id: Id) {
		try {
			tasks.set(
				await (option
					? api.tasks.removeOption(id, option.id)
					: api.tasks.removeDecision(id, decision.id))
			);
			onchange();
		} catch (e) {
			toast.error(e);
		}
	}
</script>

{#if list.length || canEdit}
	<div class="relative mt-auto border-t border-line/70 pt-1.5" data-no-pick>
		{#if list.length}
			<p class="mb-0.5 text-xs text-muted">{t(option ? 'need.only' : 'need.whole')}</p>
			<ul>
				{#each list as link (link.id)}
					<li
						class="group/dep relative flex min-h-7 items-center gap-2 text-[0.8125rem] touch:min-h-10"
					>
						{#if isRestricted(link)}
							<TaskRef ref={link.ref} />
						{:else}
							{const task = $derived(tasks.get(link.id) ?? link)}
							<StatusDot category={task.status_category} size={12} />
							<a
								href={taskPanel.href(task.ref)}
								title={task.title}
								class="min-w-0 flex-1 rounded-xs hover:underline {isOver(task)
									? 'text-muted line-through decoration-line-strong'
									: 'text-fg'}"
							>
								<TaskTitle {task} parentClass="text-muted" />
							</a>
							{#if canEdit}
								<IconButton
									icon={X}
									size="sm"
									label={t('need.remove', { title: task.title })}
									class="-my-1 -mr-1.5 opacity-0 group-hover/dep:opacity-100 focus-visible:opacity-100 touch:opacity-100"
									onclick={() => void remove(task.id)}
								/>
							{/if}
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
		{#if canEdit}
			<Popover bind:open align="start" label={addLabel}>
				{#snippet trigger(props)}
					<Button
						{...props}
						size="sm"
						variant="ghost"
						icon={Plus}
						class="-ml-2"
						aria-label={addLabel}
					>
						{t(option ? 'need.add' : 'need.addWhole')}
					</Button>
				{/snippet}
				<TaskPicker
					label={addLabel}
					filter={(x) => !linked.has(x.id) && (!option || x.id !== decision.task_id)}
					preferNew
					{error}
					{busy}
					oncreate={create}
					onpick={(x) => void add(() => Promise.resolve(x))}
				/>
			</Popover>
		{/if}
	</div>
{/if}
