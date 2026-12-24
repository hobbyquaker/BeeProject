<script lang="ts">
	/** Every project with a switch: watch all of it. */
	import { Card, ProjectTile, Switch } from '$lib/components/ui';
	import SettingsSection from '$lib/features/projects/settings/SettingsSection.svelte';
	import { watchProject } from '$lib/features/watch';
	import { projects } from '$lib/stores/projects.svelte';
	import { t } from './messages';
</script>

{#if projects.loaded}
	<SettingsSection title={t('projects.title')} description={t('projects.hint')}>
		<Card padding="none">
			<ul class="divide-y divide-line">
				{#each projects.list as project (project.id)}
					<li class="flex min-h-14 items-center gap-3 px-4 py-2 sm:px-5">
						<ProjectTile {project} size="sm" />
						<span class="min-w-0 flex-1 truncate text-sm text-fg">{project.name}</span>
						<Switch
							checked={project.watching}
							aria-label={project.name}
							onchange={(on) => void watchProject(project, on)}
						/>
					</li>
				{:else}
					<li class="px-4 py-4 text-sm text-muted sm:px-5">{t('projects.none')}</li>
				{/each}
			</ul>
		</Card>
	</SettingsSection>
{/if}
