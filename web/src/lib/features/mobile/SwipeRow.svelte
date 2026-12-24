<script lang="ts">
	/**
	 * A row that can be swiped: right for one thing, left for another. What will happen shows behind
	 * it while the finger moves. Everything a swipe does is also there as a button; it is a shortcut.
	 *
	 *   <SwipeRow right={{ icon: Check, label: 'Done', tone: 'success', run }}>…</SwipeRow>
	 */
	import type { Snippet } from 'svelte';
	import type { IconComponent } from '$lib/components/ui';
	import { swipeable, type Direction } from './swipe';

	export interface SwipeAction {
		icon: IconComponent;
		label: string;
		tone: 'success' | 'accent';
		run: () => void;
	}
	interface Props {
		right?: SwipeAction | null;
		left?: SwipeAction | null;
		class?: string;
		children: Snippet;
	}
	let { right = null, left = null, class: className = '', children }: Props = $props();

	let offset = $state(0);
	let armed = $state<Direction | null>(null);
	let moving = $state(false);
	const shown = $derived(offset > 0 ? right : offset < 0 ? left : null);

	const swipe = swipeable({
		can: (d) => (d === 'right' ? right : left) !== null,
		onmove(x, dir) {
			moving = true;
			offset = x;
			armed = dir;
		},
		onend(dir) {
			moving = false;
			offset = 0;
			armed = null;
			if (dir) (dir === 'right' ? right : left)?.run();
		}
	});
	const tones = {
		success: { on: 'bg-success text-white', off: 'bg-success-soft text-success-text' },
		accent: { on: 'bg-accent text-on-accent', off: 'bg-accent-soft text-accent-text' }
	};
</script>

<div class="relative overflow-hidden {className}">
	{#if shown}
		<div
			class="absolute inset-0 flex items-center gap-2 px-5 text-sm font-semibold transition-colors duration-100 {offset <
			0
				? 'flex-row-reverse'
				: ''} {tones[shown.tone][armed ? 'on' : 'off']}"
			aria-hidden="true"
		>
			<shown.icon
				size={22}
				strokeWidth={2.4}
				class="transition-transform duration-150 {armed ? 'scale-115' : 'scale-90'}"
			/>
			{shown.label}
		</div>
	{/if}
	<!-- Not `style=`: that would wipe the `touch-action` the attachment sets. -->
	<div
		{@attach swipe}
		class="relative {moving ? '' : 'transition-transform duration-250 ease-out'}"
		style:transform={offset ? `translateX(${offset}px)` : null}
	>
		{@render children()}
	</div>
</div>
