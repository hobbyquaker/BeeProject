<script lang="ts">
	/** Which news comes by e-mail, how it is bundled, and the summary. */
	import {
		CalendarClock,
		CircleCheck,
		Hourglass,
		ListTodo,
		MailX,
		Newspaper,
		Send,
		ShoppingCart,
		TriangleAlert
	} from '@lucide/svelte';
	import {
		api,
		EMAIL_DELAYS,
		isApiError,
		NOTIFICATION_KINDS,
		type DigestInterval,
		type UserSettings
	} from '$lib/api';
	import { Button, Card, SegmentedControl, Select, Switch } from '$lib/components/ui';
	import SettingsSection from '$lib/features/projects/settings/SettingsSection.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { t } from './messages';
	import { clock, digestSentence, digestTimes, weekdayName } from './schedule';
	import DigestPreview from './DigestPreview.svelte';
	import SettingRow from './SettingRow.svelte';
	import { settings } from './settings.svelte';

	let { mine }: { mine: UserSettings } = $props();

	const possible = $derived(mine.mail_available && !!mine.email);
	const on = $derived(possible && mine.email_enabled);

	function duration(minutes: number): string {
		return minutes >= 60 && minutes % 60 === 0
			? t('delay.hours', { count: minutes / 60 })
			: t('delay.minutes', { count: minutes });
	}
	const delays = $derived(
		[...new Set([...EMAIL_DELAYS, mine.email_delay_minutes])]
			.sort((a, b) => a - b)
			.map((m) => ({ value: m, label: m === 0 ? t('delay.0') : duration(m) }))
	);

	let sending = $state(false);
	let result = $state.raw<{ ok: boolean; text: string } | null>(null);
	async function test() {
		sending = true;
		result = null;
		try {
			await api.settings.testMail();
			result = { ok: true, text: t('mail.testSent', { email: mine.email }) };
		} catch (e) {
			const status = isApiError(e) ? e.status : 0;
			const why =
				status === 429
					? t('mail.testSoon')
					: status === 502
						? t('mail.testServer')
						: errorMessage(e);
			result = { ok: false, text: status === 429 ? why : `${t('mail.testFailed')} ${why}` };
		} finally {
			sending = false;
		}
	}

	const contents = [
		{ icon: ListTodo, text: 'digest.next' },
		{ icon: CalendarClock, text: 'digest.due' },
		{ icon: Hourglass, text: 'digest.waiting' },
		{ icon: ShoppingCart, text: 'digest.open' },
		{ icon: Newspaper, text: 'digest.news' }
	] as const;
</script>

<SettingsSection
	title={t('notify.title')}
	description="{t('notify.hint')} {possible ? t('notify.default') : ''}"
