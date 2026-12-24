<script lang="ts">
	/**
	 * The price of an option as one types it: "2.400", "2400,00", "2400 €". Empty is "no price".
	 * Read it with `readPrice` when saving; `error` shows what was wrong with it.
	 */
	import { Input } from '$lib/components/ui';
	import { i18n } from '$lib/i18n/index.svelte';
	import { useCurrency } from './currency';
	import { t } from './messages';

	interface Props {
		value: string;
		error?: 'invalid' | 'tooHigh' | null;
		/** A visible label; without it the field is named for screen readers only. */
		label?: boolean;
		/** What the field is called without a visible label. */
		name?: string;
		class?: string;
		onkeydown?: (e: KeyboardEvent) => void;
	}
	let {
		value = $bindable(),
		error = $bindable(null),
		label = false,
		name = t('price.label'),
		class: className = '',
		onkeydown
	}: Props = $props();

	const currency = useCurrency();
	const symbol = $derived(
		new Intl.NumberFormat(i18n.tag, { style: 'currency', currency: currency() })
			.formatToParts(0)
			.find((p) => p.type === 'currency')?.value ?? currency()
	);
</script>

<Input
	bind:value
	label={label ? name : undefined}
	optional={label}
	aria-label={label ? undefined : name}
	placeholder={label ? undefined : t('price.label')}
	error={error ? t(`price.${error}`) : null}
	inputmode="decimal"
	inputClass="tabular"
	autocomplete="off"
	class={className}
	oninput={() => (error = null)}
	{onkeydown}
>
	{#snippet trailing()}<span class="text-xs">{symbol}</span>{/snippet}
</Input>
