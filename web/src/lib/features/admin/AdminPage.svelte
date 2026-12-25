<script lang="ts">
	/**
	 * The administration (`/admin`, D-40): what applies to the whole instance. The server refuses
	 * everybody who is not an admin; whoever comes here by a link is told so.
	 */
	import { House, Mail, Server, Sparkles } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api, type Instance } from '$lib/api';
	import { sectionOf } from '$lib/components/settings/sections';
	import SettingsLayout from '$lib/components/settings/SettingsLayout.svelte';
	import { Button, Card, EmptyState, ErrorState, Skeleton } from '$lib/components/ui';
	import { inPhoneFrame } from '$lib/features/mobile/phone.svelte';
	import { settings } from '$lib/features/settings';
	import { t as assistantText } from '$lib/features/settings/assistant-messages';
	import { session } from '$lib/stores/session.svelte';
	import AssistantAdminSection from './AssistantAdminSection.svelte';
	import InstanceFacts from './InstanceFacts.svelte';
	import MailStatus from './MailStatus.svelte';
	import { t } from './messages';

	const onPhone = inPhoneFrame();
	const allowed = $derived(session.user?.admin === true);
	const sections = $derived([
		{ id: 'assistant', label: assistantText('admin.title'), icon: Sparkles },
		{ id: 'mail', label: t('mail.title'), icon: Mail },
		{ id: 'instance', label: t('instance.title'), icon: Server }
	] as const);
	const section = $derived(
		sectionOf(
			page.url,
			sections.map((s) => s.id)
		)
	);

	let instance = $state.raw<Instance | null>(null);
	let error = $state.raw<unknown>(null);
	async function load() {
		error = null;
		try {
			instance = await api.instance();
		} catch (e) {
			error = e;
		}
	}
	// Looked up again whenever one comes to these sections: the mail queue moves.
	$effect(() => {
		if (allowed && section !== 'assistant') void load();
	});
</script>

<svelte:head><title>{t('title')} · BeeProject</title></svelte:head>

{#if !allowed}
	<EmptyState title={t('denied.title')} description={t('denied.text')} class="py-16">
		<Button variant="primary" href="/settings">{t('denied.action')}</Button>
	</EmptyState>
{:else}
	<SettingsLayout
		title={t('title')}
		scope={t('scope')}
		scopeIcon={House}
		{sections}
		{section}
		saves={settings.saves}
		named={onPhone}
	>
		{#if section === 'assistant'}
			<AssistantAdminSection />
		{:else if instance && section === 'mail'}
			<MailStatus mail={instance.mail} onsent={load} />
		{:else if instance}
			<InstanceFacts {instance} />
		{:else if error}
			<Card><ErrorState {error} size="sm" onretry={load} /></Card>
		{:else}
			<Skeleton class="h-72 w-full rounded-xl" />
		{/if}
	</SettingsLayout>
{/if}
