<script lang="ts">
	/** A task label in its colour. */
	import type { Label } from '$lib/api';
	import Badge from './Badge.svelte';

	let {
		label,
		size = 'md',
		class: className = ''
	}: { label: Pick<Label, 'name' | 'color'>; size?: 'sm' | 'md'; class?: string } = $props();
</script>

<Badge color={label.color} {size} class={className}>{label.name}</Badge>
