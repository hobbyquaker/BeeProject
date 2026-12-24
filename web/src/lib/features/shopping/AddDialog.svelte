<script lang="ts">
	/** Add something to buy from the overview: choose the task, then fill in the same form. */
	import type { Id } from '$lib/api';
	import { projectHref } from '$lib/components/shell';
	import { Button, Dialog, Select, Skeleton, toast } from '$lib/components/ui';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { titleOf } from '$lib/features/task/title';
	import { tasks } from '$lib/stores/tasks.svelte';
	import ItemForm from './ItemForm.svelte';
	import { createData, type Draft } from './logic';
	import { t } from './messages';
	import type { ProjectShopping } from './store.svelte';

	let { open = $bindable(false), shop }: { open?: boolean; shop: ProjectShopping } = $props();

	let taskId = $state<Id | null>(null);
	let taskError = $state<string | null>(null);

	const choices = $derived.by(() => {
		const all = tasks.inProject(shop.projectId).filter((x) => x.status_category !== 'done');
		const top = all.filter((x) => !all.some((p) => p.id === x.parent_id));
		return top.flatMap((x) => [x, ...all.filter((s) => s.parent_id === x.id)]);
	});

	$effect(() => {
		if (!open) return;
		taskError = null;
		tasks.loadProject(shop.projectId).catch((e) => {
			open = false;
			toast.error(e);
		});
	});

	async function save(draft: Draft) {
		const task = choices.find((x) => x.id === taskId);
		if (!task) {
			taskError = t('form.taskMissing');
			return false;
		}
		await shop.add(task.id, createData(draft));
		toast.success(t('form.added', { name: draft.name.trim(), ref: task.ref }));
	}
</script>

<Dialog bind:open title={t('form.add')}>
	{#if !tasks.isLoaded(shop.projectId)}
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
					label: `${titleOf(x)} (${x.ref})`
				}))}
			/>
			<ItemForm currency={currentProject.currency} onsave={save} oncancel={() => (open = false)} />
		</div>
	{/if}
</Dialog>
