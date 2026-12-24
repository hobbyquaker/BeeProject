<script lang="ts">
	/**
	 * The task panel: everything about one task.
	 *
	 *   <TaskPanel ref="BAD-12" />                in the Drawer of the project layout (`?task=`)
	 *   <TaskPanel ref="BAD-12" mode="page" />    on its own page (`/t/BAD-12`)
	 *
	 * Fills its parent and scrolls itself. `currentProject` must be the task's project or become it:
	 * in a drawer the panel goes to a foreign task's project by itself, a page loads it.
	 */
	import type { PanelMode } from './panel.svelte';
	import TaskView from './TaskView.svelte';

	let { ref, mode = 'drawer' }: { ref: string; mode?: PanelMode } = $props();
</script>

{#key `${mode}/${ref}`}
	<TaskView {ref} {mode} />
{/key}
