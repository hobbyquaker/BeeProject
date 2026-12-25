<script lang="ts">
	/**
	 * Everything behind the sign-in: checks the session, starts live updates and draws the shell.
	 * Routes under /m are the phone layout (task 23) and get its frame; the wiki gets the one that
	 * fits the device.
	 */
	import { onMount, untrack, type Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { setUnauthorizedHandler } from '$lib/api';
	import { AppShell, isAllProjects, projectKeyIn } from '$lib/components/shell';
	import { Button, EmptyState, Logo, Spinner } from '$lib/components/ui';
	import { assistant } from '$lib/features/assistant';
	import CommandPalette from '$lib/features/palette/CommandPalette.svelte';
	import { ProfileDialog } from '$lib/features/profile';
	import { phone } from '$lib/features/mobile/phone.svelte';
	import { sameInBoth } from '$lib/features/mobile/layout';
	import PhoneFrame from '$lib/features/mobile/PhoneFrame.svelte';
	import PhoneSupport from '$lib/features/mobile/PhoneSupport.svelte';
	import { push } from '$lib/features/push';
	import { settings } from '$lib/features/settings';
	import DuplicateProjectDialog from '$lib/features/projects/DuplicateProjectDialog.svelte';
	import NewProjectDialog from '$lib/features/projects/NewProjectDialog.svelte';
	import Shortcuts from '$lib/features/shortcuts/Shortcuts.svelte';
	import NoConnection from '$lib/features/shopping/NoConnection.svelte';
	import { ticks, worksOffline } from '$lib/features/shopping/ticks.svelte';
	import { t } from '$lib/i18n/index.svelte';
	import { connection } from '$lib/stores/connection.svelte';
	import { instance } from '$lib/stores/instance.svelte';
	import { kept } from '$lib/stores/kept';
	import { live } from '$lib/stores/live.svelte';
	import { currentProject, projects } from '$lib/stores/projects.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { ui } from '$lib/stores/ui.svelte';

	let { children }: { children: Snippet } = $props();

	/** The wiki and the person's own settings: one address, two frames. */
	const shared = $derived(sameInBoth(page.url.pathname));
	/** Decided on the way in: turning the phone does not take the page (and the text) away. */
	const sharedOnPhone = $derived.by(() => {
		void phone.desktopChosen;
		return shared && untrack(() => phone.wanted);
	});
	const phoneFrame = $derived(sharedOnPhone || (page.route.id?.startsWith('/(app)/m') ?? false));
	/** The page is about to move to the layout of this device (PhoneSupport does it). */
	const elsewhere = $derived(phone.elsewhere(page.url));

	function toLogin() {
		// Several requests can be refused at once: the later ones must not replace the way back.
		if (page.url.pathname === '/login') return;
		const returnTo = page.url.pathname + page.url.search + page.url.hash;
		void goto('/login' + (returnTo === '/' ? '' : '?return_to=' + encodeURIComponent(returnTo)), {
			replace: true
		});
	}

	async function start() {
		const user = await session.load(true);
		if (user) {
			void projects.load();
			live.start();
		} else if (session.status === 'anonymous') {
			toLogin();
		}
	}

	// What the frame asks for once. After a start without a connection it waits for one.
	let begun = false;
	$effect(() => {
		if (begun || session.status !== 'authenticated' || session.restored) return;
		begun = true;
		untrack(() => {
			void instance.load();
			kept.askToStay();
			void settings.start();
			void push.start();
			void assistant.start(!phone.wanted);
		});
	});

	connection.watch();
	$effect(() => {
		if (live.status !== 'open' || session.status !== 'authenticated') return;
		// There is a connection (again): is one still signed in? Then the ticks go out.
		if (session.restored) untrack(() => void start());
		else untrack(() => void ticks.flush());
	});

	onMount(() => {
		setUnauthorizedHandler(() => {
			live.stop();
			session.expire();
			toLogin();
		});
		void start();
		return () => {
			live.stop();
			currentProject.clear();
		};
	});

	// Outside the projects none is open (B-24). Between two views of one, and between the desktop and the
	// phone layout, it stays. The views over all projects open the one of the task in the panel themselves.
	$effect(() => {
		const { pathname } = page.url;
		if (projectKeyIn(pathname) === null && !isAllProjects(pathname))
			untrack(() => currentProject.clear());
	});

	// The off-canvas navigation never survives a navigation.
	$effect(() => {
		void page.url.pathname;
		ui.mobileNavOpen = false;
	});
</script>

<!-- Started without a connection: try again as soon as there is one. -->
<svelte:window ononline={() => session.status === 'error' && void start()} />

{#snippet content()}
	{#if elsewhere}
		<!-- nothing: the page is about to move -->
	{:else if session.restored && !worksOffline(page.url.pathname) && page.route.id !== '/(app)/m'}
		<NoConnection onretry={start} />
	{:else}
		{@render children()}
	{/if}
{/snippet}

{#if session.status === 'authenticated'}
	{#if phoneFrame}
		<PhoneFrame>
			{@render content()}
		</PhoneFrame>
	{:else}
		<AppShell>
			{@render content()}
		</AppShell>
	{/if}
	<PhoneSupport />
	<NewProjectDialog />
	<DuplicateProjectDialog />
	<ProfileDialog />
	<CommandPalette />
	<Shortcuts />
{:else if session.status === 'error'}
	<div class="flex min-h-dvh items-center justify-center">
		<EmptyState title={t('login.unreachable')} description={t('login.unreachableHint')}>
			<Button variant="primary" onclick={start}>{t('common.retry')}</Button>
		</EmptyState>
	</div>
{:else}
	<div class="flex min-h-dvh flex-col items-center justify-center gap-5" aria-busy="true">
		<Logo size={72} class="animate-fade-in" />
		<Spinner size={20} class="text-subtle" />
	</div>
{/if}
