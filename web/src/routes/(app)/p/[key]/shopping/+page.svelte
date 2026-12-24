<script lang="ts">
	/** The project's shopping overview (task 20). */
	import ShoppingOverview from '$lib/features/shopping/ShoppingOverview.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
</script>

{#if currentProject.id !== null}
	<ShoppingOverview projectId={currentProject.id} />
{/if}
