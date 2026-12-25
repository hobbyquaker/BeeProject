<script lang="ts">
	/**
	 * Pull the page down to load it again. Works on the scrolling `<main>` around it, and only
	 * while the view on screen has said what to refresh (`frame.onRefresh`).
	 */
	import { ArrowDown } from '@lucide/svelte';
	import type { Snippet } from 'svelte';
	import { Spinner } from '$lib/components/ui';
	import { t } from './messages';
	import { frame } from './phone.svelte';
	import { PULL_ENOUGH, resist } from './swipe';

	let { fill = false, children }: { fill?: boolean; children: Snippet } = $props();

	let root = $state<HTMLElement>();
	let pulled = $state(0);
	let running = $state(false);
	let touching = $state(false);
	const enough = $derived(pulled >= PULL_ENOUGH);

	$effect(() => {
		const main = root?.closest<HTMLElement>('main');
		if (!main) return;
		let x = 0;
		let y: number | null = null;
		const start = (e: TouchEvent) => {
			y = null;
			if (!frame.refresh || running || e.touches.length > 1 || main.scrollTop > 0) return;
			({ clientX: x, clientY: y } = e.touches[0]);
		};
		const move = (e: TouchEvent) => {
			if (y === null) return;
			const dx = e.touches[0].clientX - x;
			const dy = e.touches[0].clientY - y;
			if (!touching && (dy < 0 || Math.abs(dx) > Math.abs(dy))) {
				if (Math.hypot(dx, dy) > 6) y = null; // a scroll or a swipe
				return;
			}
			if (e.cancelable) e.preventDefault();
			touching = true;
			pulled = resist(dy);
		};
		const end = async () => {
			if (!touching) return;
			y = null;
			touching = false;
			const run = frame.refresh;
			if (!enough || !run) {
				pulled = 0;
				return;
			}
			navigator.vibrate?.(10);
			running = true;
			pulled = PULL_ENOUGH;
			// Long enough to be seen, or it looks as if nothing happened.
			await Promise.allSettled([run(), new Promise((r) => setTimeout(r, 450))]);
			running = false;
			pulled = 0;
		};
		main.addEventListener('touchstart', start, { passive: true });
		main.addEventListener('touchmove', move, { passive: false });
		main.addEventListener('touchend', end);
		main.addEventListener('touchcancel', end);
		return () => {
			main.removeEventListener('touchstart', start);
			main.removeEventListener('touchmove', move);
			main.removeEventListener('touchend', end);
			main.removeEventListener('touchcancel', end);
		};
	});
</script>

<div bind:this={root} class="relative {fill ? 'h-full' : 'min-h-full lying:pb-safe'}">
	{#if pulled > 0}
		<div
			class="pointer-events-none absolute inset-x-0 top-0 flex items-end justify-center gap-2 overflow-hidden pb-3 text-xs font-medium text-muted"
			style="height: {pulled}px"
			role="status"
		>
			{#if running}
				<Spinner size={16} label={null} />{t('pull.refresh')}
			{:else}
				<ArrowDown
					size={16}
					class="transition-transform duration-150 {enough ? 'rotate-180' : ''}"
					aria-hidden="true"
				/>
				{enough ? t('pull.release') : t('pull.pull')}
			{/if}
		</div>
	{/if}
	<div
		class="{fill ? 'h-full' : ''} {touching ? '' : 'transition-transform duration-250 ease-out'}"
		style={pulled ? `transform: translateY(${pulled}px)` : undefined}
	>
		{@render children()}
	</div>
</div>
