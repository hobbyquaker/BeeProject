<script lang="ts">
	import { LogOut, MonitorX } from '@lucide/svelte';
	import { signOut, signOutEverywhere } from '$lib/components/shell/sign-out';
	import { Button, Card } from '$lib/components/ui';
	import SettingsSection from '$lib/components/settings/SettingsSection.svelte';
	import { t as core } from '$lib/i18n/index.svelte';
	import { t } from './messages';
	import SettingRow from '$lib/components/settings/SettingRow.svelte';
</script>

<SettingsSection title={t('sessions.title')}>
	<Card padding="none" class="divide-y divide-line">
		<SettingRow title={t('sessions.here')} hint={t('sessions.hereHint')}>
			<Button block icon={LogOut} onclick={() => void signOut()}>{core('user.signOut')}</Button>
		</SettingRow>
		<SettingRow title={t('sessions.all')} hint={t('sessions.allHint')}>
			<Button block icon={MonitorX} onclick={() => void signOutEverywhere()}>
				{core('user.signOutAll')}
			</Button>
		</SettingRow>
	</Card>
</SettingsSection>
