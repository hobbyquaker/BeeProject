<script lang="ts">
	/**
	 * A project's colour as a small mark, where tasks of several projects stand together:
	 *
	 *   <ProjectMark {project} />               a dot, beside a name that is there anyway
	 *   <ProjectMark {project} as="chip" />     the key on the colour; `text` for something else, "BAD-12"
	 *   <ProjectMark {project} as="tab" />      a small tab that hangs from the top edge of a card, a group or
	 *                                           a node (`relative`, clipped); the left edge belongs to the
	 *                                           subtasks of one task
	 *
	 * Dot and tab say nothing to a screen reader: the project has to be named beside them.
	 */
	import type { Project } from '$lib/api';
	import { projectColor } from '$lib/utils/projectColor';

	interface Props {
		project: Pick<Project, 'id' | 'key' | 'color'>;
		as?: 'dot' | 'chip' | 'tab';
		/** What the chip says instead of the project's key. */
		text?: string;
		class?: string;
	}
	let { project, as = 'dot', text, class: className = '' }: Props = $props();
	const color = $derived(projectColor(project));
</script>

{#if as === 'chip'}
	<span
		data-project-color={color}
		class="inline-flex h-[1.125rem] max-w-full shrink-0 items-center rounded-[0.3125rem] bg-project-fill px-1.5 text-[0.6875rem] font-semibold tracking-tight whitespace-nowrap text-project-ink tabular {className}"
	>
		<span class="truncate">{text ?? project.key}</span>
	</span>
{:else}
	<span
		data-project-color={color}
		class="{as === 'dot'
			? 'inline-block size-2.5 shrink-0 rounded-full'
			: 'pointer-events-none absolute top-0 left-3 h-1 w-7 rounded-b-[0.1875rem]'} bg-project {className}"
		aria-hidden="true"
	></span>
{/if}
