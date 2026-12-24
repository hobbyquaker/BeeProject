<script lang="ts">
	/**
	 * A small button where a question arises. Nothing until the assistant is set up.
	 *
	 *   <AskButton label={…} question={…} />      asks at once
	 *   <AskButton label={…} />                   opens the panel at its input
	 */
	import { Sparkles } from '@lucide/svelte';
	import { Button, type Size } from '$lib/components/ui';
	import { assistant } from './assistant.svelte';

	interface Props {
		label: string;
		question?: string;
		size?: Size;
		variant?: 'ghost' | 'secondary';
		/** A longer name for screen readers and the tooltip. */
		title?: string;
		/** Asks the wiki: only where the assistant may read it. */
		wiki?: boolean;
		/** Only the icon on a narrow screen. */
		compact?: boolean;
		class?: string;
	}
	let {
		label,
		question,
		size = 'sm',
		variant = 'ghost',
		title,
		wiki = false,
		compact = false,
		class: className = ''
	}: Props = $props();
</script>

{#if assistant.ready && (!wiki || assistant.status?.wiki_access)}
	<Button
		{size}
		{variant}
		icon={Sparkles}
		{title}
		aria-label={title ?? label}
		class={className}
		onclick={() => assistant.ask(question)}
	>
		<span class={compact ? 'max-sm:hidden' : ''}>{label}</span>
	</Button>
{/if}
