<script lang="ts">
	/** The floating button, mostly a "+". The view on screen says what it does (`frame.onFab`). */
	import { Plus } from '@lucide/svelte';
	import { toast } from '$lib/stores/toasts.svelte';
	import { frame } from './phone.svelte';

	// Toasts come up where the button is; it steps aside so "undo" and "+" can both be reached.
	let lift = $state(0);
	$effect(() => {
		void toast.items.length;
		const toasts = document.querySelector<HTMLElement>('[data-toaster]');
		if (!toasts) return;
		const measure = () => {
			const list = [...toasts.children] as HTMLElement[];
			lift = toast.items.length ? list.reduce((h, el) => h + el.offsetHeight + 8, 0) + 4 : 0;
		};
		const id = requestAnimationFrame(measure);
		return () => cancelAnimationFrame(id);
	});
</script>

{#if frame.fab && !frame.typing}
	{const Icon = $derived(frame.fab.icon ?? Plus)}
	<button
		type="button"
		class="fixed right-[calc(1rem+var(--safe-right))] bottom-[calc(4.5rem+var(--safe-bottom))] z-30 flex size-14 animate-pop-in items-center justify-center rounded-2xl bg-accent text-on-accent shadow-lg transition-transform duration-200 ease-out active:bg-accent-hover print:hidden lying:right-[calc(0.75rem+var(--safe-right))] lying:bottom-[calc(0.75rem+var(--safe-bottom))] lying:size-12"
		style="transform: translateY({-lift}px)"
		aria-label={frame.fab.label}
		onclick={() => frame.fab?.run()}
	>
		<Icon
			size={frame.fab.icon ? 24 : 28}
			strokeWidth={frame.fab.icon ? 2.1 : 2.4}
			aria-hidden="true"
		/>
	</button>
{/if}
