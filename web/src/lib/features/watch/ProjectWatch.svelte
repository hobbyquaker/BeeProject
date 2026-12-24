<script lang="ts">
	/** The eye next to the project's name: watch every task of it. Says first what that means. */
	import { Eye } from '@lucide/svelte';
	import type { Project } from '$lib/api';
	import { IconButton, Popover, Switch } from '$lib/components/ui';
	import { t } from './messages';
	import { watchProject } from './projects';

	let { project }: { project: Project } = $props();
</script>

<Popover label={t('project.watch')} class="w-80 !p-4">
	{#snippet trigger(props)}
		<IconButton
			{...props}
			icon={Eye}
			size="sm"
			label={t(project.watching ? 'project.watching' : 'project.watch')}
			class={project.watching ? 'text-accent-text!' : ''}
		/>
	{/snippet}
	<Switch
		checked={project.watching}
		label={t('project.switch')}
		description={t('project.hint')}
		onchange={(on) => void watchProject(project, on)}
	/>
</Popover>
