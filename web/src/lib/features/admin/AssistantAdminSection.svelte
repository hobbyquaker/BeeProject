<script lang="ts">
	/**
	 * The assistant for the whole installation (admins only): who answers, what it may do and read,
	 * and how much a day. Switches are saved at once, texts and the provider with a button.
	 */
	import { Pencil, Plus, Trash2 } from '@lucide/svelte';
	import { RadioGroup as R } from 'bits-ui';
	import { onMount } from 'svelte';
	import {
		api,
		WRITE_ACCESS,
		type AssistantConfig,
		type AssistantConfigInput,
		type AssistantProvider,
		type AssistantProviderInput,
		type WriteAccess
	} from '$lib/api';
	import {
		Badge,
		Button,
		Card,
		Checkbox,
		confirm,
		ErrorState,
		IconButton,
		Input,
		SegmentedControl,
		Select,
		Skeleton,
		Switch,
		Textarea
	} from '$lib/components/ui';
	import { assistant } from '$lib/features/assistant';
	import { failure, kindName, tokens } from '$lib/features/assistant/logic';
	import SettingsSection from '$lib/components/settings/SettingsSection.svelte';
	import { formatDate, i18n } from '$lib/i18n/index.svelte';
	import { toast } from '$lib/stores/toasts.svelte';
	import { t } from '$lib/features/settings/assistant-messages';
	import ProviderForm from './ProviderForm.svelte';
	import SettingRow from '$lib/components/settings/SettingRow.svelte';
	import { settings } from '$lib/features/settings/settings.svelte';

	const uid = $props.id();

	let config = $state.raw<AssistantConfig | null>(null);
	let error = $state.raw<unknown>(null);
	/** The provider in the form: an id, 'new', or none. */
	let editing = $state<string | null>(null);

	// what is typed and saved with a button
	let limit = $state('');
	let instructions = $state('');
	let domains = $state('');
	let sites = $state<'all' | 'allowed' | 'blocked'>('all');
	let saving = $state(false);

	function fill(c: AssistantConfig) {
		limit = c.daily_limit ? c.daily_limit.toLocaleString(i18n.tag) : '';
		instructions = c.shared_instructions;
		sites = c.web.allowed_domains.length
			? 'allowed'
			: c.web.blocked_domains.length
				? 'blocked'
				: 'all';
		domains = (sites === 'allowed' ? c.web.allowed_domains : c.web.blocked_domains).join('\n');
	}
	async function load() {
		error = null;
		try {
			const c = await api.assistant.config();
			fill(c);
			config = c;
		} catch (e) {
			error = e;
		}
	}
	onMount(load);

	const keep = (p: AssistantProvider): AssistantProviderInput => {
		const { id, kind, label, base_url, model, effort } = p;
		return { id, kind, label, base_url, model, effort };
	};
	async function store(change: Partial<AssistantConfigInput>) {
		if (!config) return;
		const { providers, default: standard } = config;
		const whole = { providers: providers.map(keep), default: standard, ...change };
		config = await api.assistant.saveConfig(whole);
		settings.noteSaved();
		await assistant.refresh();
	}
	/** A switch: shown at once, put back when it could not be saved. */
	async function set(change: Omit<Partial<AssistantConfigInput>, 'providers'>) {
		if (!config) return;
		const before = config;
		config = { ...config, ...change, web: { ...config.web, ...change.web } };
		try {
			await store(change);
		} catch (e) {
			config = before;
			toast.error(failure(e));
		}
	}
	async function saveText(change: Omit<Partial<AssistantConfigInput>, 'providers'>) {
		saving = true;
		await set(change);
		saving = false;
	}

	// ── providers ──
	const name = (p: AssistantProvider) => p.label || kindName(p.kind);
	const model = (p: AssistantProvider) =>
		p.model || config?.kinds.find((k) => k.kind === p.kind)?.model || '';
	async function saveProvider(p: AssistantProviderInput) {
		if (!config) return;
		const list = config.providers.map((x) => (x.id === p.id ? p : keep(x)));
		await store({ providers: p.id ? list : [...list, p] });
		editing = null;
	}
	async function removeProvider(p: AssistantProvider) {
		if (!config) return;
		const ok = await confirm({
			title: t('provider.removeTitle', { name: name(p) }),
			body: t(config.providers.length === 1 ? 'provider.removeLast' : 'provider.removeBody'),
			danger: true,
			confirmLabel: t('provider.removeAction')
		});
		if (!ok) return;
		try {
			await store({
				providers: config.providers.filter((x) => x.id !== p.id).map(keep),
				default: config.default === p.id ? '' : config.default
			});
		} catch (e) {
			toast.error(failure(e));
		}
	}

	// ── texts ──
	const limitValue = $derived(
		limit.trim() === '' ? 0 : Number(limit.replace(/[\s.,'’\u00a0\u202f]/g, ''))
	);
	const limitBad = $derived(!Number.isInteger(limitValue) || limitValue < 0);
	const domainList = $derived(
		domains
			.split(/[\s,;]+/)
			.map((d) => d.replace(/^https?:\/\//i, '').replace(/\/$/, ''))
			.filter(Boolean)
	);
	const domainsChanged = $derived.by(() => {
		if (!config) return false;
		const now = sites === 'all' ? [] : domainList;
		const then = sites === 'blocked' ? config.web.blocked_domains : config.web.allowed_domains;
		const other = sites === 'blocked' ? config.web.allowed_domains : config.web.blocked_domains;
		return now.join() !== then.join() || other.length > 0;
	});
	const saveDomains = () =>
		saveText({
			web: {
				allowed_domains: sites === 'allowed' ? domainList : [],
				blocked_domains: sites === 'blocked' ? domainList : []
			}
		});
	const counts = (now: number | undefined) =>
		[...new Set([1, 3, 5, 10, 20, now ?? 5])]
			.sort((a, b) => a - b)
			.map((n) => ({ value: n, label: String(n) }));
	const searches = $derived(counts(config?.web.max_searches));
	const pages = $derived(counts(config?.web.max_pages));
	/** How much of a page is read, in tokens; four of them are about three words. */
	const LENGTHS = [2000, 8000, 20000, 50000] as const;
	const lengths = $derived(
		[...new Set([...LENGTHS, config?.web.page_tokens ?? 8000])]
			.sort((a, b) => a - b)
			.map((n) => ({
				value: n,
				label: (LENGTHS as readonly number[]).includes(n)
					? t(`web.length.${n as (typeof LENGTHS)[number]}`)
					: t('web.length.other', { n: n.toLocaleString(i18n.tag) })
			}))
	);
</script>

<SettingsSection title={t('admin.title')} description={t('admin.hint')}>
	{#if error}
		<Card><ErrorState {error} size="sm" onretry={load} /></Card>
	{:else if !config}
		<Skeleton class="h-96 w-full rounded-xl" />
	{:else}
		{#if config.providers.length === 0}
			<Card padding="none" class="overflow-hidden">
				<div class="flex flex-col gap-3 px-4 py-5 sm:px-5">
					<h3 class="text-[0.9375rem] font-semibold text-fg">{t('first.title')}</h3>
					<p class="text-sm text-pretty text-muted">{t('first.text')}</p>
					<ol class="flex list-decimal flex-col gap-1 pl-5 text-sm text-pretty text-fg">
						<li>{t('first.step1')}</li>
						<li>{t('first.step2')}</li>
						<li>{t('first.step3')}</li>
					</ol>
					<p class="text-[0.8125rem] text-pretty text-muted">{t('first.cost')}</p>
					{#if editing === null}
						<Button variant="primary" class="mt-1 self-start" onclick={() => (editing = 'new')}>
							{t('first.action')}
						</Button>
					{/if}
				</div>
				{#if editing === 'new'}
					<div class="border-t border-line">
						<ProviderForm {config} onsave={saveProvider} oncancel={() => (editing = null)} />
					</div>
				{/if}
			</Card>
		{:else}
			<Card padding="none" class="divide-y divide-line overflow-hidden">
				<div class="px-4 pt-4 pb-3 sm:px-5">
					<h3 class="text-sm leading-5 font-medium text-fg">{t('provider.title')}</h3>
					<p class="text-[0.8125rem] text-muted">{t('provider.hint')}</p>
				</div>
				<R.Root
					value={config.default}
					onValueChange={(v) => void set({ default: v })}
					aria-label={t('provider.title')}
					class="divide-y divide-line"
				>
					{#each config.providers as p (p.id)}
						{#if editing === p.id}
							<ProviderForm
								{config}
								provider={p}
								onsave={saveProvider}
								oncancel={() => (editing = null)}
							/>
						{:else}
							<div class="flex min-h-14 items-center gap-3 px-4 py-2 sm:px-5">
								<R.Item
									value={p.id}
									id="{uid}-{p.id}"
									class="relative size-4 shrink-0 rounded-full border border-line-strong bg-surface shadow-xs before:absolute before:-inset-3 data-[state=checked]:border-[5px] data-[state=checked]:border-accent touch:size-5"
								></R.Item>
								<label for="{uid}-{p.id}" class="min-w-0 flex-1">
									<span class="block truncate text-sm font-medium text-fg">{name(p)}</span>
									<span class="block truncate text-xs text-muted">
										{p.label ? `${kindName(p.kind)}, ` : ''}{model(p)}
									</span>
								</label>
								{#if p.has_key}
									<Badge tone="success" class="max-sm:hidden">{t('provider.key')}</Badge>
								{:else if !p.usable}
									<Badge tone="warning">{t('provider.noKey')}</Badge>
								{/if}
								<div class="flex shrink-0">
									<IconButton
										icon={Pencil}
										size="sm"
										label={t('provider.edit', { name: name(p) })}
										onclick={() => (editing = p.id)}
									/>
									<IconButton
										icon={Trash2}
										size="sm"
										label={t('provider.remove', { name: name(p) })}
										onclick={() => void removeProvider(p)}
									/>
								</div>
							</div>
						{/if}
					{/each}
				</R.Root>
				{#if editing === 'new'}
					<ProviderForm {config} onsave={saveProvider} oncancel={() => (editing = null)} />
				{:else if config.providers.length < config.limits.providers}
					<div class="px-2.5 py-2 sm:px-3.5">
						<Button size="sm" variant="ghost" icon={Plus} onclick={() => (editing = 'new')}>
							{t('provider.add')}
						</Button>
					</div>
				{/if}
			</Card>
		{/if}

		<Card padding="none" class="divide-y divide-line">
			<div class="px-4 py-4 sm:px-5">
				<h3 id="{uid}-write" class="text-sm leading-5 font-medium text-fg">{t('write.title')}</h3>
				<R.Root
					value={config.write_access}
					onValueChange={(v) => void set({ write_access: v as WriteAccess })}
					aria-labelledby="{uid}-write"
					class="mt-2.5 grid gap-2 sm:grid-cols-3"
				>
					{#each WRITE_ACCESS as w (w)}
						<R.Item
							value={w}
							aria-label={t(`write.${w}`)}
							aria-describedby="{uid}-write-{w}"
							class="flex flex-col gap-0.5 rounded-lg border border-line-strong px-3.5 py-2.5 text-left transition-colors hover:bg-hover data-[state=checked]:border-accent data-[state=checked]:bg-accent-soft data-[state=checked]:ring-1 data-[state=checked]:ring-accent"
						>
							<span class="text-sm font-medium text-fg">{t(`write.${w}`)}</span>
							<span
								id="{uid}-write-{w}"
								class="text-[0.8125rem] leading-snug text-pretty text-muted"
							>
								{t(`write.${w}Hint`)}
							</span>
						</R.Item>
					{/each}
				</R.Root>
			</div>
			<div class="px-4 py-4 sm:px-5">
				<Checkbox
					checked={config.wiki_access}
					label={t('wiki.title')}
					description={t('wiki.hint')}
					onchange={(wiki_access) => void set({ wiki_access })}
				/>
			</div>
			<div class="flex flex-col gap-4 px-4 py-4 sm:px-5">
				<Checkbox
					checked={config.web.access}
					label={t('web.title')}
					description="{t('web.hint')} {config.write_access === 'always' ? t('web.after') : ''}"
					onchange={(access) => void set({ web: { access } })}
				/>
				{#if config.web.access}
					{#if config.providers.length && !config.providers.find((p) => p.id === config?.default)?.web}
						<p class="ml-6.5 rounded-lg bg-info-soft px-3.5 py-2 text-[0.8125rem] text-info-text">
							{t('web.unavailable')}
						</p>
					{/if}
					<div class="flex flex-col gap-4 pl-6.5">
						<div class="flex flex-wrap gap-x-4 gap-y-3">
							<Select
								class="w-40"
								label={t('web.max')}
								value={config.web.max_searches}
								items={searches}
								onchange={(max_searches) => void set({ web: { max_searches } })}
							/>
							<Select
								class="w-40"
								label={t('web.pages')}
								value={config.web.max_pages}
								items={pages}
								onchange={(max_pages) => void set({ web: { max_pages } })}
							/>
							<Select
								class="w-full sm:w-88"
								label={t('web.length')}
								value={config.web.page_tokens}
								items={lengths}
								onchange={(page_tokens) => void set({ web: { page_tokens } })}
							/>
						</div>
						<p class="-mt-2 max-w-prose text-[0.8125rem] leading-5 text-pretty text-muted">
							{t('web.lengthHint')}
						</p>
						<div class="flex flex-col gap-2">
							<span class="text-[0.8125rem] leading-5 font-medium text-fg">{t('web.sites')}</span>
							<SegmentedControl
								class="self-start"
								label={t('web.sites')}
								bind:value={sites}
								options={(['all', 'allowed', 'blocked'] as const).map((v) => ({
									value: v,
									label: t(`web.sites.${v}`)
								}))}
								onchange={(v) => v === 'all' && domainsChanged && void saveDomains()}
							/>
							{#if sites !== 'all'}
								<Textarea
									aria-label={t(`web.sites.${sites}`)}
									hint={t('web.domains')}
									bind:value={domains}
									rows={3}
									spellcheck="false"
								/>
								{#if domainsChanged && domainList.length}
									<Button
										size="sm"
										variant="primary"
										class="self-end"
										loading={saving}
										onclick={() => void saveDomains()}
									>
										{t('form.save')}
									</Button>
								{/if}
							{/if}
						</div>
					</div>
				{/if}
			</div>
			<SettingRow title={t('limit.title')} hint={t('limit.hint')} for="{uid}-limit">
				<form
					class="flex items-start gap-2"
					onsubmit={(e) => {
						e.preventDefault();
						if (!limitBad) void saveText({ daily_limit: limitValue });
					}}
				>
					<Input
						id="{uid}-limit"
						class="flex-1"
						inputmode="numeric"
						autocomplete="off"
						bind:value={limit}
						error={limitBad ? t('limit.bad') : null}
						hint={t('limit.today', { n: tokens(config.usage.tokens, i18n.tag) })}
					/>
					<Button
						type="submit"
						disabled={limitBad || limitValue === config.daily_limit}
						loading={saving}
					>
						{t('form.save')}
					</Button>
				</form>
			</SettingRow>
			<div class="px-4 py-4 sm:px-5">
				<Switch
					checked={config.shared_notes}
					label={t('sharedNotes.title')}
					description={t('sharedNotes.hint')}
					onchange={(shared_notes) => void set({ shared_notes })}
				/>
			</div>
			<form
				class="flex flex-col gap-3 px-4 py-4 sm:px-5"
				onsubmit={(e) => {
					e.preventDefault();
					void saveText({ shared_instructions: instructions.trim() });
				}}
			>
				<Textarea
					label={t('instructions.title')}
					hint={t('instructions.hint')}
					placeholder={t('instructions.example')}
					bind:value={instructions}
					maxlength={config.limits.instructions}
				/>
				{#if instructions.trim() !== config.shared_instructions}
					<Button type="submit" size="sm" variant="primary" class="self-end" loading={saving}>
						{t('form.save')}
					</Button>
				{/if}
			</form>
		</Card>
		{#if config.prices_date}
			<p class="px-1 text-xs text-pretty text-subtle">
				{t('prices.date', {
					date: formatDate(config.prices_date),
					defaults: formatDate(config.defaults_date || config.prices_date)
				})}
			</p>
		{/if}
	{/if}
</SettingsSection>
