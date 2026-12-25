<script lang="ts">
	/**
	 * A modal dialog. On a phone it comes up from the bottom as a sheet.
	 *
	 *   <Dialog bind:open title="New project">
	 *     …form…
	 *     {#snippet footer()}<FormActions form="my-form" submit="Create" oncancel={() => (open = false)} />{/snippet}
	 *   </Dialog>
	 *
	 * A dialog that does something ends in `<FormActions>`: "Cancel", then the action. A form component that
	 * brings its own `<FormActions>` needs no footer. Enter sends, Escape cancels.
	 */
	import { X } from '@lucide/svelte';
	import { Dialog as D } from 'bits-ui';
	import type { Snippet } from 'svelte';
	import { t } from '$lib/i18n/index.svelte';
	import ActionsPlace from './ActionsPlace.svelte';

	interface Props {
		open?: boolean;
		title: string;
		description?: string;
		/** Keep the title for screen readers only (the content has its own heading). */
		hideTitle?: boolean;
		size?: 'sm' | 'md' | 'lg' | 'xl';
		/** Buttons at the bottom, right-aligned. */
		footer?: Snippet;
		/** Set to false to keep it open on Escape and outside clicks (while saving). */
		dismissible?: boolean;
		/** Above other dialogs, wherever it is mounted (a question asked from within one). */
		onTop?: boolean;
		onclose?: () => void;
		class?: string;
		children: Snippet;
	}
	let {
		open = $bindable(false),
		title,
		description,
		hideTitle = false,
		size = 'md',
		footer,
		dismissible = true,
		onTop = false,
		onclose,
		class: className = '',
		children
	}: Props = $props();

	let content = $state<HTMLElement | null>(null);

	/**
	 * Tab from something that is no Tab stop itself (a text that takes the focus to be scrolled) would leave
	 * the dialog when nothing follows it. Go round instead.
	 */
	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'Tab' || e.defaultPrevented || !content) return;
		const from = document.activeElement;
		if (!(from instanceof HTMLElement) || from.tabIndex >= 0 || !content.contains(from)) return;
		const stops = [
			...content.querySelectorAll<HTMLElement>(
				'a[href], button, input, select, textarea, [tabindex]'
			)
		].filter(
			(el) => el.tabIndex >= 0 && !el.matches(':disabled') && el.getClientRects().length > 0
		);
		const ahead = e.shiftKey ? Node.DOCUMENT_POSITION_PRECEDING : Node.DOCUMENT_POSITION_FOLLOWING;
		if (stops.length === 0 || stops.some((el) => from.compareDocumentPosition(el) & ahead)) return;
		e.preventDefault();
		stops.at(e.shiftKey ? -1 : 0)!.focus();
	}
	const widths = { sm: 'sm:max-w-sm', md: 'sm:max-w-lg', lg: 'sm:max-w-2xl', xl: 'sm:max-w-4xl' };
</script>

<D.Root
	bind:open
	onOpenChange={(v) => {
		if (!v) onclose?.();
	}}
>
	<D.Portal>
		<D.Overlay
			class="fixed inset-0 bg-overlay backdrop-blur-[2px] data-[state=closed]:animate-fade-out data-[state=open]:animate-fade-in {onTop
				? 'z-[55]'
				: 'z-50'}"
		/>
		<D.Content
			bind:ref={content}
			{onkeydown}
			escapeKeydownBehavior={dismissible ? 'close' : 'ignore'}
			interactOutsideBehavior={dismissible ? 'close' : 'ignore'}
			onOpenAutoFocus={(e) => {
				// A field marked `autofocus` wins over the first focusable element (the close button).
				const field = content?.querySelector<HTMLElement>('[autofocus]');
				if (!field) return;
				e.preventDefault();
				field.focus();
			}}
			class="fixed flex max-h-[calc(100dvh-var(--safe-top)-var(--keyboard,0px)-1rem)] w-full flex-col overflow-hidden border border-line bg-raised shadow-lg outline-none
			max-sm:inset-x-0 max-sm:bottom-[var(--keyboard,0px)] max-sm:rounded-t-2xl max-sm:border-x-0 max-sm:border-b-0 max-sm:data-[state=closed]:animate-slide-out-down max-sm:data-[state=open]:animate-slide-in-up
			sm:top-[min(18vh,10rem)] sm:left-1/2 sm:max-h-[min(calc(100dvh-12rem),46rem)] sm:-translate-x-1/2 sm:rounded-xl sm:data-[state=closed]:animate-dialog-out sm:data-[state=open]:animate-dialog-in sm:low:top-[calc(var(--safe-top)+0.5rem)] sm:low:max-h-[calc(100dvh-var(--safe-top)-var(--safe-bottom)-var(--keyboard,0px)-1rem)]
			{widths[size]} {onTop ? 'z-[55]' : 'z-50'} {className}"
		>
			<header
				class="flex items-start justify-between gap-4 px-5 pt-5 sm:px-6 {hideTitle
					? 'sr-only'
					: ''}"
			>
				<div class="min-w-0">
					<D.Title class="text-base leading-6 font-semibold text-fg">{title}</D.Title>
					{#if description}
						<D.Description class="mt-1 text-sm text-muted">{description}</D.Description>
					{/if}
				</div>
				{#if dismissible}
					<D.Close
						class="-mt-1 -mr-2 inline-flex size-8 shrink-0 items-center justify-center rounded-md text-subtle transition-colors hover:bg-hover hover:text-fg touch:size-10"
						aria-label={t('common.close')}
					>
						<X size={18} aria-hidden="true" />
					</D.Close>
				{/if}
			</header>
			<div class="min-h-0 flex-1 scroll-pb-24 overflow-y-auto px-5 py-5 sm:px-6">
				<ActionsPlace place="dialog">{@render children()}</ActionsPlace>
			</div>
			{#if footer}
				<footer
					class="flex flex-wrap items-center justify-end gap-2 border-t border-line bg-surface px-5 py-3.5 max-sm:pb-[calc(0.875rem+var(--safe-bottom))] sm:px-6"
				>
					<ActionsPlace place="footer">{@render footer()}</ActionsPlace>
				</footer>
			{:else}
				<div class="pb-safe sm:hidden"></div>
			{/if}
		</D.Content>
	</D.Portal>
</D.Root>
