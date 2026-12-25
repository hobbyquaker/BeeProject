<script lang="ts">
	/** "Mehr": the notifications, the settings, and everything about the app itself. */
	import {
		Bell,
		ChevronRight,
		CircleQuestionMark,
		CodeXml,
		Download,
		Eye,
		LayoutGrid,
		LogOut,
		Monitor,
		MonitorX,
		Plus,
		Scale,
		Settings,
		ShieldUser,
		SlidersHorizontal
	} from '@lucide/svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ALL, settingsItem } from '$lib/components/shell';
	import { signOut, signOutEverywhere } from '$lib/components/shell/sign-out';
	import {
		Avatar,
		CountBadge,
		type IconComponent,
		SegmentedControl,
		Switch
	} from '$lib/components/ui';
	import { t as adminMessages } from '$lib/features/admin/messages';
	import { t as helpMessages } from '$lib/features/help/messages';
	import { profile, profileMessages } from '$lib/features/profile';
	import { newProject } from '$lib/features/projects/new-project.svelte';
	import { setLocale, settingsMessages } from '$lib/features/settings';
	import { watchMessages, watchProject } from '$lib/features/watch';
	import { i18n, LOCALE_NAMES, LOCALES, t as core } from '$lib/i18n/index.svelte';
	import { instance } from '$lib/stores/instance.svelte';
	import { projects } from '$lib/stores/projects.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { theme } from '$lib/stores/theme.svelte';
	import { viewport } from '$lib/stores/viewport.svelte';
	import { install } from './device.svelte';
	import { notifications } from '$lib/features/notifications/notifications.svelte';
	import { toDesktop } from './layout';
	import { t } from './messages';
	import { phone } from './phone.svelte';

	/** Without a project only the part about the app; `ALL` for all of them. */
	let { projectKey = null }: { projectKey?: string | null } = $props();

	const project = $derived(projectKey ? projects.byKey(projectKey) : undefined);

	let howTo = $state(false);

	function toDesktopView() {
		phone.desktopChosen = true;
		void goto(toDesktop(page.url) ?? '/');
	}
</script>

<svelte:head><title>{t('more.title')} · BeeProject</title></svelte:head>

