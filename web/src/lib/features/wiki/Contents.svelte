<script lang="ts">
	/** The table of contents; `current` is the heading being read. */
	import type { Heading } from './outline';

	interface Props {
		headings: readonly Heading[];
		current?: string | null;
		onpick: (id: string) => void;
	}
	let { headings, current = null, onpick }: Props = $props();
</script>

<ul class="flex flex-col border-l border-line text-[0.8125rem]">
	{#each headings as h (h.id)}
		{#if h.depth < 3}
			<li>
				<a
					href="#{h.id}"
					class="-ml-px block border-l-2 py-1 leading-snug text-pretty transition-colors touch:py-2.5 {h.id ===
					current
						? 'border-accent font-medium text-fg'
						: 'border-transparent text-muted hover:border-line-strong hover:text-fg'}"
					style="padding-left: {0.75 + h.depth * 0.75}rem"
					aria-current={h.id === current ? 'location' : undefined}
					onclick={(e) => {
						if (e.metaKey || e.ctrlKey || e.shiftKey) return;
						e.preventDefault();
						onpick(h.id);
					}}
				>
					{h.text}
				</a>
			</li>
		{/if}
	{/each}
</ul>
