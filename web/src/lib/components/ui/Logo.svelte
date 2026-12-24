<script lang="ts">
	/** The bee (task 5): the mark alone or with the wordmark, which follows the theme. */
	interface Props {
		variant?: 'mark' | 'wordmark';
		/** Height in pixels. */
		size?: number;
		class?: string;
	}
	let { variant = 'mark', size = 32, class: className = '' }: Props = $props();
</script>

{#if variant === 'mark'}
	<img
		src="/brand/logo.svg"
		alt="BeeProject"
		width={size}
		height={size}
		class="shrink-0 select-none {className}"
		draggable="false"
	/>
{:else}
	<span class="inline-flex shrink-0 {className}">
		<img
			src="/brand/logo-wordmark.svg"
			alt="BeeProject"
			style="height: {size}px"
			class="w-auto select-none dark:hidden"
			draggable="false"
		/>
		<img
			src="/brand/logo-wordmark-dark.svg"
			alt="BeeProject"
			style="height: {size}px"
			class="hidden w-auto select-none dark:block"
			draggable="false"
		/>
	</span>
{/if}
