<script lang="ts">
	/** Choose a page from the tree: a field that filters, and the pages below it. */
	import { Check, Search } from '@lucide/svelte';
	import { Input } from '$lib/components/ui';
	import { t } from './messages';
	import { findPages, isWithin, parentPath } from './tree';
	import { wiki } from './wiki.svelte';

	interface Props {
		/** Path of the chosen page; "" is the top level. */
		value: string;
		label: string;
		/** This page and those below it cannot be chosen. */
		except?: string;
		onpick?: (path: string) => void;
	}
	let { value = $bindable(), label, except, onpick }: Props = $props();

	const uid = $props.id();
	let query = $state('');
	const rows = $derived.by(() => {
		const found = findPages(wiki.index, query)
			.filter((e) => !except || !isWithin(e.node.path, except))
			.map((e) => ({
				path: e.node.path,
				title: e.node.title,
				depth: query.trim() ? 0 : e.depth + 1,
				hint: query.trim() ? wiki.index.get(parentPath(e.node.path))?.node.title : undefined
			}));
		return query.trim()
			? found
			: [{ path: '', title: t('move.top'), depth: 0, hint: undefined }, ...found];
	});
	let active = $state(value);
	const at = $derived(
		Math.max(
			0,
			rows.findIndex((r) => r.path === active)
		)
	);

	function pick(path: string) {
		value = path;
		active = path;
		onpick?.(path);
	}
	function onkeydown(e: KeyboardEvent) {
		if (e.isComposing) return;
		const step = e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : 0;
		if (step) {
			e.preventDefault();
			const next = Math.min(rows.length - 1, Math.max(0, at + step));
			if (rows[next]) active = rows[next].path;
			document.getElementById(`${uid}-${next}`)?.scrollIntoView({ block: 'nearest' });
		} else if (e.key === 'Enter') {
			e.preventDefault();
			if (rows[at]) pick(rows[at].path);
		}
	}
	/** The chosen page is in sight when the list opens. */
	function show(el: HTMLElement) {
		if (el.getAttribute('aria-selected') === 'true')
			requestAnimationFrame(() => el.scrollIntoView({ block: 'nearest' }));
	}
</script>

<div class="flex flex-col gap-1.5">
	<Input
		bind:value={query}
		icon={Search}
		placeholder={t('move.filter')}
		aria-label={label}
		role="combobox"
		aria-expanded="true"
		aria-controls="{uid}-list"
		aria-activedescendant={rows.length ? `${uid}-${at}` : undefined}
		autocomplete="off"
		{onkeydown}
	/>
	<div
		id="{uid}-list"
		role="listbox"
		aria-label={label}
		class="h-60 overflow-y-auto rounded-md border border-line bg-surface p-1"
	>
		{#each rows as row, i (row.path)}
			<!-- The keyboard stays in the field above (aria-activedescendant). -->
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<div
				id="{uid}-{i}"
				role="option"
				tabindex="-1"
				aria-selected={row.path === value}
				data-highlighted={i === at ? '' : undefined}
				class="bee-menu-item {row.path === value ? 'font-semibold' : ''}"
				style="padding-left: {row.depth + 0.5}rem"
				onclick={() => pick(row.path)}
				onpointermove={() => (active = row.path)}
				{@attach show}
			>
				<span class="min-w-0 flex-1 truncate">{row.title}</span>
				{#if row.hint}<span class="max-w-32 truncate text-xs text-subtle">{row.hint}</span>{/if}
				{#if row.path === value}
					<Check size={15} class="shrink-0 text-accent-text" aria-hidden="true" />
				{/if}
			</div>
		{:else}
			<p class="px-2 py-2 text-[0.8125rem] text-muted">{t('move.nothing')}</p>
		{/each}
	</div>
</div>
