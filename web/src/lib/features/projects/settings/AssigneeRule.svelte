<script lang="ts">
	/** Whether a task can be given to several people. Applies at once, without the form's save bar. */
	import { api, type ProjectDetail } from '$lib/api';
	import { Card, Switch, toast } from '$lib/components/ui';
	import { projects } from '$lib/stores/projects.svelte';
	import { t } from '../messages';

	let { project, onsaved }: { project: ProjectDetail; onsaved?: () => void } = $props();

	let saving = $state(false);
	/** What was just chosen, until the server has answered. */
	let chosen = $state<boolean | null>(null);
	const on = $derived(chosen ?? project.multiple_assignees);

	async function save(multiple_assignees: boolean) {
		chosen = multiple_assignees;
		saving = true;
		try {
			projects.upsert(await api.projects.update(project.id, { multiple_assignees }));
			onsaved?.();
		} catch (e) {
			toast.error(e);
		} finally {
			chosen = null;
			saving = false;
		}
	}
</script>

<Card>
	<Switch
		label={t('rules.multiple')}
		description={t('rules.multipleHint')}
		bind:checked={() => on, (v) => void save(v)}
		disabled={project.role !== 'owner' || saving}
	/>
	<!-- Always there, so that a screen reader hears it when it fills. -->
	<div role="status">
		{#if !on && project.shared_task_count > 0}
			<p class="mt-3 border-t border-line pt-3 text-[0.8125rem] leading-5 text-pretty text-fg">
				{t('rules.multipleKept', { count: project.shared_task_count })}
			</p>
		{/if}
	</div>
</Card>
