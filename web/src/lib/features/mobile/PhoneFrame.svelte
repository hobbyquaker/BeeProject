<script lang="ts">
	/**
	 * The phone layout (D-17, D-33): the areas as tabs at the thumb, on a phone lying on
	 * its side as a rail at the left; in a project its switcher and the
	 * bar of its views on top. The assistant lies over the page it is asked about. The app layout puts
	 * it around the pages under /m, where it sends phones (`PhoneSupport.svelte`), and on a phone
	 * around the wiki, which has a bar of its own on top. It stays when one goes from one to the other.
	 */
	import { onMount, untrack, type Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ALL, isAllProjects, MobileShell } from '$lib/components/shell';
	import { assistant, AssistantHost } from '$lib/features/assistant';
	import ConnectionBar from './ConnectionBar.svelte';
	import { isTextField, onWake } from './device.svelte';
	import Fab from './Fab.svelte';
	import {
		areaOf,
		isAdmin,
		isProjectView,
		isSettings,
		isWiki,
		phoneView,
		wikiPage
	} from './layout';
	import { frame, phone, provideFrame } from './phone.svelte';
	import ProjectSwitcher from './ProjectSwitcher.svelte';
	import PullToRefresh from './PullToRefresh.svelte';
	import TabBar from './TabBar.svelte';
	import ViewBar from './ViewBar.svelte';
	import ViewSwipe from './ViewSwipe.svelte';
	import { notifications } from '$lib/features/notifications/notifications.svelte';
	import { t as adminMessages } from '$lib/features/admin/messages';
	import { settingsMessages } from '$lib/features/settings';
	import SettingsBar from '$lib/features/settings/PhoneBar.svelte';
	import PhoneBar from '$lib/features/wiki/PhoneBar.svelte';
	import { isWriting } from '$lib/features/wiki/text';
	import { wiki } from '$lib/features/wiki/wiki.svelte';
	import { live } from '$lib/stores/live.svelte';
	import { projects } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { viewport } from '$lib/stores/viewport.svelte';

	let { children }: { children: Snippet } = $props();
	provideFrame();

	const view = $derived(phoneView(page.url.pathname));
	/** The project the tabs belong to; on pages without one, the last. */
	const last = $derived(
		(phone.project.value && projects.byKey(phone.project.value)) || projects.list[0]
	);
	const all = $derived(isAllProjects(page.url.pathname));
	/** `ALL` in the views over all projects, and after them. */
	const key = $derived.by(() => {
		if (all) return ALL;
		if (page.params.key) return page.params.key.toUpperCase();
		if (!projects.loaded) return phone.project.value;
		return phone.project.value === ALL && projects.list.length > 0 ? ALL : (last?.key ?? null);
	});
	const projectView = $derived((page.params.key || all) && isProjectView(view) ? view : null);
	const inWiki = $derived(isWiki(page.url.pathname));
	const inSettings = $derived(isSettings(page.url.pathname));
	/** Writing fills the screen: the editor's bar with "Save" takes the place of the header. */
	const writing = $derived(inWiki && isWriting(page.url));
	/** Views that divide the screen themselves instead of growing down the page. */
	const fill = $derived(inWiki || ['board', 'decisions', 'timeline', 'graph'].includes(view ?? ''));

	$effect(() => assistant.asArea());
	$effect(() => {
		if (assistant.status) phone.assistant.value = assistant.ready ? 'ready' : null;
	});
	// Where the app opens the next time. "More" is a place to pass through, `/m` the way there.
	$effect(() => {
		const area = page.state.assistant ? 'assistant' : areaOf(page.url.pathname);
		if (area !== 'more' && page.route.id !== '/(app)/m') phone.area.value = area;
	});
	// The page of the wiki its tab leads to, as long as it exists.
	$effect(() => {
		if (!inWiki || !wiki.loaded) return;
		const open = wikiPage(page.url.pathname);
		if (open && wiki.index.has(open)) phone.wikiPath.value = `/wiki/${open}`;
		else phone.wikiPath.value = null;
	});

	$effect(() => notifications.connect());
	// A task on the screen is a task one has heard of.
	$effect(() => {
		const ref = taskPanel.ref;
		if (ref && notifications.loaded) untrack(() => void notifications.markTaskRead(ref));
	});
	// "Show" in the toast about several new ones: here the list is a page.
	$effect(() => {
		if (notifications.listOpen)
			untrack(() => {
				if (key && view !== 'notifications') void goto(`/m/${key}/notifications`);
			});
	});

	/** The bars come back a moment later, or the button one has just tapped moves away. */
	let typingTimer: ReturnType<typeof setTimeout> | undefined;
	function setTyping(on: boolean) {
		clearTimeout(typingTimer);
		if (on) frame.typing = true;
		else typingTimer = setTimeout(() => (frame.typing = false), 200);
	}

	// Firefox says nothing when the field goes away with its sheet, and the tabs would stay hidden.
	$effect(() => {
		if (!frame.typing) return;
		const look = setInterval(() => {
			if (!isTextField(document.activeElement)) setTyping(false);
		}, 400);
		return () => clearInterval(look);
	});
	// Before anything is drawn. Toasts come up above the tab bar, when it is at the bottom.
	$effect.pre(() => {
		const root = document.documentElement;
		root.toggleAttribute('data-lying', phone.lying);
		root.style.setProperty('--toast-offset', phone.lying ? '0px' : '3.5rem');
	});
	onMount(() => {
		// A phone cuts the connection of an app in the background: catch up at once.
		const off = onWake((away) => {
			if (away > 10_000) live.wake();
		});
		return () => {
			off();
			clearTimeout(typingTimer);
			frame.typing = false;
			document.documentElement.style.removeProperty('--toast-offset');
			document.documentElement.removeAttribute('data-lying');
		};
	});
</script>

<svelte:document
	onfocusin={(e) => setTyping(viewport.isTouch && isTextField(e.target))}
	onfocusout={() => setTyping(false)}
/>

{#snippet tabs()}
	<TabBar projectKey={key} rail={phone.lying} />
{/snippet}

{#snippet chat()}<AssistantHost area />{/snippet}

<MobileShell
	flat={writing}
	tabbar={frame.typing && !phone.lying ? undefined : tabs}
	rail={phone.lying}
	over={assistant.open ? chat : undefined}
>
	{#snippet header()}
		{#if inWiki && !writing}
			<PhoneBar />
		{:else if inSettings}
			<SettingsBar
				title={isAdmin(page.url.pathname) ? adminMessages('title') : settingsMessages('title')}
				back={key ? `/m/${key}/more` : '/m/more'}
			/>
		{:else if !inWiki}
			<!-- A phone lying on its side has little height: there both share a line. -->
			<div class="flex flex-col lying:flex-row">
				<ProjectSwitcher />
				{#if projectView && key}<ViewBar projectKey={key} view={projectView} />{/if}
			</div>
		{/if}
		<ConnectionBar />
	{/snippet}
	<PullToRefresh {fill}>
		<ViewSwipe projectKey={key} view={projectView} {fill}>{@render children()}</ViewSwipe>
	</PullToRefresh>
</MobileShell>
{#if !assistant.open}<Fab />{/if}
