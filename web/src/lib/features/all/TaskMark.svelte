<script lang="ts">
	/**
	 * The ref of a task on a card or in a row. Among the tasks of all projects it stands on the colour of
	 * its project, whose name is in the tooltip (and is said to a screen reader); within a project it is
	 * just the ref.
	 */
	import type { TaskSummary } from '$lib/api';
	import { ProjectMark, TaskRef, Tooltip } from '$lib/components/ui';
	import { projectOf } from '$lib/stores/allProjects.svelte';
	import { inAllProjects } from './context';

	interface Props {
		task: Pick<TaskSummary, 'ref' | 'project_id'>;
		done?: boolean;
		tip?: boolean;
		class?: string;
	}
	let { task, done = false, tip = true, class: className = '' }: Props = $props();
	const all = inAllProjects();
	const project = $derived(all ? projectOf(task.project_id) : undefined);
</script>

{#if project}
	<Tooltip text={project.name} disabled={!tip}>
		<span class="inline-flex {className}">
			<ProjectMark {project} as="chip" text={task.ref} class={done ? 'line-through' : ''} />
			<span class="sr-only">, {project.name}</span>
		</span>
	</Tooltip>
{:else}
	<TaskRef ref={task.ref} {done} class={className} />
{/if}