{#snippet face(Icon: IconComponent, label: string, hint: string | null, badge: number, go: boolean)}
	<span
		class="flex size-9 shrink-0 items-center justify-center rounded-lg bg-sunken text-muted"
		aria-hidden="true"
	>
		<Icon size={19} strokeWidth={1.9} />
	</span>
	<span class="min-w-0 flex-1 py-2">
		<span class="block text-base leading-snug text-fg">{label}</span>
		{#if hint}<span class="block text-[0.8125rem] leading-snug text-muted">{hint}</span>{/if}
	</span>
	<CountBadge count={badge} size="md" />
	{#if go}<ChevronRight size={18} class="shrink-0 text-subtle" aria-hidden="true" />{/if}
{/snippet}

{#snippet link(href: string, Icon: IconComponent, label: string, hint: string | null = null, n = 0)}
	<li>
		<a {href} class="flex min-h-14 items-center gap-3.5 px-3.5 active:bg-hover">
			{@render face(Icon, label, hint, n, true)}
		</a>
	</li>
{/snippet}
{#snippet action(run: () => void, Icon: IconComponent, label: string, hint: string | null = null)}
	<li>
		<button
			type="button"
			class="flex min-h-14 w-full items-center gap-3.5 px-3.5 text-left active:bg-hover"
			onclick={run}
		>
			{@render face(Icon, label, hint, 0, false)}
		</button>
	</li>
{/snippet}

{const group = 'divide-y divide-line overflow-hidden rounded-2xl border border-line bg-surface'}
{const heading = 'px-2 pb-1.5 text-[0.8125rem] font-semibold text-muted'}

<div class="flex flex-col gap-6 px-3 pt-4 pb-8">
	{#if session.user}
		<button
			type="button"
			class="flex min-h-14 items-center gap-3.5 rounded-xl px-2 py-1 text-left active:bg-hover"
			onclick={() => profile.open()}
		>
			<Avatar user={session.user} size="lg" />
			<span class="min-w-0">
				<span class="block truncate text-lg leading-snug font-semibold tracking-tight">
					{session.user.name}
				</span>
				<span class="block truncate text-[0.8125rem] text-accent-text">
					{profileMessages('menu')}
				</span>
			</span>
		</button>
	{/if}

	<ul class={group}>
		{#if projectKey}
			{@render link(
				`/m/${projectKey}/notifications`,
				Bell,
				core('topbar.notifications'),
				null,
				notifications.unread
			)}
		{/if}
		{@render link('/settings', Settings, settingsMessages('title'), settingsMessages('menuHint'))}
		{@render link('/help', CircleQuestionMark, helpMessages('title'))}
		{#if session.user?.admin}
			{@render link('/admin', ShieldUser, adminMessages('title'), adminMessages('menuHint'))}
		{/if}
	</ul>

	{#if projectKey && projectKey !== ALL}
		<section>
			<h2 class={heading}>{t('more.project')}</h2>
			<ul class={group}>
				{@render link(
					`/m/${projectKey}/${settingsItem.view}`,
					SlidersHorizontal,
					core(settingsItem.label)
				)}
				{#if project}
					<li class="flex min-h-14 items-center gap-3.5 px-3.5">
						{@render face(
							Eye,
							watchMessages('project.watch'),
							watchMessages('project.short'),
							0,
							false
						)}
						<Switch
							checked={project.watching}
							aria-label={watchMessages('project.watch')}
							onchange={(on) => void watchProject(project, on)}
						/>
					</li>
				{/if}
			</ul>
		</section>
	{/if}
	{#if projectKey}
		<section>
			<h2 class={heading}>{core('nav.projects')}</h2>
			<ul class={group}>
				{@render link('/m/projects', LayoutGrid, t('project.all'))}
				{@render action(() => newProject.open(), Plus, t('more.newProject'))}
			</ul>
		</section>
	{/if}

	<section>
		<h2 class={heading}>{t('more.app')}</h2>
		<div class={group}>
			<div class="flex flex-col gap-2 px-3.5 py-3">
				<span class="text-base text-fg">{core('user.theme')}</span>
				<SegmentedControl
					class="grid! w-full grid-cols-3 [&>*]:justify-center"
					value={theme.preference}
					options={[
						{ value: 'system', label: core('user.theme.system') },
						{ value: 'light', label: core('user.theme.light') },
						{ value: 'dark', label: core('user.theme.dark') }
					]}
					label={core('user.theme')}
					onchange={(v) => theme.set(v)}
				/>
			</div>
			<div class="flex flex-col gap-2 px-3.5 py-3">
				<span class="text-base text-fg">{core('user.language')}</span>
				<SegmentedControl
					class="grid! w-full grid-cols-2 [&>*]:justify-center"
					value={i18n.locale}
					options={LOCALES.map((l) => ({ value: l, label: LOCALE_NAMES[l] }))}
					label={core('user.language')}
					onchange={(v) => setLocale(v)}
				/>
			</div>
			<ul class="divide-y divide-line">
				{#if !viewport.isStandalone}
					{@render action(
						() => (install.available ? void install.run() : (howTo = !howTo)),
						Download,
						t('more.install'),
						howTo
							? t(install.isApple ? 'more.installApple' : 'more.installOther')
							: t('more.installHint')
					)}
				{/if}
				{@render action(toDesktopView, Monitor, t('more.desktop'), t('more.desktopHint'))}
				{#if instance.sourceUrl}
					<li>
						<a
							href={instance.sourceUrl}
							target="_blank"
							rel="noopener noreferrer"
							class="flex min-h-14 items-center gap-3.5 px-3.5 active:bg-hover"
						>
							{@render face(CodeXml, core('user.source'), null, 0, false)}
						</a>
					</li>
				{/if}
				{@render link('/licenses', Scale, core('user.licenses'))}
				{@render action(() => void signOut(), LogOut, core('user.signOut'))}
				{@render action(() => void signOutEverywhere(), MonitorX, core('user.signOutAll'))}
			</ul>
		</div>
	</section>
</div>
