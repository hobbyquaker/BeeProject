<script lang="ts">
	/**
	 * Stands for all projects at once, where a single one has its `ProjectTile`: four small fields in
	 * the colours of the first projects.
	 */
	import type { Project } from '$lib/api';
	import { projectColor } from '$lib/utils/projectColor';

	interface Props {
		projects: readonly Pick<Project, 'id' | 'color'>[];
		size?: 'sm' | 'md' | 'lg';
		class?: string;
	}
	let { projects, size = 'md', class: className = '' }: Props = $props();

	const sizes = {
		sm: 'size-6 rounded-md p-[0.1875rem] gap-0.5',
		md: 'size-8 rounded-lg p-1 gap-0.5',
		lg: 'size-11 rounded-xl p-1.5 gap-1'
	};
</script>

<span
	class="inline-grid shrink-0 grid-cols-2 border border-line bg-surface {sizes[size]} {className}"
	aria-hidden="true"
>
	{#each [0, 1, 2, 3] as i (i)}
		{const project = $derived(projects[i])}
		<span
			class="rounded-[0.1875rem] {project ? 'bg-project' : 'bg-sunken'}"
			data-project-color={project ? projectColor(project) : undefined}
		></span>
	{/each}
</span>
