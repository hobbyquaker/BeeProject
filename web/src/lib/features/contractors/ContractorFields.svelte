<script lang="ts">
	/** The fields of an address book entry; `short` asks only for what one has at hand when booking. */
	import { Input } from '$lib/components/ui';
	import { MarkdownEditor } from '$lib/features/markdown';
	import type { ContractorDraft } from './logic';
	import { t } from './messages';

	interface Props {
		draft: ContractorDraft;
		errors: Partial<Record<keyof ContractorDraft, string>>;
		/** Kinds of service to suggest. */
		trades: readonly string[];
		short?: boolean;
		autofocus?: 'name' | 'trade';
		onsubmit?: () => void;
	}
	let { draft = $bindable(), errors, trades, short = false, autofocus, onsubmit }: Props = $props();

	const uid = $props.id();
	const focusOn = (field: string) => (el: HTMLElement) => {
		if (autofocus === field) el.querySelector('input')?.focus();
	};
</script>

<div class="@container">
	<div class="grid items-start gap-3 @md:grid-cols-2">
		<div {@attach focusOn('name')}>
			<Input
				bind:value={draft.name}
				label={t('field.name')}
				placeholder={t('field.namePlaceholder')}
				error={errors.name}
				maxlength={200}
				autocomplete="off"
			/>
		</div>
		<div {@attach focusOn('trade')}>
			<Input
				bind:value={draft.trade}
				label={t('field.trade')}
				placeholder={t('field.tradePlaceholder')}
				error={errors.trade}
				maxlength={100}
				list="{uid}-trades"
				autocomplete="off"
			/>
			<datalist id="{uid}-trades">
				{#each trades as trade (trade)}<option value={trade}></option>{/each}
			</datalist>
		</div>
		<Input
			bind:value={draft.phone}
			label={t('field.phone')}
			error={errors.phone}
			type="tel"
			autocomplete="off"
		/>
		<Input
			bind:value={draft.email}
			label={t('field.email')}
			error={errors.email}
			type="email"
			autocomplete="off"
		/>
		{#if !short}
			<Input
				bind:value={draft.contact_person}
				label={t('field.contact_person')}
				error={errors.contact_person}
				autocomplete="off"
			/>
			<Input
				bind:value={draft.website}
				label={t('field.website')}
				error={errors.website}
				inputmode="url"
				placeholder="www…"
				autocomplete="off"
			/>
			<Input
				bind:value={draft.address}
				class="@md:col-span-2"
				label={t('field.address')}
				error={errors.address}
				autocomplete="off"
			/>
			<div class="@md:col-span-2">
				<MarkdownEditor
					bind:value={draft.note}
					label={t('field.note')}
					placeholder={t('field.notePlaceholder')}
					error={errors.note}
					rows={3}
					maxRows={10}
					onsubmit={() => onsubmit?.()}
				/>
			</div>
		{/if}
	</div>
</div>
