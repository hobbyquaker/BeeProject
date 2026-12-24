<script lang="ts" module>
	export interface LightboxImage {
		src: string;
		alt: string;
	}
</script>

<script lang="ts">
	/** Pictures over the whole screen: arrow keys or a swipe to page, Escape or a click beside to close. */
	import { ChevronLeft, ChevronRight, ExternalLink, X } from '@lucide/svelte';
	import { Dialog as D } from 'bits-ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { t } from './messages';

	interface Props {
		images: readonly LightboxImage[];
		/** The picture that is shown; `null` closes it. */
		index: number | null;
		onclose?: () => void;
	}
	let { images, index = $bindable(), onclose }: Props = $props();

	const image = $derived(index === null ? undefined : images[index]);
	let startX: number | null = null;

	function step(by: number) {
		if (index === null) return;
		const next = index + by;
		if (next >= 0 && next < images.length) index = next;
	}
	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'ArrowLeft') step(-1);
		else if (e.key === 'ArrowRight') step(1);
	}
	function close() {
		index = null;
	}

	const button =
		'inline-flex size-11 shrink-0 items-center justify-center rounded-full bg-black/45 text-white/90 transition-colors hover:bg-black/70 hover:text-white disabled:pointer-events-none disabled:opacity-0';
</script>

<D.Root open={!!image} onOpenChange={(open) => !open && close()}>
	<D.Portal>
		<D.Overlay class="fixed inset-0 z-[60] animate-fade-in bg-black/85 backdrop-blur-sm" />
		<D.Content
			{onkeydown}
			onCloseAutoFocus={(e) => {
				e.preventDefault();
				onclose?.();
			}}
			class="fixed inset-0 z-[60] flex animate-fade-in flex-col outline-none"
		>
			{#if image}
				<D.Title class="sr-only">{image.alt || t('image.unnamed')}</D.Title>
				<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
				<div
					class="flex min-h-0 flex-1 items-center justify-center p-4 pt-[calc(4rem+var(--safe-top))] pb-2 sm:px-20"
					onclick={(e) => e.target === e.currentTarget && close()}
					ontouchstart={(e) => (startX = e.touches.length === 1 ? e.touches[0].clientX : null)}
					ontouchend={(e) => {
						// Not while the picture is zoomed in: then a drag moves it.
						const zoomed = (window.visualViewport?.scale ?? 1) > 1.05;
						const dx = startX === null || zoomed ? 0 : e.changedTouches[0].clientX - startX;
						startX = null;
						if (Math.abs(dx) > 50) step(dx > 0 ? -1 : 1);
					}}
				>
					{#key image.src}
						<img
							src={image.src}
							alt={image.alt}
							referrerpolicy="no-referrer"
							class="max-h-full max-w-full animate-fade-in rounded-md object-contain shadow-lg"
						/>
					{/key}
				</div>
				<div
					class="flex min-h-12 shrink-0 items-center justify-center gap-3 px-4 pb-[calc(0.75rem+var(--safe-bottom))] text-sm text-white/85"
				>
					<span class="truncate">{image.alt}</span>
					{#if images.length > 1}
						<span class="shrink-0 text-white/60 tabular">
							{t('image.position', { n: (index ?? 0) + 1, count: images.length })}
						</span>
					{/if}
				</div>
				<div class="absolute top-[calc(0.75rem+var(--safe-top))] right-3 flex gap-2">
					<a
						href={image.src}
						target="_blank"
						rel="noopener noreferrer"
						class={button}
						aria-label={t('image.original')}
						title={t('image.original')}
					>
						<ExternalLink size={18} aria-hidden="true" />
					</a>
					<D.Close class={button} aria-label={core('common.close')}>
						<X size={20} aria-hidden="true" />
					</D.Close>
				</div>
				{#if images.length > 1}
					<button
						type="button"
						class="{button} absolute top-1/2 left-3 -translate-y-1/2"
						disabled={index === 0}
						onclick={() => step(-1)}
						aria-label={t('image.previous')}
					>
						<ChevronLeft size={22} aria-hidden="true" />
					</button>
					<button
						type="button"
						class="{button} absolute top-1/2 right-3 -translate-y-1/2"
						disabled={index === images.length - 1}
						onclick={() => step(1)}
						aria-label={t('image.next')}
					>
						<ChevronRight size={22} aria-hidden="true" />
					</button>
				{/if}
			{/if}
		</D.Content>
	</D.Portal>
</D.Root>
