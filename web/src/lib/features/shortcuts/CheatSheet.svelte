<script lang="ts">
	/** Every shortcut that works here: first the ones of the open view, then the global ones. */
	import { page } from '$app/state';
	import { isAllProjects, type ProjectView } from '$lib/components/shell/nav';
	import { Dialog, Kbd } from '$lib/components/ui';
	import { currentProject, projects } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { t } from './messages';
	import { shortcuts, type ShortcutGroup } from './registry.svelte';
	import { panelKeys, viewKeys } from './view-keys';

	let { view }: { view: ProjectView | null } = $props();

	const isView = (g: ShortcutGroup) => g.id.startsWith('view:');
	const own = $derived.by(() => {
		// With a task open the letters belong to it.
		if (taskPanel.ref) return currentProject.canEdit ? [panelKeys()] : [];
		const registered = shortcuts.groups.filter(isView);
		if (registered.length > 0) return registered;
		const canEdit = isAllProjects(page.url.pathname)
			? projects.list.some((p) => p.role !== 'viewer')
			: currentProject.canEdit;
		const known = viewKeys(view, { canEdit });
		return known ? [known] : [];
	});
	/** Keys the view or the panel takes for itself mean nothing else while it is there. */
	const taken = $derived(new Set(own.flatMap((g) => g.items.map((s) => s.keys))));
	const groups = $derived([...own, ...shortcuts.groups.filter((g) => !isView(g))]);
</script>

{#snippet list(group: ShortcutGroup)}
	<section class="break-inside-avoid" aria-label={group.title()}>
		<h3 class="text-[0.8125rem] font-semibold text-fg">{group.title()}</h3>
		{#if group.hint}<p class="text-xs text-subtle">{group.hint()}</p>{/if}
		<dl class="mt-1.5">
			{#each group.items.filter((s) => !s.hidden && s.enabled?.() !== false && (own.includes(group) || !taken.has(s.keys))) as s (s.keys)}
				<div class="flex min-h-8 items-center justify-between gap-4 border-b border-line/60 py-1">
					<dt class="text-[0.8125rem] text-muted">{s.label()}</dt>
					<dd class="flex shrink-0 items-center gap-1.5 text-xs text-subtle">
						{#each [s.keys, ...(s.or ?? [])] as keys, i (keys)}
							{#if i > 0}<span>{t('or')}</span>{/if}
							<Kbd {keys} />
						{/each}
					</dd>
				</div>
			{/each}
		</dl>
	</section>
{/snippet}

<Dialog bind:open={shortcuts.helpOpen} title={t('title')} description={t('description')} size="lg">
	<!-- Takes the focus, so the arrow keys scroll and no button lights up. -->
	<!-- svelte-ignore a11y_autofocus -->
	<div class="grid gap-x-10 gap-y-6 outline-none sm:grid-cols-2" tabindex="-1" autofocus>
		<div class="flex flex-col gap-6">
			{#each groups.filter((g) => g.id !== 'go') as group (group.id)}
				{@render list(group)}
			{/each}
		</div>
		<div>
			{#each groups.filter((g) => g.id === 'go') as group (group.id)}
				{@render list(group)}
			{/each}
		</div>
	</div>
</Dialog>
