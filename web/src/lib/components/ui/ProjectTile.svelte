<script lang="ts">
	/** A project's little square: its key on a colour derived from the project id. */
	import type { Project } from '$lib/api';
	import { colorForId } from '$lib/utils/color';

	interface Props {
		project: Pick<Project, 'id' | 'key'>;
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
	class="inline-flex shrink-0 items-center justify-center font-bold tracking-tight text-white select-none {sizes[
		size
	]} {className}"
	style="background: linear-gradient(140deg, color-mix(in oklch, {colorForId(
		project.id
	)} 82%, white), {colorForId(project.id)})"
	aria-hidden="true"
>
	{text}
</span>
