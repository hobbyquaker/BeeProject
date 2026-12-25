<script lang="ts">
	/** One provider of the assistant: which, the key, the model. What is rarely needed is folded away. */
	import { ChevronRight, CircleCheck, PlugZap, TriangleAlert } from '@lucide/svelte';
	import { untrack } from 'svelte';
	import {
		api,
		type AssistantConfig,
		type AssistantModel,
		type AssistantProbe,
		type AssistantProvider,
		type AssistantProviderInput,
		type ProviderKind
	} from '$lib/api';
	import { Button, Checkbox, FormActions, Input, Select } from '$lib/components/ui';
	import { codeText, failure, kindName } from '$lib/features/assistant/logic';
	import { i18n } from '$lib/i18n/index.svelte';
	import { t } from '$lib/features/settings/assistant-messages';

	interface Props {
		config: AssistantConfig;
		/** None: a new one. */
		provider?: AssistantProvider;
		onsave: (provider: AssistantProviderInput) => Promise<void>;
		oncancel: () => void;
	}
	let { config, provider, onsave, oncancel }: Props = $props();
	const uid = $props.id();

	const from = untrack(() => provider);
	let kind = $state<ProviderKind>(from?.kind ?? 'anthropic');
	let label = $state(from?.label ?? '');
	let address = $state(from?.base_url ?? '');
	let model = $state(from?.model ?? '');
	let effort = $state(from?.effort ?? '');
	/** Unset until somebody says so: then what the kind assumes. */
	let pictures = $state<boolean | undefined>(from?.pictures);
	let key = $state('');
	let dropKey = $state(false);

	const info = $derived(config.kinds.find((k) => k.kind === kind));
	const own = $derived(info?.needs_base_url ?? false);
	const defaultModel = $derived(info?.model ?? '');
	/** A stored key belongs to its address: for another one it has to be typed again. */
	const moved = $derived(
		!!provider?.has_key && (provider.kind !== kind || provider.base_url !== address.trim())
	);
	const kept = $derived(!!provider?.has_key && !moved);
	let more = $state(!!from?.base_url || !!from?.label || !!from?.effort);

	let models = $state.raw<AssistantModel[] | null>(null);
	let busy = $state<'' | 'models' | 'test' | 'save'>('');
	let result = $state.raw<{ ok: boolean; text: string } | null>(null);

	function input(): AssistantProviderInput {
		const out: AssistantProviderInput = {
			id: provider?.id ?? '',
			kind,
			label: label.trim(),
			base_url: address.trim(),
			model: model.trim(),
			effort
		};
		if (info?.asks_pictures) out.pictures = pictures ?? info.pictures;
		if (key.trim()) out.key = key.trim();
		else if (dropKey || moved) out.key = '';
		return out;
	}

	async function run(what: 'models' | 'test' | 'save', job: () => Promise<void>) {
		busy = what;
		result = null;
		try {
			await job();
		} catch (e) {
			result = { ok: false, text: failure(e) };
		} finally {
			busy = '';
		}
	}
	const why = (r: AssistantProbe) => codeText(r.code ?? '') ?? r.message ?? codeText('unknown')!;
	const loadModels = () =>
		run('models', async () => {
			const r = await api.assistant.models(input());
			models = r.models ?? [];
			if (!r.ok) result = { ok: false, text: why(r) };
			else if (!models.length) result = { ok: false, text: t('form.modelsNone') };
		});
	const test = () =>
		run('test', async () => {
			const r = await api.assistant.test(input());
			const seconds = ((r.ms ?? 0) / 1000).toLocaleString(i18n.tag, { maximumFractionDigits: 1 });
			result = r.ok
				? { ok: true, text: t('form.testOk', { model: r.model || model || defaultModel, seconds }) }
				: { ok: false, text: why(r) };
		});

	const LEVELS = ['low', 'medium', 'high', 'xhigh', 'max'] as const;
	/** A level this version has no word for shows as it is. */
	const effortName = (e: string): string => {
		if (e === '') return t('effort.default', { level: effortName(config.default_effort) });
		const known = LEVELS.find((l) => l === e);
		return known ? t(`effort.${known}`) : e;
	};

	const ready = $derived(
		(!info?.needs_key || key.trim() !== '' || (!!provider?.has_key && !moved)) &&
			(!own || address.trim() !== '') &&
			(model.trim() !== '' || !!defaultModel)
	);
</script>

