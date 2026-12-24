<script lang="ts">
	/** Service providers, bookings and costs of the project (task 25). */
	import ContractorsView from '$lib/features/contractors/ContractorsView.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
</script>

{#if currentProject.id !== null}
	<ContractorsView projectId={currentProject.id} />
{/if}
