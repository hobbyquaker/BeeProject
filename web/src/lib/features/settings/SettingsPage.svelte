<script lang="ts">
	/**
	 * The person's own settings (item 67), one page of sections: a new topic is a component of its
	 * own, added here. `/settings#notifications` leads straight to a section.
	 */
	import { Check } from '@lucide/svelte';
	import { onMount, type Component } from 'svelte';
	import { page } from '$app/state';
	import { Card, ErrorState, PageHeader, Skeleton } from '$lib/components/ui';
	import { inPhoneFrame } from '$lib/features/mobile/phone.svelte';
	import { assistant } from '$lib/features/assistant';
	import { session } from '$lib/stores/session.svelte';
	import { stayAt } from '$lib/utils/stayAt';
	import AssistantAdminSection from './AssistantAdminSection.svelte';
	import AssistantSection from './AssistantSection.svelte';
	import LookSection from './LookSection.svelte';
	import { t } from './messages';
	import NotificationSection from './NotificationSection.svelte';
	import ProfileSection from './ProfileSection.svelte';
	import ProjectsSection from './ProjectsSection.svelte';
	import SessionSection from './SessionSection.svelte';
	import { settings } from './settings.svelte';

	const onPhone = inPhoneFrame();
	const sections: { id: string; content: Component; show?: () => boolean }[] = [
		{ id: 'assistant', content: AssistantSection, show: () => assistant.ready },
		{ id: 'projects', content: ProjectsSection },
		{ id: 'sessions', content: SessionSection },
		{
			id: 'assistant-admin',
			content: AssistantAdminSection,
			show: () => session.user?.admin === true
		}
	];

	// Another device may have changed something since.
	onMount(() => void settings.load());

	/** "Saved" for a moment after each change. */
	let saved = $state(false);
	const before = settings.saves;
	$effect(() => {
		if (settings.saves === before) return;
		saved = true;
		const timer = setTimeout(() => (saved = false), 2500);
		return () => clearTimeout(timer);
	});

	// A link to a section.
	const linked = $derived(page.url.hash.slice(1));
	$effect(() => {
		const id = linked;
		if (id) return stayAt(() => document.getElementById(id));
	});
</script>

<svelte:head><title>{t('title')} · BeeProject</title></svelte:head>

{#snippet savedNote()}
	<span role="status" class="min-w-0">
		{#if saved}
			<span
				class="inline-flex animate-fade-in items-center gap-1.5 text-[0.8125rem] font-medium text-success-text"
			>
				<Check size={14} strokeWidth={2.5} aria-hidden="true" />{t('saved')}
			</span>
		{/if}
	</span>
{/snippet}

<div class="mx-auto w-full max-w-3xl pb-16">
	<!-- On the phone the bar above names the page. -->
	<div class={onPhone ? 'h-4' : 'sticky top-0 z-20 bg-canvas'}>
		{#if onPhone}
			<h1 class="sr-only">{t('title')}</h1>
			<div
				class="fixed inset-x-0 bottom-[calc(var(--safe-bottom)+4.25rem)] z-30 flex justify-center {saved
					? ''
					: 'pointer-events-none'}"
			>
				<div class={saved ? 'rounded-full border border-line bg-raised px-3 py-1 shadow-md' : ''}>
					{@render savedNote()}
				</div>
			</div>
		{:else}
			<PageHeader title={t('title')} description={t('hint')} aside={savedNote} />
		{/if}
	</div>
	<div class="flex flex-col gap-10 px-4 pt-2 sm:px-6 lg:px-8">
		<div id="profile" class="scroll-mt-24"><ProfileSection /></div>
		<div id="look" class="scroll-mt-24"><LookSection /></div>
		<div id="notifications" class="flex scroll-mt-24 flex-col gap-10">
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
		</div>
		{#each sections.filter((s) => s.show?.() ?? true) as s (s.id)}
			<div id={s.id} class="scroll-mt-24"><s.content /></div>
		{/each}
	</div>
</div>
