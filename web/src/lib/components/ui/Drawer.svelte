<script lang="ts">
	/**
	 * A panel that slides in from the side (the task details). Full screen on a phone.
	 * The content brings its own header; `label` names the panel for screen readers.
	 *
	 *   <Drawer open={!!ref} onclose={() => taskPanel.close()} label="Task details">…</Drawer>
	 */
	import { Dialog as D } from 'bits-ui';
	import type { Snippet } from 'svelte';
	import { loopTab } from '$lib/utils/focus';
	import { ui } from '$lib/stores/ui.svelte';

	interface Props {
		open?: boolean;
		label: string;
		side?: 'right' | 'left';
		/** Width on screens wider than a phone. */
		size?: 'sm' | 'md' | 'lg';
		/** Dim the page behind it. Without it the page stays readable (default). */
		dim?: boolean;
		onclose?: () => void;
		class?: string;
		children: Snippet;
	}
	let {
		open = $bindable(false),
		label,
		side = 'right',
		size = 'md',
		dim = false,
		onclose,
		class: className = '',
		children
	}: Props = $props();

	let content = $state<HTMLElement | null>(null);

	const widths = {
		sm: 'md:w-[26rem]',
		md: 'md:w-[min(46rem,calc(100vw-4rem-var(--beside,0px)))]',
		lg: 'md:w-[min(62rem,calc(100vw-4rem-var(--beside,0px)))]'
	};
	/** The panel beside the page stays usable: neither closes the other. */
	const beside = $derived(side === 'right' ? (ui.sidePanel ?? 0) : 0);
	/**
	 * Tab stays inside, like in any dialog, unless there is a panel beside the page: that one is part of
	 * the screen, too. (The dialog's own trap is set once when it opens and would keep the focus out of
	 * a panel that opens later.)
	 */
	function loop(e: KeyboardEvent) {
		if (content && !beside) loopTab(e, content);
	}
	const inSidePanel = (e: Event) =>
		e.target instanceof Element && !!e.target.closest('[data-side-panel]');
</script>

<D.Root
	bind:open
	onOpenChange={(v) => {
		if (!v) onclose?.();
	}}
>
	<D.Portal>
		<D.Overlay
			style="right:{beside}px"
			class="fixed inset-0 z-40 data-[state=closed]:animate-fade-out data-[state=open]:animate-fade-in {dim
				? 'bg-overlay'
				: 'bg-overlay/40'}"
		/>
		<D.Content
			bind:ref={content}
			aria-label={label}
			tabindex={-1}
			inert={ui.sidePanel === 0}
			trapFocus={false}
			onkeydown={loop}
			onInteractOutside={(e) => inSidePanel(e) && e.preventDefault()}
			style={side === 'right' ? `--beside:${beside}px;right:${beside}px` : undefined}
			onOpenAutoFocus={(e) => {
				// Focus the panel itself, not its first button: nothing lights up, Tab starts at the top.
				e.preventDefault();
				content?.focus();
			}}
			class="fixed top-0 bottom-[var(--keyboard,0px)] z-40 flex w-full flex-col border-line bg-surface shadow-lg outline-none
			{side === 'right'
				? 'pr-[var(--safe-right)] data-[state=closed]:animate-slide-out-right data-[state=open]:animate-slide-in-right max-md:pl-[var(--safe-left)] md:border-l'
				: 'left-0 pl-[var(--safe-left)] data-[state=closed]:animate-slide-out-left data-[state=open]:animate-slide-in-left md:border-r'}
			{widths[size]} {className}"
		>
			<D.Title class="sr-only">{label}</D.Title>
			{@render children()}
		</D.Content>
	</D.Portal>
</D.Root>
