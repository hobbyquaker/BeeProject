<script lang="ts">
	/** What this installation is: nothing to change here, all of it is set on the server. */
	import type { Instance } from '$lib/api';
	import SettingsSection from '$lib/components/settings/SettingsSection.svelte';
	import { Card } from '$lib/components/ui';
	import { LOCALE_NAMES, type Locale } from '$lib/i18n/index.svelte';
	import Fact from './Fact.svelte';
	import { t } from './messages';

	let { instance }: { instance: Instance } = $props();
	const language = $derived(
		LOCALE_NAMES[instance.default_locale as Locale] ?? instance.default_locale
	);
</script>

<SettingsSection title={t('instance.title')} description={t('instance.hint')}>
	<Card padding="none">
		<dl class="divide-y divide-line">
			<Fact term={t('instance.version')}>{instance.version}</Fact>
			<Fact term={t('instance.address')}>{instance.base_url}</Fact>
			<Fact term={t('instance.signIn')}>
				{instance.sign_in || t('instance.signInNone')}
				{#if instance.dev_auth}
					<p class="text-[0.8125rem] leading-5 text-pretty text-warning-text">
						{t('instance.devAuth')}
					</p>
				{/if}
			</Fact>
			<Fact term={t('instance.admins')} hint={t('instance.adminsHint')}>
				{#each instance.admins as admin (admin)}<span class="block">{admin}</span>{/each}
			</Fact>
			<Fact term={t('instance.people')}>{instance.users}</Fact>
			<Fact term={t('instance.projects')} hint={t('instance.projectsHint')}>
				{instance.projects}
			</Fact>
			<Fact term={t('instance.defaults')} hint={t('instance.defaultsHint')}>
				{language}, {instance.default_timezone}
			</Fact>
			<Fact term={t('instance.upload')}>
				{t('instance.uploadValue', { count: instance.max_upload_mb })}
			</Fact>
			<Fact term={t('instance.mirror')}>
				{t(instance.wiki_mirror ? 'instance.yes' : 'instance.no')}
			</Fact>
		</dl>
	</Card>
</SettingsSection>
