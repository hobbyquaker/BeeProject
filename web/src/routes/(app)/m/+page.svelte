<script lang="ts">
	/**
	 * `/m`: straight to where one was the last time: the project in its last view, the page of the wiki,
	 * the assistant. `?to=shopping` (the shortcuts on the app's icon) opens that view of the project.
	 */
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ErrorState, Skeleton } from '$lib/components/ui';
	import { ALL } from '$lib/components/shell';
	import { SHARED_VIEWS } from '$lib/features/mobile/layout';
	import { phone } from '$lib/features/mobile/phone.svelte';
	import Welcome from '$lib/features/projects/Welcome.svelte';
	import { projects } from '$lib/stores/projects.svelte';

	$effect(() => {
		if (!projects.loaded || projects.list.length === 0) return;
		const last = phone.project.value;
		const project = (last && projects.byKey(last)) || projects.list[0];
		const key = last === ALL ? ALL : project.key;
		const to = page.url.searchParams.get('to') ?? '';
		const { area, wikiPath } = phone;
		if (SHARED_VIEWS.includes(to)) void goto(`/m/${project.key}/${to}`, { replace: true });
		else if (area.value === 'wiki') void goto(wikiPath.value ?? '/wiki', { replace: true });
		else
			void goto(`/m/${key}/${phone.lastView(key)}`, {
				replace: true,
				persistState: true,
				state: area.value === 'assistant' ? { assistant: 'start' } : {}
			});
	});
</script>

{#if projects.error && !projects.loaded}
	<ErrorState error={projects.error} onretry={() => projects.load(true)} />
{:else if projects.loaded && projects.list.length === 0}
	<Welcome />
{:else}
	<div class="flex flex-col gap-2.5 px-3 pt-3" aria-busy="true">
		<Skeleton class="h-40 w-full rounded-2xl" />
		{#each [1, 2, 3] as n (n)}<Skeleton class="h-24 w-full rounded-2xl" />{/each}
	</div>
{/if}
