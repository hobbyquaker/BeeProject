<script lang="ts">
	/** Where a page is in the wiki. */
	import { ChevronRight } from '@lucide/svelte';
	import type { WikiPageRef } from '$lib/api';
	import { t } from './messages';
	import { pageHref } from './text';

	interface Props {
		crumbs: readonly WikiPageRef[];
		/** On a phone: one line that scrolls sideways, its end in sight; the header says "Wiki". */
		oneLine?: boolean;
	}
	let { crumbs, oneLine = false }: Props = $props();

	let list = $state<HTMLElement>();
	$effect(() => {
		void crumbs;
		if (oneLine && list) list.scrollLeft = list.scrollWidth;
	});
</script>

<nav aria-label={t('wiki.title')} class="min-w-0">
	<ol
		bind:this={list}
		class="flex items-center gap-x-1 gap-y-0.5 text-[0.8125rem] text-muted {oneLine
			? '[scrollbar-width:none] overflow-x-auto whitespace-nowrap'
			: 'flex-wrap'}"
	>
		{#if !oneLine}
			<li>
				<a href="/wiki" class="rounded-sm hover:text-fg hover:underline touch:py-2">
					{t('wiki.title')}
				</a>
			</li>
		{/if}
		{#each crumbs as crumb, i (crumb.path)}
			<li class="flex items-center gap-1 {oneLine ? 'shrink-0' : 'min-w-0'}">
				{#if i > 0 || !oneLine}
					<ChevronRight size={12} class="shrink-0 text-subtle" aria-hidden="true" />
				{/if}
				<a
					href={pageHref(crumb.path)}
					class="truncate rounded-sm hover:text-fg hover:underline touch:py-2.5"
				>
					{crumb.title}
				</a>
			</li>
		{/each}
	</ol>
</nav>