>
	{#if !possible}
		<p
			class="flex items-start gap-2.5 rounded-lg bg-info-soft px-3.5 py-2.5 text-sm text-info-text"
		>
			<MailX size={16} class="mt-0.5 shrink-0" aria-hidden="true" />
			{t(mine.mail_available ? 'mail.noAddress' : 'mail.unavailable')}
		</p>
	{/if}
	<Card padding="none" class="divide-y divide-line">
		<div class="px-4 py-4 sm:px-5">
			<div class="flex flex-wrap items-center justify-between gap-3">
				<Switch
					checked={mine.email_enabled}
					disabled={!possible}
					label={t('mail.enabled')}
					description={mine.email_enabled
						? mine.email
							? t('mail.to', { email: mine.email })
							: undefined
						: t('mail.off')}
					onchange={(email_enabled) => void settings.update({ email_enabled })}
				/>
				<Button size="sm" icon={Send} loading={sending} disabled={!possible} onclick={test}>
					{t('mail.test')}
				</Button>
			</div>
			<div role="status">
				{#if result}
					{const Icon = $derived(result.ok ? CircleCheck : TriangleAlert)}
					<p
						class="mt-3 flex items-start gap-2 text-[0.8125rem] leading-5 {result.ok
							? 'text-success-text'
							: 'text-danger-text'}"
					>
						<Icon size={15} class="mt-0.5 shrink-0" aria-hidden="true" />
						{result.text}
					</p>
				{/if}
			</div>
		</div>
		<SettingRow
			title={t('delay.title')}
			hint={mine.email_delay_minutes === 0
				? t('delay.hint0')
				: t('delay.hint', { time: duration(mine.email_delay_minutes) })}
			dimmed={!on}
		>
			<Select
				aria-label={t('delay.title')}
				value={mine.email_delay_minutes}
				items={delays}
				disabled={!on}
				onchange={(email_delay_minutes) => void settings.update({ email_delay_minutes })}
			/>
		</SettingRow>
		<fieldset class="flex flex-col gap-4 px-4 py-4 sm:px-5">
			<legend class="contents">
				<span class="text-sm leading-5 font-medium text-fg {on ? '' : 'opacity-55'}">
					{t('kinds.title')}
				</span>
			</legend>
			{#each NOTIFICATION_KINDS as kind (kind)}
				<Switch
					checked={mine.email_kinds[kind]}
					disabled={!on}
					label={t(`kind.${kind}`)}
					description={kind === 'changed' ? t('kind.changedHint') : undefined}
					onchange={(v) =>
						void settings.update({ email_kinds: { ...mine.email_kinds, [kind]: v } })}
				/>
			{/each}
		</fieldset>
	</Card>
</SettingsSection>

<SettingsSection title={t('digest.title')} description={t('digest.hint')}>
	<Card padding="none" class="divide-y divide-line">
		<SettingRow title={t('digest.how')} dimmed={!on}>
			<SegmentedControl
				class="grid! w-full grid-cols-3 [&>*]:justify-center"
				label={t('digest.how')}
				value={mine.digest}
				disabled={!on}
				options={(['off', 'daily', 'weekly'] as const).map((v) => ({
					value: v,
					label: t(`digest.${v}`)
				}))}
				onchange={(digest: DigestInterval) => void settings.update({ digest })}
			/>
		</SettingRow>
		{#if mine.digest !== 'off'}
			<div class="flex flex-col gap-3 px-4 py-4 sm:px-5">
				<div class="grid grid-cols-2 gap-3 sm:flex">
					{#if mine.digest === 'weekly'}
						<Select
							class="sm:w-44"
							label={t('digest.weekday')}
							value={mine.digest_weekday}
							items={[1, 2, 3, 4, 5, 6, 7].map((d) => ({ value: d, label: weekdayName(d) }))}
							disabled={!on}
							onchange={(digest_weekday) => void settings.update({ digest_weekday })}
						/>
					{/if}
					<Select
						class="sm:w-36"
						label={t('digest.time')}
						value={mine.digest_time}
						items={digestTimes(mine.digest_time).map((v) => ({ value: v, label: clock(v) }))}
						disabled={!on}
						onchange={(digest_time) => void settings.update({ digest_time })}
					/>
				</div>
				{#if on}
					<p class="text-sm font-medium text-fg" role="status">{digestSentence(mine)}</p>
				{/if}
			</div>
		{/if}
		<div class="px-4 py-4 sm:px-5 {on ? '' : 'opacity-55'}">
			<h3 class="text-sm leading-5 font-medium text-fg">{t('digest.contains')}</h3>
			<ul class="mt-2.5 flex flex-col gap-2 text-[0.8125rem] leading-5 text-muted">
				{#each contents as c (c.text)}
					<li class="flex gap-2.5">
						<c.icon size={15} class="mt-0.5 shrink-0 text-subtle" aria-hidden="true" />
						{t(c.text)}
					</li>
				{/each}
			</ul>
			<p class="mt-3 text-[0.8125rem] text-muted">{t('digest.empty')}</p>
			{#if on}<DigestPreview digest={mine.digest === 'daily' ? 'daily' : 'weekly'} />{/if}
		</div>
	</Card>
</SettingsSection>
