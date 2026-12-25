<script lang="ts">
	/**
	 * The person's own settings (item 67): only what applies to them alone. A project's are under
	 * `/p/{key}/settings`, the instance's under `/admin`.
	 */
	import {
		Bell,
		CalendarDays,
		CircleUserRound,
		Sparkles,
		SunMoon,
		UserRound
	} from '@lucide/svelte';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { sectionOf } from '$lib/components/settings/sections';
	import SettingsLayout, {
		type SettingsNavItem
	} from '$lib/components/settings/SettingsLayout.svelte';
	import { Card, ErrorState, Skeleton } from '$lib/components/ui';
	import { assistant } from '$lib/features/assistant';
	import { inPhoneFrame } from '$lib/features/mobile/phone.svelte';
	import { t as assistantText } from './assistant-messages';
	import AssistantSection from './AssistantSection.svelte';
	import { t as calendarText } from './calendar-messages';
	import CalendarSection from './CalendarSection.svelte';
	import LookSection from './LookSection.svelte';
	import { t } from './messages';
	import NotificationSection from './NotificationSection.svelte';
	import ProfileSection from './ProfileSection.svelte';
	import ProjectsSection from './ProjectsSection.svelte';
	import SessionSection from './SessionSection.svelte';
	import { settings } from './settings.svelte';

	type Section = 'profile' | 'look' | 'notifications' | 'calendar' | 'assistant';
	const onPhone = inPhoneFrame();

	/** Shown while there is an assistant; a link to its section waits until that is known. */
	const withAssistant = $derived(
		assistant.ready || (assistant.status === null && page.url.hash === '#assistant')
	);
	const sections = $derived<SettingsNavItem<Section>[]>([
		{ id: 'profile', label: t('nav.profile'), icon: CircleUserRound },
		{ id: 'look', label: t('look.title'), icon: SunMoon },
		{ id: 'notifications', label: t('notify.title'), icon: Bell },
		{ id: 'calendar', label: calendarText('title'), icon: CalendarDays },
		...(withAssistant
			? [{ id: 'assistant' as const, label: assistantText('mine.title'), icon: Sparkles }]
			: [])
	]);
	const section = $derived(
		sectionOf(
			page.url,
			sections.map((s) => s.id),
			{ sessions: 'profile', projects: 'notifications' }
		)
	);

	// It was a section of this page until the administration got one of its own.
	$effect(() => {
		if (page.url.hash === '#assistant-admin') void goto('/admin#assistant', { replace: true });
	});

	// Another device may have changed something since.
	onMount(() => void settings.load());
</script>

<svelte:head><title>{t('title')} · BeeProject</title></svelte:head>

<SettingsLayout
	title={t('title')}
	scope={t('scope')}
	scopeIcon={UserRound}
	{sections}
	{section}
	saves={settings.saves}
	named={onPhone}
>
	{#if section === 'profile'}
		<ProfileSection />
		<SessionSection />
	{:else if section === 'look'}
		<LookSection />
	{:else if section === 'notifications'}
		{#if settings.value}
			<NotificationSection mine={settings.value} />
		{:else if settings.error}
			<Card>
				<ErrorState error={settings.error} size="sm" onretry={() => void settings.load()} />
			</Card>
		{:else}
			<div class="flex flex-col gap-3" aria-busy="true">
				<Skeleton class="h-5 w-48" />
				<Skeleton class="h-72 w-full rounded-xl" />
			</div>
		{/if}
		<ProjectsSection />
	{:else if section === 'calendar'}
		<CalendarSection />
	{:else}
		<AssistantSection />
	{/if}
</SettingsLayout>
