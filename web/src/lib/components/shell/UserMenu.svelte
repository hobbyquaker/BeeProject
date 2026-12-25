<script lang="ts">
	import {
		CircleQuestionMark,
		CircleUserRound,
		CodeXml,
		Languages,
		LogOut,
		Monitor,
		MonitorX,
		Moon,
		Scale,
		Settings,
		ShieldUser,
		SlidersHorizontal,
		Sun
	} from '@lucide/svelte';
	import { page } from '$app/state';
	import { Avatar, Menu, MenuItem, MenuRadioGroup, MenuSeparator } from '$lib/components/ui';
	import { t as adminMessages } from '$lib/features/admin/messages';
	import { t as helpMessages } from '$lib/features/help/messages';
	import { profile, profileMessages } from '$lib/features/profile';
	import { setLocale, settingsMessages } from '$lib/features/settings';
	import { i18n, LOCALE_NAMES, LOCALES, t, type Locale } from '$lib/i18n/index.svelte';
	import { instance } from '$lib/stores/instance.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { theme, type ThemePreference } from '$lib/stores/theme.svelte';
	import { projectHref, projectKeyIn } from './nav';
	import { signOut, signOutEverywhere } from './sign-out';

	const user = $derived(session.user);
	const projectKey = $derived(projectKeyIn(page.url.pathname));
</script>

{#if user}
	<Menu align="end" class="w-60">
		{#snippet trigger(props)}
			<button
				{...props}
				type="button"
				class="inline-flex size-9 shrink-0 items-center justify-center rounded-full ring-2 ring-transparent transition-shadow hover:ring-line-strong data-[state=open]:ring-accent touch:size-11"
				aria-label={t('topbar.account')}
			>
				<Avatar {user} size="md" />
			</button>
		{/snippet}
		<div class="flex items-center gap-3 px-2 py-2">
			<Avatar {user} size="lg" />
			<div class="min-w-0">
				<p class="truncate text-sm font-semibold text-fg">{user.name}</p>
				<p class="truncate text-xs text-muted">{user.email}</p>
			</div>
		</div>
		<MenuSeparator />
		<MenuItem icon={CircleUserRound} onselect={() => profile.open()}>
			{profileMessages('menu')}
		</MenuItem>
		<MenuItem icon={Settings} href="/settings">{settingsMessages('title')}</MenuItem>
		{#if projectKey}
			<MenuItem icon={SlidersHorizontal} href={projectHref(projectKey, 'settings')}>
				{t('nav.settings')}
			</MenuItem>
		{/if}
		{#if user.admin}
			<MenuItem icon={ShieldUser} href="/admin">{adminMessages('title')}</MenuItem>
		{/if}
		<MenuSeparator />
		<MenuRadioGroup
			label={t('user.theme')}
			value={theme.preference}
			onchange={(v: ThemePreference) => theme.set(v)}
			options={[
				{ value: 'system', label: t('user.theme.system'), icon: Monitor },
				{ value: 'light', label: t('user.theme.light'), icon: Sun },
				{ value: 'dark', label: t('user.theme.dark'), icon: Moon }
			]}
		/>
		<MenuSeparator />
		<MenuRadioGroup
			label={t('user.language')}
			value={i18n.locale}
			onchange={(v: Locale) => setLocale(v)}
			options={LOCALES.map((l) => ({ value: l, label: LOCALE_NAMES[l], icon: Languages }))}
		/>
		<MenuSeparator />
		<MenuItem icon={CircleQuestionMark} href="/help">{helpMessages('title')}</MenuItem>
		{#if instance.sourceUrl}
			<MenuItem icon={CodeXml} href={instance.sourceUrl} external>{t('user.source')}</MenuItem>
		{/if}
		<MenuItem icon={Scale} href="/licenses">{t('user.licenses')}</MenuItem>
		<MenuSeparator />
		<MenuItem icon={LogOut} onselect={signOut}>{t('user.signOut')}</MenuItem>
		<MenuItem icon={MonitorX} onselect={signOutEverywhere}>{t('user.signOutAll')}</MenuItem>
	</Menu>
{/if}
