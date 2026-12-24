<script lang="ts">
	/**
	 * Swiping over the content leads to the view beside it, in the views that have no other use for it
	 * (`SWIPED_VIEWS`). It listens on `<main>`, so the empty part below a short list counts as well.
	 */
	import { ArrowLeft, ArrowRight } from '@lucide/svelte';
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { allProjectViews } from '$lib/components/shell';
	import { t as core } from '$lib/i18n/index.svelte';
	import { besideView, SWIPED_VIEWS, type PhoneView } from './layout';
	import { viewName } from './messages';
	import { swipeable, type Direction } from './swipe';

	interface Props {
		projectKey: string | null;
		view: PhoneView | null;
		fill: boolean;
		children: Snippet;
	}
	let { projectKey, view, fill, children }: Props = $props();

	const on = $derived(view !== null && SWIPED_VIEWS.includes(view));
	/** Pushed to the left, the view on the right comes. */
	const target = (d: Direction) => (view && on ? besideView(view, d === 'left' ? 1 : -1) : null);

	let root = $state<HTMLElement>();
	let offset = $state(0);
	let armed = $state(false);
	let moving = $state(false);
	const next = $derived(offset ? target(offset < 0 ? 'left' : 'right') : null);

	$effect(() => {
		const main = root?.closest<HTMLElement>('main');
		if (!on || !main) return;
		return swipeable({
			can: (d) => target(d) !== null,
			onmove(x, dir) {
				moving = true;
				offset = x;
				armed = dir !== null;
			},
			onend(dir) {
				moving = false;
				offset = 0;
				armed = false;
				const to = dir && target(dir);
				if (to) void goto(`/m/${projectKey}/${to}`);
			}
		})(main);
	});
</script>

<div
	bind:this={root}
	class="{fill ? 'h-full' : ''} {moving ? '' : 'transition-transform duration-250 ease-out'}"
	style:transform={offset ? `translateX(${offset * 0.5}px)` : null}
>
	{@render children()}
</div>
{#if next && Math.abs(offset) > 12}
	<div
		class="pointer-events-none fixed inset-x-4 top-1/2 z-30 flex {offset < 0 ? 'justify-end' : ''}"
		aria-hidden="true"
	>
		<span
			class="inline-flex h-11 items-center gap-2 rounded-full px-4 text-sm font-semibold shadow-lg transition-colors {armed
				? 'bg-accent text-on-accent'
				: 'bg-raised text-muted'}"
		>
			{#if offset > 0}<ArrowLeft size={18} />{/if}
			{viewName(next) ?? core(allProjectViews.find((v) => v.view === next)!.label)}
			{#if offset < 0}<ArrowRight size={18} />{/if}
		</span>
	</div>
{/if}
