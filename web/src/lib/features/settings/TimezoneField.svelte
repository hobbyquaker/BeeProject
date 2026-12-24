<script lang="ts">
	/** The time zone, found by typing a city, a country's zone name or "Europe/…". */
	import { Check, ChevronsUpDown } from '@lucide/svelte';
	import { Combobox as C } from 'bits-ui';
	import { i18n } from '$lib/i18n/index.svelte';
	import { t } from './messages';
	import { allZones, findZones, zoneCity, zoneName } from './schedule';

	interface Props {
		id?: string;
		value: string | null;
		label: string;
		onchange: (zone: string) => void;
	}
	let { id, value, label, onchange }: Props = $props();

	let open = $state(false);
	let query = $state('');
	const zones = $derived.by(() => {
		void i18n.locale;
		return open ? allZones(value) : [];
	});
	const found = $derived(findZones(zones, query));
	const shown = $derived(value ? zoneCity(value) : '');
	let input = $state<HTMLInputElement | null>(null);

	// The field shows the city again once nothing is being looked for.
	$effect(() => {
		if (!open && input) input.value = shown;
	});
</script>

<C.Root
	type="single"
	bind:open
	value={value ?? ''}
	onValueChange={(v) => {
		// Picking the chosen one again would clear it.
		if (v && v !== value) onchange(v);
	}}
	onOpenChange={(on) => {
		if (!on) query = '';
	}}
>
	<div class="relative">
		<C.Input
			{id}
			bind:ref={input}
			defaultValue={shown}
			oninput={(e) => {
				query = e.currentTarget.value;
				open = true;
			}}
			onfocus={(e) => e.currentTarget.select()}
			onclick={() => (open = true)}
			aria-label={label}
			placeholder={t('look.timezoneSearch')}
			autocomplete="off"
			spellcheck="false"
			class="bee-control h-9 w-full pr-9 pl-3 text-sm touch:h-11"
		/>
		<ChevronsUpDown
			size={14}
			class="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-subtle"
			aria-hidden="true"
		/>
	</div>
	<C.Portal>
		<C.Content
			class="bee-popover z-50 max-h-[min(20rem,var(--bits-combobox-content-available-height))] w-[var(--bits-combobox-anchor-width)] min-w-64 overflow-y-auto p-1"
			sideOffset={6}
		>
			<C.Viewport>
				{#each found as z (z.value)}
					<C.Item value={z.value} label={z.city} class="bee-menu-item touch:min-h-11">
						{#snippet children({ selected })}
							<span class="flex min-w-0 flex-1 flex-col">
								<span class="truncate">{z.city}</span>
								<span class="truncate text-xs text-muted">{z.name}</span>
							</span>
							{#if selected}
								<Check size={15} class="shrink-0 text-accent-text" aria-hidden="true" />
							{/if}
						{/snippet}
					</C.Item>
				{:else}
					<p class="px-2.5 py-2 text-sm text-muted">{t('look.timezoneNone')}</p>
				{/each}
			</C.Viewport>
		</C.Content>
	</C.Portal>
</C.Root>
{#if value}<p class="mt-1.5 text-xs text-muted">{zoneName(value)}</p>{/if}
