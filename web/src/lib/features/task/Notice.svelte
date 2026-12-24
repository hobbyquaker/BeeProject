<script lang="ts">
	/** A short word above an editor, with what can be done about it. */
	import type { Snippet } from 'svelte';

	interface Props {
		tone: 'info' | 'warning';
		text: string;
		actions: readonly { label: string; run: () => void }[];
		children?: Snippet;
	}
	let { tone, text, actions, children }: Props = $props();
</script>

<div
	class="rounded-md px-3 py-2 text-[0.8125rem] {tone === 'info'
		? 'bg-info-soft text-info-text'
		: 'bg-warning-soft text-warning-text'}"
	role="status"
>
	<div class="flex flex-wrap items-center gap-x-4 gap-y-1">
		<p>{text}</p>
		{#each actions as action (action.label)}
			<button
				type="button"
				class="rounded-xs font-semibold underline-offset-2 hover:underline touch:py-2"
				onclick={action.run}
			>
				{action.label}
			</button>
		{/each}
	</div>
	{@render children?.()}
</div>
