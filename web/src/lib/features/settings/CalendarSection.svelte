<script lang="ts">
	/** The calendar subscription: one link, and what the calendar behind it shows. */
	import { CalendarPlus, Copy, Link, RefreshCw } from '@lucide/svelte';
	import { onMount } from 'svelte';
	import SettingRow from '$lib/components/settings/SettingRow.svelte';
	import SettingsSection from '$lib/components/settings/SettingsSection.svelte';
	import { Button, Card, confirm, ErrorState, Input, Skeleton, Switch } from '$lib/components/ui';
	import { onWake } from '$lib/features/mobile/device.svelte';
	import { copyText } from '$lib/features/shopping/browser';
	import { formatRelative } from '$lib/i18n/format';
	import { toast } from '$lib/stores/toasts.svelte';
	import { t } from './calendar-messages';
	import { calendar, takesWebcal, webcal } from './calendar.svelte';

	onMount(() => {
		void calendar.load();
		// Back from the calendar app: it has fetched the link by now.
		return onWake(() => void calendar.load());
	});

	const feed = $derived(calendar.feed);
	const url = $derived(calendar.url);
	const direct = takesWebcal();
	let field = $state<HTMLInputElement | null>(null);
	let busy = $state(false);

	async function create() {
		busy = true;
		await calendar.create();
		busy = false;
	}
	async function renew() {
		if (await confirm({ title: t('renewTitle'), body: t('renewBody'), confirmLabel: t('renew') }))
			await create();
	}
	async function off() {
		if (
			await confirm({
				title: t('offTitle'),
				body: t('offBody'),
				confirmLabel: t('off'),
				danger: true
			})
		)
			await calendar.remove();
	}
	async function copy() {
		if (!url) return;
		if (await copyText(url)) toast.success(t('copied'));
		else {
			toast.info(t('copyFailed'));
			field?.select();
		}
	}
</script>

<SettingsSection title={t('title')} description={t('hint')}>
	{#if !calendar.loaded}
		{#if calendar.error}
			<Card>
				<ErrorState error={calendar.error} size="sm" onretry={() => void calendar.load()} />
			</Card>
		{:else}
			<Skeleton class="h-24 w-full rounded-xl" />
		{/if}
	{:else if !feed}
		<Card padding="none">
			<SettingRow title={t('link')} hint={t('createHint')}>
				<Button block variant="primary" icon={Link} loading={busy} onclick={create}>
					{t('create')}
				</Button>
			</SettingRow>
		</Card>
	{:else}
		<Card padding="none" class="divide-y divide-line">
			{#if url}
				<div class="flex flex-col gap-3 px-4 py-4 sm:px-5">
					<Input
						bind:ref={field}
						label={t('link')}
						value={url}
						readonly
						hint={t('secret')}
						onfocus={(e) => e.currentTarget.select()}
					/>
					<div class="flex flex-col gap-2 sm:flex-row">
						{#if direct}
							<Button variant="primary" icon={CalendarPlus} href={webcal(url)}>
								{t('subscribe')}
							</Button>
						{/if}
						<Button variant={direct ? 'secondary' : 'primary'} icon={Copy} onclick={copy}>
							{t('copy')}
						</Button>
					</div>
					<p class="text-[0.8125rem] leading-5 text-pretty text-muted">{t('how')}</p>
				</div>
			{/if}
			<SettingRow
				title={t('active')}
				hint="{feed.last_used_at
					? t('used', { when: formatRelative(feed.last_used_at) })
					: t('never')} {t('renewHint')}"
			>
				<div class="grid grid-cols-2 gap-2">
					<Button icon={RefreshCw} loading={busy} onclick={renew}>{t('renew')}</Button>
					<Button variant="ghost" onclick={off}>{t('off')}</Button>
				</div>
			</SettingRow>
			<fieldset class="flex flex-col gap-4 px-4 py-4 sm:px-5">
				<legend class="contents">
					<span class="text-sm leading-5 font-medium text-fg">{t('contents')}</span>
				</legend>
				<Switch
					checked={feed.all_tasks}
					label={t('all')}
					description={t('allHint')}
					onchange={(all_tasks) => void calendar.update({ all_tasks })}
				/>
				<Switch
					checked={feed.appointments}
					label={t('appointments')}
					onchange={(appointments) => void calendar.update({ appointments })}
				/>
				<Switch
					checked={feed.target_dates}
					label={t('targets')}
					onchange={(target_dates) => void calendar.update({ target_dates })}
				/>
				<p class="text-[0.8125rem] leading-5 text-pretty text-muted">{t('delay')}</p>
			</fieldset>
		</Card>
	{/if}
</SettingsSection>