{#snippet addressField()}
	<Input
		label={t('form.base')}
		hint={own ? t('form.baseNeeded') : t('form.baseDefault')}
		placeholder={info?.base_url ?? ''}
		bind:value={address}
		type="url"
		inputmode="url"
		spellcheck="false"
		autocomplete="off"
	/>
{/snippet}

<form
	class="flex flex-col gap-4 bg-sunken/50 px-4 py-4 sm:px-5"
	aria-label={provider ? undefined : t('provider.new')}
	onsubmit={(e) => {
		e.preventDefault();
		if (ready) void run('save', () => onsave(input()));
	}}
>
	<Select
		label={t('form.kind')}
		hint={t(`form.kind.${kind}`)}
		bind:value={kind}
		items={config.kinds.map((k) => ({ value: k.kind, label: kindName(k.kind) }))}
		onchange={() => {
			models = null;
			result = null;
			pictures = undefined;
		}}
	/>
	{#if own}{@render addressField()}{/if}
	<div>
		<Input
			label={t('form.key')}
			hint={t(moved ? 'form.keyAgain' : 'form.keyHint')}
			optional={!info?.needs_key}
			type="password"
			autocomplete="new-password"
			bind:value={key}
			placeholder={kept ? t(dropKey ? 'form.keyGone' : 'form.keyKept') : ''}
		/>
		{#if /^http:\/\//i.test(address.trim()) && (key || (kept && !dropKey))}
			<p class="mt-1 text-xs text-warning-text">{t('form.plain')}</p>
		{/if}
		{#if kept && !key}
			<button
				type="button"
				class="mt-1 text-xs text-accent-text hover:underline touch:min-h-9"
				onclick={() => (dropKey = !dropKey)}
			>
				{t(dropKey ? 'form.keyKeep' : 'form.keyDrop')}
			</button>
		{/if}
	</div>
	<div class="flex items-start gap-2">
		<Input
			class="flex-1"
			label={t('form.model')}
			hint={models?.length
				? t('form.modelsCount', { count: models.length })
				: defaultModel
					? t('form.modelDefault', { model: defaultModel })
					: t('form.modelNeeded')}
			bind:value={model}
			placeholder={defaultModel}
			list="{uid}-models"
			spellcheck="false"
			autocomplete="off"
		/>
		<Button
			class="mt-[1.625rem]"
			loading={busy === 'models'}
			disabled={!!busy}
			onclick={loadModels}
		>
			{t('form.models')}
		</Button>
		<datalist id="{uid}-models">
			{#each models ?? [] as m (m.id)}<option value={m.id}>{m.name ?? m.id}</option>{/each}
		</datalist>
	</div>
	{#if info?.asks_pictures}
		<Checkbox
			bind:checked={() => pictures ?? info.pictures, (on) => (pictures = on)}
			label={t('form.pictures')}
			description={t('form.picturesHint')}
		/>
	{/if}
	<div>
		<button
			type="button"
			class="-ml-1 flex items-center gap-1 rounded-md px-1 text-[0.8125rem] font-medium text-muted hover:text-fg touch:min-h-10"
			aria-expanded={more}
			onclick={() => (more = !more)}
		>
			<ChevronRight
				size={14}
				class="transition-transform {more ? 'rotate-90' : ''}"
				aria-hidden="true"
			/>
			{t('form.more')}
		</button>
		{#if more}
			<div class="mt-3 grid gap-4 sm:grid-cols-2">
				<Input
					label={t('form.label')}
					optional
					bind:value={label}
					maxlength={80}
					placeholder={kindName(kind)}
				/>
				<Select
					label={t('form.effort')}
					hint={t('form.effortHint')}
					bind:value={effort}
					items={['', ...config.efforts].map((e) => ({ value: e, label: effortName(e) }))}
				/>
				{#if !own}<div class="sm:col-span-2">{@render addressField()}</div>{/if}
			</div>
		{/if}
	</div>
	<!-- Always there, so the buttons stay where they are. -->
	<p
		role="status"
		class="flex min-h-5 items-start gap-2 text-[0.8125rem] leading-5 {result?.ok
			? 'text-success-text'
			: 'text-danger-text'}"
	>
		{#if result}
			{const Icon = $derived(result.ok ? CircleCheck : TriangleAlert)}
			<Icon size={15} class="mt-0.5 shrink-0" aria-hidden="true" />
			<span class="min-w-0 [overflow-wrap:anywhere]">{result.text}</span>
		{/if}
	</p>
	<FormActions
		submit={t('form.save')}
		busy={busy === 'save'}
		disabled={!ready || !!busy}
		{oncancel}
	>
		<Button
			size="sm"
			icon={PlugZap}
			loading={busy === 'test'}
			disabled={!ready || !!busy}
			onclick={test}
		>
			{t('form.test')}
		</Button>
	</FormActions>
</form>
