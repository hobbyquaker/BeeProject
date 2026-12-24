<script lang="ts">
	import { Eye } from '@lucide/svelte';
	let { text }: { text: string } = $props();
</script>

<p class="flex items-center gap-2.5 rounded-lg bg-info-soft px-3.5 py-2.5 text-sm text-info-text">
	<Eye size={16} class="shrink-0" aria-hidden="true" />
	{text}
</p>
