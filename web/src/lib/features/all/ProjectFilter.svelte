<script lang="ts">
	/**
	 * The projects on screen, each with its colour, key and name: what the colours in the view mean, and
	 * switches to leave some of them out.
	 */
	import { Button, ProjectMark } from '$lib/components/ui';
	import { allProjects } from '$lib/stores/allProjects.svelte';
	import { projectFilter } from './filter.svelte';
	import { t } from './messages';

	let { class: className = '' }: { class?: string } = $props();
</script>

<div
	role="group"
	aria-label={t('filter.label')}
	class="flex min-w-0 items-center gap-1.5 sm:flex-wrap phone:[scrollbar-width:none] phone:overflow-x-auto lying:[scrollbar-width:none] lying:flex-nowrap lying:overflow-x-auto {className}"
>
	{#each allProjects.list as project (project.id)}
		{const on = $derived(projectFilter.has(project.id))}
		<button
			type="button"
			aria-pressed={on}
			aria-label={t('filter.show', { name: project.name })}
			class="inline-flex h-8 max-w-60 shrink-0 items-center gap-2 rounded-full border py-1 pr-3 pl-1.5 text-[0.8125rem] transition-colors touch:h-10 touch:pr-3.5 touch:pl-2 {on
				? 'border-line-strong bg-surface text-fg shadow-xs hover:bg-hover'
				: 'border-dashed border-line-strong text-muted hover:text-fg'}"
			onclick={() => projectFilter.toggle(project.id)}
		>
			<ProjectMark
				{project}
				as="chip"
				class="!rounded-full {on
					? ''
					: '!bg-transparent !text-subtle ring-1 ring-line-strong ring-inset'}"
			/>
			<span class="truncate {on ? '' : 'line-through decoration-line-strong'}">{project.name}</span>
		</button>
	{/each}
	{#if projectFilter.active}
		<Button variant="ghost" size="sm" class="shrink-0" onclick={projectFilter.showAll}>
			{t('filter.all')}
		</Button>
	{/if}
</div>
