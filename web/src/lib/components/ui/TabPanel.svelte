<script lang="ts">
	import { Tabs as T } from 'bits-ui';
	import type { Snippet } from 'svelte';

	let {
		value,
		class: className = '',
		children
	}: { value: string; class?: string; children: Snippet } = $props();
</script>

<T.Content {value} class="pt-4 outline-none {className}">
	{@render children()}
</T.Content>
