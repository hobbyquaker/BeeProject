<script lang="ts">
	/** A task reference like BEE-42 in the mono face; a link when `href` is given. */
	interface Props {
		ref: string;
		href?: string;
		/** Struck through (a done task). */
		done?: boolean;
		class?: string;
	}
	let { ref, href, done = false, class: className = '' }: Props = $props();

	const cls = $derived(
		`text-subtle tabular font-mono text-[0.6875rem] leading-4 font-medium tracking-tight whitespace-nowrap ${done ? 'line-through' : ''} ${className}`
	);
</script>

{#if href}
	<a {href} class="{cls} hover:text-accent-text hover:underline">{ref}</a>
{:else}
	<span class={cls}>{ref}</span>
{/if}
