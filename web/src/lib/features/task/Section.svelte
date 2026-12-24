<script lang="ts">
	/**
	 * One section of the task panel: a title with its count that folds the content away.
	 * Every section uses it, also the ones other features bring (shopping, decisions, bookings).
	 */
	import { ChevronRight } from '@lucide/svelte';
	import type { Snippet } from 'svelte';
	import type { SectionId } from './panel.svelte';
	import { usePanel } from './panel.svelte';

	interface Props {
		id: SectionId;
		title: string;
		count?: number;
		/** What matters while it is folded, e.g. "2 to buy · 45,98 €". Always shown with `metaAlways`. */
		meta?: string | null;
		metaAlways?: boolean;
		/** On the right of the title. */
		actions?: Snippet;
		children: Snippet;
	}
	let { id, title, count, meta, metaAlways = false, actions, children }: Props = $props();

	const uid = $props.id();
	const panel = usePanel();
	const folded = $derived(panel.isFolded(id));
</script>

<section aria-labelledby="{uid}-title" data-section={id}>
	<div class="flex min-h-8 items-center gap-2 touch:min-h-11">
		<h3 id="{uid}-title" class="shrink-0">
			<button
				type="button"
				class="group/fold relative -ml-1.5 inline-flex h-7 items-center gap-1.5 rounded-md px-1.5 text-sm font-semibold text-fg transition-colors hover:bg-hover touch:h-11"
				aria-expanded={!folded}
				aria-controls="{uid}-body"
				onclick={() => panel.fold(id, !folded)}
			>
				<!-- In the margin, so the title stands in line with the text. -->
				<ChevronRight
					size={12}
					class="absolute -left-2.5 text-subtle transition-[transform,opacity] duration-150 {folded
						? ''
						: 'rotate-90 opacity-0 group-hover/fold:opacity-100 group-focus-visible/fold:opacity-100 touch:opacity-100'}"
					aria-hidden="true"
				/>
				{title}
				{#if count}
					<span class="text-xs font-medium text-subtle tabular">{count}</span>
				{/if}
			</button>
		</h3>
		{#if meta && (folded || metaAlways)}
			<span class="min-w-0 truncate text-[0.8125rem] text-muted tabular">{meta}</span>
		{/if}
		{#if actions && !folded}
			<div class="ml-auto flex shrink-0 items-center gap-1">{@render actions()}</div>
		{/if}
	</div>
	{#if !folded}
		<div id="{uid}-body" class="mt-1.5">{@render children()}</div>
	{/if}
</section>
