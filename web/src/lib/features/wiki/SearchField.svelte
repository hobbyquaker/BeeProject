<script lang="ts">
	/**
	 * The wiki's search field. Typing opens the results and keeps them current; the address holds
	 * the query, so Back and a reload work.
	 */
	import { Search, X } from '@lucide/svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { Input } from '$lib/components/ui';
	import { t } from './messages';
	import { SEARCH_HREF } from './text';

	interface Props {
		size?: 'md' | 'lg';
		autofocus?: boolean;
		/** Enter was pressed (closes the drawer on a phone). */
		onsubmit?: () => void;
		class?: string;
	}
	let { size = 'md', autofocus = false, onsubmit, class: className = '' }: Props = $props();

	const searching = $derived(page.url.pathname === SEARCH_HREF);
	const asked = $derived(searching ? (page.url.searchParams.get('q') ?? '') : '');
	/** What is typed; follows the address when that changes by itself. */
	let value = $derived(asked);
	let ref = $state<HTMLInputElement | null>(null);
	let timer: ReturnType<typeof setTimeout> | undefined;

	$effect(() => {
		if (autofocus) ref?.focus();
	});
	$effect(() => () => clearTimeout(timer));

	function search(now = false) {
		clearTimeout(timer);
		timer = setTimeout(
			() => {
				const q = value.trim();
				if (q === asked || (!q && !searching)) return;
				const typed = value;
				void goto(SEARCH_HREF + (q ? `?q=${encodeURIComponent(q)}` : ''), {
					// One entry in the history for the whole search, not one for each letter.
					replace: searching,
					reset: false
				}).then(() => {
					// What was typed while the page changed stays, and so does a space at the end.
					if (value.trim() === q) value = typed;
				});
			},
			now ? 0 : 180
		);
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'Enter') {
			e.preventDefault();
			search(true);
			onsubmit?.();
		} else if (e.key === 'Escape' && value) {
			e.preventDefault();
			e.stopPropagation();
			value = '';
			search(true);
		} else if (e.key === 'ArrowDown') {
			const first = document.querySelector<HTMLElement>('[data-hit]');
			if (!first) return;
			e.preventDefault();
			first.focus();
		}
	}
</script>

<search class={className}>
	<Input
		bind:value
		bind:ref
		type="search"
		{size}
		icon={Search}
		placeholder={t('search.label')}
		aria-label={t('search.label')}
		autocomplete="off"
		enterkeyhint="search"
		inputClass="[&::-webkit-search-cancel-button]:hidden {size === 'lg' ? '!rounded-xl' : ''}"
		oninput={() => search()}
		{onkeydown}
	>
		{#snippet trailing()}
			{#if value}
				<button
					type="button"
					class="flex size-6 items-center justify-center rounded-md text-subtle hover:bg-hover hover:text-fg touch:size-9"
					aria-label={t('search.clear')}
					onclick={() => {
						value = '';
						search(true);
						ref?.focus();
					}}
				>
					<X size={14} aria-hidden="true" />
				</button>
			{/if}
		{/snippet}
	</Input>
</search>
