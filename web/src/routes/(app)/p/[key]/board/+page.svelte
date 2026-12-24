<script lang="ts">
	/** The Kanban board (roadmap task 12). A fresh board per project, so nothing carries over. */
	import Board from '$lib/features/board/Board.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
</script>

{#key currentProject.project?.id}
	<Board />
{/key}
