<script lang="ts">
	import { page } from '$app/state';
	import PhoneMore from '$lib/features/mobile/PhoneMore.svelte';
</script>

<PhoneMore projectKey={page.params.key?.toUpperCase()} />
