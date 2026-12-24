<script lang="ts">
	/** Choose the task a booking belongs to instead. */
	import type { Commission } from '$lib/api';
	import { Dialog } from '$lib/components/ui';
	import TaskPicker from '$lib/features/task/TaskPicker.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { t } from './messages';
	import { moveTo } from './moves.svelte';
	import type { CommissionData } from './store.svelte';

	interface Props {
		open: boolean;
		commission: Commission;
		store: CommissionData;
	}
	let { open = $bindable(), commission: c, store }: Props = $props();
	let busy = $state(false);
</script>

<Dialog bind:open title={t('move.title')} size="sm">
	<TaskPicker
		label={t('move.label')}
		projectId={currentProject.id ?? undefined}
		filter={(x) => x.id !== c.task_id}
		{busy}
		onpick={async (x) => {
			busy = true;
			if (await moveTo(store, c, x)) open = false;
			busy = false;
		}}
	/>
</Dialog>
