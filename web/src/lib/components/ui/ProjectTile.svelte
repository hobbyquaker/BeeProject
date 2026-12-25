<script lang="ts">
	/** A project's little square: its key on the project's colour. */
	import type { Project } from '$lib/api';
	import { projectColor } from '$lib/utils/projectColor';

	interface Props {
		project: Pick<Project, 'id' | 'key' | 'color'>;
		size?: 'sm' | 'md' | 'lg';
		class?: string;
	}
	let { project, size = 'md', class: className = '' }: Props = $props();

	const sizes = {
		sm: 'size-6 rounded-md text-[0.5625rem]',
		md: 'size-8 rounded-lg text-[0.625rem]',
		lg: 'size-11 rounded-xl text-xs'
	};
	// Long keys only show their first letters; the full key is next to the name anyway.
	const text = $derived(project.key.length > 3 ? project.key.slice(0, 2) : project.key);
</script>

<span
	class="inline-flex shrink-0 items-center justify-center bg-project-fill font-bold tracking-tight text-project-ink select-none {sizes[
		size
	]} {className}"
	data-project-color={projectColor(project)}
	aria-hidden="true"
>
	{text}
</span>
