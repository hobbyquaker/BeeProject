<script lang="ts">
	/** Everybody one can hire or book, for all projects: find them, call them, see what they did. */
	import { Search } from '@lucide/svelte';
	import type { Contractor } from '$lib/api';
	import {
		Badge,
		Button,
		EmptyState,
		ErrorState,
		Input,
		Select,
		Skeleton,
		Toolbar
	} from '$lib/components/ui';
	import ContactLinks from './ContactLinks.svelte';
	import ContractorDialog from './ContractorDialog.svelte';
	import { matches } from './logic';
	import { t } from './messages';
	import { AddressBook } from './store.svelte';

	/** `entry` is the open one; the page's button sets it to `'new'`. */
	let { entry = $bindable(null) }: { entry?: Contractor | 'new' | null } = $props();

	const book = new AddressBook();
	$effect(() => book.connect());

	const ALL = '*';
	const NONE = '-';
	let query = $state('');
	let trade = $state(ALL);

	const trades = $derived(
		[...new Set(book.list.map((c) => c.trade).filter((x) => x !== null))].sort((a, b) =>
			a.localeCompare(b)
		)
	);
	const tradeItems = $derived([
		{ value: ALL, label: t('book.allTrades') },
		...trades.map((x) => ({ value: x, label: x })),
		...(book.list.some((c) => !c.trade) ? [{ value: NONE, label: t('book.noTrade') }] : [])
	]);
	const fits = (c: Contractor) => {
		if (trade === NONE) return !c.trade;
		// The last one of a kind may have been removed: then the filter means nothing.
		return trade === ALL || !trades.includes(trade) || c.trade === trade;
	};
	const found = $derived(book.list.filter((c) => matches(c, query.trim()) && fits(c)));
</script>

<div class="flex flex-col gap-4 px-4 pb-10 sm:px-6 lg:px-8">
	{#if book.error}
		<ErrorState error={book.error} onretry={() => book.load()} />
	{:else if !book.loaded}
		<div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3" aria-busy="true">
			<Skeleton class="h-26 w-full rounded-xl" />
			<Skeleton class="h-26 w-full rounded-xl" />
			<Skeleton class="h-26 w-full rounded-xl" />
		</div>
	{:else if book.list.length === 0}
		<EmptyState title={t('book.empty')} description={t('book.emptyBody')}>
			<Button variant="primary" onclick={() => (entry = 'new')}>{t('book.new')}</Button>
		</EmptyState>
	{:else}
		<Toolbar label={t('book.search')}>
			<Input
				bind:value={query}
				icon={Search}
				type="search"
				placeholder={t('book.search')}
				aria-label={t('book.search')}
				class="w-72 max-sm:w-full"
			/>
			<Select
				bind:value={trade}
				items={tradeItems}
				aria-label={t('book.trade')}
				class="w-48 max-sm:w-full"
			/>
			<p class="text-[0.8125rem] text-muted sm:ml-auto">{t('book.hint')}</p>
		</Toolbar>
		{#if found.length === 0}
			<EmptyState
				size="sm"
				title={t('book.none')}
				description={query.trim() ? t('book.noneBody', { q: query.trim() }) : undefined}
			>
				<Button
					onclick={() => {
						query = '';
						trade = ALL;
					}}
				>
					{t('all.clear')}
				</Button>
			</EmptyState>
		{:else}
			<ul class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
				{#each found as c (c.id)}
					<li
						class="relative flex flex-col gap-3 rounded-xl border border-line bg-surface p-4 shadow-xs transition-[box-shadow,border-color] duration-200 hover:border-line-strong hover:shadow-md"
					>
						<div class="flex items-start justify-between gap-2">
							<div class="min-w-0">
								<h3 class="leading-5 font-semibold [overflow-wrap:anywhere]">
									<!-- The whole card opens the entry; the links in it stay links. -->
									<button
										type="button"
										class="text-left text-fg before:absolute before:inset-0 before:rounded-xl"
										aria-label={t('book.details', { name: c.name })}
										onclick={() => (entry = c)}
									>
										{c.name}
									</button>
								</h3>
								{#if c.contact_person}
									<p class="mt-0.5 truncate text-[0.8125rem] text-muted">{c.contact_person}</p>
								{/if}
							</div>
							{#if c.trade}<Badge class="max-w-[45%] truncate">{c.trade}</Badge>{/if}
						</div>
						<div class="mt-auto">
							{#if c.phone || c.email || c.website}
								<ContactLinks contractor={c} class="relative w-fit max-w-full" />
							{:else}
								<p class="text-[0.8125rem] text-subtle">{t('book.noContact')}</p>
							{/if}
						</div>
					</li>
				{/each}
			</ul>
		{/if}
	{/if}
</div>

<ContractorDialog bind:entry {book} />
