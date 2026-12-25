<script lang="ts">
	/** Theme (this device), language and time zone (the account). */
	import { Button, Card, SegmentedControl } from '$lib/components/ui';
	import SettingsSection from '$lib/components/settings/SettingsSection.svelte';
	import { i18n, LOCALE_NAMES, LOCALES, t as core } from '$lib/i18n/index.svelte';
	import { theme } from '$lib/stores/theme.svelte';
	import { t } from './messages';
	import { browserTimezone, zoneCity, zoneName } from './schedule';
	import SettingRow from '$lib/components/settings/SettingRow.svelte';
	import { setLocale, settings } from './settings.svelte';
	import TimezoneField from './TimezoneField.svelte';

	const uid = $props.id();
	const mine = $derived(settings.value);
	const device = browserTimezone();
	/** Same clock, other city (Berlin and Paris): nothing to ask. */
	const elsewhere = $derived(
		device &&
			mine?.timezone &&
			device !== mine.timezone &&
			zoneName(device) !== zoneName(mine.timezone)
			? device
			: null
	);
	const mailLocale = $derived(mine?.locale && mine.locale !== i18n.locale ? mine.locale : null);
</script>

<SettingsSection title={t('look.title')}>
	<Card padding="none" class="divide-y divide-line">
		<SettingRow title={t('look.theme')} hint={t('look.themeHint')}>
			<SegmentedControl
				class="grid! w-full grid-cols-3 [&>*]:justify-center"
				label={core('user.theme')}
				value={theme.preference}
				options={[
					{ value: 'system', label: core('user.theme.system') },
					{ value: 'light', label: core('user.theme.light') },
					{ value: 'dark', label: core('user.theme.dark') }
				]}
				onchange={(v) => theme.set(v)}
			/>
		</SettingRow>
		<SettingRow
			title={t('look.language')}
			hint={mailLocale
				? t('look.mailLanguage', { language: LOCALE_NAMES[mailLocale] })
				: t('look.languageHint')}
		>
			{#snippet more()}
				{#if mailLocale}
					<Button size="sm" class="mt-2" onclick={() => setLocale(i18n.locale)}>
						{t('look.mailLanguageFix', { language: LOCALE_NAMES[i18n.locale] })}
					</Button>
				{/if}
			{/snippet}
			<SegmentedControl
				class="grid! w-full grid-cols-2 [&>*]:justify-center"
				label={core('user.language')}
				value={i18n.locale}
				options={LOCALES.map((l) => ({ value: l, label: LOCALE_NAMES[l] }))}
				onchange={(v) => setLocale(v)}
			/>
		</SettingRow>
		{#if mine}
			<SettingRow title={t('look.timezone')} hint={t('look.timezoneHint')} for="{uid}-zone">
				{#snippet more()}
					{#if elsewhere}
						<p class="mt-2 text-[0.8125rem] text-muted">
							{t('look.timezoneDevice', { zone: zoneCity(elsewhere) })}
						</p>
						<Button
							size="sm"
							class="mt-1.5"
							onclick={() => void settings.update({ timezone: elsewhere })}
						>
							{t('look.timezoneFix')}
						</Button>
					{/if}
				{/snippet}
				<TimezoneField
					id="{uid}-zone"
					label={t('look.timezone')}
					value={mine.timezone}
					onchange={(timezone) => void settings.update({ timezone })}
				/>
			</SettingRow>
		{/if}
	</Card>
</SettingsSection>
