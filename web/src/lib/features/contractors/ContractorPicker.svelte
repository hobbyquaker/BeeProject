<script lang="ts">
	/**
	 * Who does it: search the address book, or type a name that is not in it yet and fill in the
	 * few fields that appear. The new entry is created together with the booking (`fresh`).
	 */
	import { Plus, Search, X } from '@lucide/svelte';
	import { Combobox as C } from 'bits-ui';
	import { tick } from 'svelte';
	import type { Contractor } from '$lib/api';
	import { Field, IconButton } from '$lib/components/ui';
	import ContractorFields from './ContractorFields.svelte';
	import { commonTrades } from './format';
	import { contractorDraft, matches, tradeSuggestions, type ContractorDraft } from './logic';
	import { t } from './messages';

	interface Props {
		book: readonly Contractor[];
		value: Contractor | null;
		/** Somebody new to create on saving. */
		fresh: ContractorDraft | null;
		errors: Partial<Record<keyof ContractorDraft, string>>;
		/** The list is open, so Escape belongs to it. */
		open?: boolean;
		autofocus?: boolean;
	}
	let {
		book,
		value = $bindable(),
		fresh = $bindable(),
		errors,
		open = $bindable(false),
		autofocus = false
	}: Props = $props();

	const uid = $props.id();
	const NEW = 'new';
	let query = $state('');
	let input = $state<HTMLInputElement | null>(null);
	let change = $state<HTMLElement | null>(null);

	const name = $derived(query.trim());
	const found = $derived(name ? book.filter((c) => matches(c, name)) : book);
	const known = $derived(book.some((c) => c.name.toLocaleLowerCase() === name.toLocaleLowerCase()));

	$effect(() => {
		if (autofocus) input?.focus();
	});

	async function pick(v: string) {
		if (!v) return;
		if (v === NEW) fresh = contractorDraft({ name });
		else value = book.find((c) => String(c.id) === v) ?? null;
		query = '';
		open = false;
		await tick();
		if (value) change?.focus();
	}
	async function clear() {
		value = fresh = null;
		await tick();
		input?.focus();
	}
</script>

{#if fresh}
	<div class="rounded-lg border border-line bg-surface p-3">
		<div class="mb-2 flex items-center justify-between">
			<p class="text-[0.8125rem] font-semibold text-fg">{t('form.whoNewTitle')}</p>
			<IconButton icon={X} size="sm" label={t('form.whoChange')} onclick={clear} />
		</div>
		<ContractorFields
			bind:draft={fresh}
			{errors}
			trades={tradeSuggestions(book, commonTrades())}
			short
			autofocus="trade"
		/>
	</div>
{:else if value}
	<Field label={t('form.who')}>
		<div
			class="flex h-9 items-center gap-2 rounded-md border border-line-strong bg-surface pr-1 pl-3 shadow-xs touch:h-11"
		>
			<span class="truncate font-medium text-fg">{value.name}</span>
			{#if value.trade}<span class="truncate text-[0.8125rem] text-muted">{value.trade}</span>{/if}
			<IconButton
				bind:ref={change}
				icon={X}
				size="sm"
				class="ml-auto"
				label={t('form.whoChange')}
				onclick={clear}
			/>
		</div>
	</Field>
{:else}
	<Field for={uid} label={t('form.who')} optional error={errors.name}>
		<C.Root type="single" value="" onValueChange={pick} bind:open inputValue={query}>
			<div class="relative">
				<Search
					size={16}
					class="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-subtle"
					aria-hidden="true"
				/>
				<C.Input
					bind:ref={input}
					id={uid}
					class="bee-control h-9 pr-3 pl-8 text-sm touch:h-11 touch:text-base"
					placeholder={t('form.whoPlaceholder')}
					autocomplete="off"
					oninput={(e) => {
						query = e.currentTarget.value;
						open = true;
					}}
					onclick={() => (open = true)}
				/>
			</div>
			<C.Portal>
				<C.Content
					class="bee-popover z-50 max-h-[min(18rem,var(--bits-combobox-content-available-height))] w-[var(--bits-combobox-anchor-width)] min-w-56 overflow-y-auto p-1"
					sideOffset={6}
				>
					<C.Viewport>
						{#each found as c (c.id)}
							<C.Item value={String(c.id)} label={c.name} class="bee-menu-item">
								<span class="truncate font-medium">{c.name}</span>
								{#if c.trade}
									<span class="ml-auto truncate pl-3 text-[0.8125rem] text-muted">{c.trade}</span>
								{/if}
							</C.Item>
						{/each}
						{#if name && !known}
							<C.Item value={NEW} label={name} class="bee-menu-item !text-accent-text">
								<Plus size={16} class="shrink-0" aria-hidden="true" />
								<span class="truncate">{t('form.whoNew', { name })}</span>
							</C.Item>
						{:else if found.length === 0}
							<p class="px-2 py-2 text-[0.8125rem] text-muted">{t('form.whoEmpty')}</p>
						{/if}
					</C.Viewport>
				</C.Content>
			</C.Portal>
		</C.Root>
	</Field>
{/if}
