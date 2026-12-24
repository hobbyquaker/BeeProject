<script lang="ts">
	/** Deleting a column: its tasks have to go somewhere first. */
	import { api, isApiError, type Status } from '$lib/api';
	import { Dialog, FormActions, Select, StatusDot, toast } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { defaultMoveTarget } from '../logic';
	import { t } from '../messages';

	interface Props {
		open: boolean;
		status: Status;
		statuses: readonly Status[];
		/** Tasks and subtasks in the column. */
		count: number;
	}
	let { open = $bindable(), status, statuses, count }: Props = $props();

	let chosen = $state<number | null>(null);
	let busy = $state(false);
	/** The server knows of tasks that `count` misses (just created, or the list failed to load). */
	let refused = $state(false);
	const needsTarget = $derived(count > 0 || refused);

	const targets = $derived(statuses.filter((s) => s.id !== status.id));
	const moveTo = $derived(
		targets.some((s) => s.id === chosen) ? chosen : defaultMoveTarget(statuses, status.id)
	);
	const toDone = $derived(
		status.category !== 'done' && targets.find((s) => s.id === moveTo)?.category === 'done'
	);

	$effect(() => {
		if (!open) {
			chosen = null;
			refused = false;
		}
	});

	async function remove() {
		busy = true;
		try {
			await api.statuses.remove(status.id, needsTarget ? (moveTo ?? undefined) : undefined);
			currentProject.patch({ statuses: targets });
			// Its tasks now carry another column.
			void tasks.loadProject(status.project_id, { force: true }).catch(() => {});
			toast.success(t('columns.deleted', { name: status.name }));
			open = false;
		} catch (e) {
			if (isApiError(e, 'validation') && e.fields.move_to && !refused) {
				refused = true;
				void currentProject.refresh();
				void tasks.loadProject(status.project_id, { force: true }).catch(() => {});
			} else toast.error(e);
		} finally {
			busy = false;
		}
	}
</script>

<Dialog
	bind:open
	title={t('columns.deleteTitle', { name: status.name })}
	description={count > 0
		? t('columns.deleteTasks', { count })
		: refused
			? t('columns.deleteSome')
			: t('columns.deleteEmpty')}
	dismissible={!busy}
>
	{#if needsTarget}
		<Select
			label={t('columns.moveTo')}
			items={targets.map((s) => ({ value: s.id, label: s.name }))}
			bind:value={() => moveTo, (v) => (chosen = v)}
			hint={toDone ? t('columns.moveToDone') : undefined}
		>
			{#snippet item(it)}
				{const s = $derived(targets.find((x) => x.id === it.value))}
				{#if s}<StatusDot category={s.category} color={s.color} size={15} />{/if}
				<span class="truncate">{it.label}</span>
			{/snippet}
		</Select>
	{/if}
	{#snippet footer()}
		<FormActions
			submit={core('common.delete')}
			danger
			{busy}
			autofocus={!needsTarget}
			onsubmit={() => void remove()}
			oncancel={() => (open = false)}
		/>
	{/snippet}
</Dialog>
