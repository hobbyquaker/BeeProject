<script lang="ts">
	import { i18n } from '$lib/i18n/index.svelte';

	interface Props {
		/**
		 * Keys separated by spaces: "Ctrl K", "G B". "Mod" becomes ⌘ on a Mac and Ctrl elsewhere.
		 * Named keys are shown as a German keyboard prints them when the interface is German.
		 */
		keys: string;
		/** On a dark surface (tooltips). */
		inverted?: boolean;
		class?: string;
	}
	let { keys, inverted = false, class: className = '' }: Props = $props();

	const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);
	const german: Record<string, string> = { Ctrl: 'Strg', Shift: 'Umschalt', Space: 'Leertaste' };
	const parts = $derived(
		keys
			.split(/\s+/)
			.filter(Boolean)
			.map((k) => (k === 'Mod' ? (isMac ? '⌘' : 'Ctrl') : k))
			.map((k) => (i18n.locale === 'de' ? (german[k] ?? k) : k))
	);
</script>

<span class="inline-flex items-center gap-0.5 {className}">
	{#each parts as key, i (i)}
		<kbd
			class="inline-flex h-[1.125rem] min-w-[1.125rem] items-center justify-center rounded-xs px-1 font-sans text-[0.6875rem] leading-none font-medium
			{inverted ? 'bg-white/15 text-white/90' : 'border border-line-strong bg-sunken text-muted'}"
		>
			{key}
		</kbd>
	{/each}
</span>
