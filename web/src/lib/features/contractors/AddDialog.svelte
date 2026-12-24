<script lang="ts">
	/** Plan a booking from the overview: choose the task, then fill in the same form. */
	import type { Id } from '$lib/api';
	import { projectHref } from '$lib/components/shell';
	import { Button, Dialog, Select, Skeleton, toast } from '$lib/components/ui';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import CommissionForm from './CommissionForm.svelte';
	import { createData, type Draft } from './logic';
	import { titleOf as taskTitle } from '$lib/features/task/title';
	import { t } from './messages';
	import { addAsSubtask } from './moves.svelte';
	import type { ProjectCommissionData } from './store.svelte';

	let { open = $bindable(false), store }: { open?: boolean; store: ProjectCommissionData } =
		$props();

	let taskId = $state<Id | null>(null);
	let taskError = $state<string | null>(null);

	const choices = $derived.by(() => {
		const all = tasks.inProject(store.projectId).filter((x) => x.status_category !== 'done');
		const top = all.filter((x) => !all.some((p) => p.id === x.parent_id));
		return top.flatMap((x) => [x, ...all.filter((s) => s.parent_id === x.id)]);
	});

	$effect(() => {
		if (!open) return;
		taskError = null;
		taskId = null;
		tasks.loadProject(store.projectId).catch((e) => {
			open = false;
			toast.error(e);
		});
	});

	const task = $derived(choices.find((x) => x.id === taskId));
	async function save(draft: Draft, asSubtask: boolean) {
		if (!task) {
			taskError = t('form.taskMissing');
			return false;
		}
		if (asSubtask) await addAsSubtask(store, task, createData(draft));
		else {
			const { ref } = task;
			await store.add(task.id, createData(draft));
			const title = draft.title.trim();
			toast.success(t(title ? 'did.added' : 'did.addedPlain', { title, ref }));
		}
		open = false;
	}
</script>

<Dialog bind:open title={t('list.add')}>
	{#if !tasks.isLoaded(store.projectId)}
		<Skeleton class="h-9 w-full" />
	{:else if choices.length === 0}
		<p class="mb-4 text-sm text-muted">{t('form.noTasks')}</p>
		<Button variant="primary" href={projectHref(currentProject.key ?? '', 'board')}>
			{t('form.toBoard')}
		</Button>
	{:else}
		<div class="flex flex-col gap-3">
			<Select
				bind:value={taskId}
				label={t('form.task')}
				placeholder={t('form.taskPlaceholder')}
				error={taskError}
				onchange={() => (taskError = null)}
				items={choices.map((x) => ({
					value: x.id,
					label: `${taskTitle(x)} (${x.ref})`
				}))}
			/>
			<CommissionForm
				{taskId}
				currency={currentProject.currency}
				splittable={task?.parent_id === null}
				onsave={save}
				oncancel={() => (open = false)}
			/>
		</div>
	{/if}
</Dialog>
