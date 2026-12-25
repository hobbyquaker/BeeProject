<script lang="ts">
	/** The task's labels: pick from the project's, or type a new one. Those of its task stand below, fixed. */
	import { Check, Plus, Tag } from '@lucide/svelte';
	import { api, isApiError, type Id, type Label, type Task } from '$lib/api';
	import { Input, LabelChip, Popover, toast } from '$lib/components/ui';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { SWATCHES } from '$lib/utils/color';
	import { ownLabelIds } from '$lib/utils/labels';
	import { t } from './messages';
	import { usePanel } from './panel.svelte';
	import { propButton } from './styles';

	let { task, open = $bindable(false) }: { task: Task; open?: boolean } = $props();
	const panel = usePanel();
	const uid = $props.id();

	let query = $state('');
	let active = $state(0);
	let busy = $state(false);

	const own = $derived(ownLabelIds(task));
	const chosen = $derived(currentProject.labels.filter((l) => own.includes(l.id)));
	const isInherited = (label: Label) => task.inherited_label_ids.includes(label.id);
	const inherited = $derived(currentProject.labels.filter(isInherited));
	const wanted = $derived(query.trim());
	const found = $derived(
		currentProject.labels.filter((l) => l.name.toLowerCase().includes(wanted.toLowerCase()))
	);
	const canCreate = $derived(
		wanted !== '' &&
			!currentProject.labels.some((l) => l.name.toLowerCase() === wanted.toLowerCase())
	);
	const rows = $derived(found.length + (canCreate ? 1 : 0));
	$effect(() => {
		void wanted;
		active = 0;
	});
	$effect(() => {
		if (!open) query = '';
	});

	function save(ids: Id[]) {
		void panel.detail.update({ label_ids: ids }, { label_ids: ids });
	}
	function toggle(label: Label) {
		if (isInherited(label)) return; // belongs to its task and is changed there
		save(
			task.label_ids.includes(label.id)
				? task.label_ids.filter((id) => id !== label.id)
				: [...task.label_ids, label.id]
		);
	}
	async function create() {
		const project = currentProject.project;
		if (!project || busy) return;
		busy = true;
		// The next colour nobody uses yet; grey, the first swatch, is for "nothing special".
		const used = new Set(project.labels.map((l) => l.color.toLowerCase()));
		const color =
			SWATCHES.slice(1).find((c) => !used.has(c)) ??
			SWATCHES[1 + (project.labels.length % (SWATCHES.length - 1))];
		try {
			const label = await api.labels.create(project.id, { name: wanted, color });
			currentProject.patch({
				labels: [...currentProject.labels.filter((l) => l.id !== label.id), label]
			});
			query = '';
			save([...task.label_ids, label.id]);
		} catch (e) {
			// Someone else just created it: it is in the list after a refresh.
			if (isApiError(e, 'conflict')) await currentProject.refresh();
			else toast.error(e);
		} finally {
			busy = false;
		}
	}
	function onkeydown(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'ArrowDown') active = Math.min(rows - 1, active + 1);
		else if (e.key === 'ArrowUp') active = Math.max(0, active - 1);
		else if (e.key === 'Enter') {
			if (active < found.length) toggle(found[active]);
			else if (canCreate) void create();
		} else return;
		e.preventDefault();
	}
</script>

{#snippet chips(labels: Label[])}
	{#each labels as label (label.id)}
		<LabelChip {label} class="min-w-0" />
	{/each}
{/snippet}

{#if panel.canEdit}
	<Popover bind:open label={t('prop.labels')} class="w-64 p-1.5">
		{#snippet trigger(props)}
			<button
				{...props}
				type="button"
				class="{propButton} h-auto! min-h-8 flex-wrap py-1 touch:min-h-10"
				aria-label="{t('prop.labels')}: {chosen.map((l) => l.name).join(', ') || t('prop.none')}"
			>
				{#if chosen.length}
					{@render chips(chosen)}
				{:else}
					<span class="text-subtle">–</span>
				{/if}
			</button>
		{/snippet}
		<Input
			bind:value={query}
			size="sm"
			icon={Tag}
			placeholder={t('labels.search')}
			aria-label={t('labels.search')}
			role="combobox"
			aria-expanded="true"
			aria-controls="{uid}-list"
			aria-activedescendant={rows ? `${uid}-${active}` : undefined}
			maxlength={50}
			autocomplete="off"
			{onkeydown}
		/>
		<div
			id="{uid}-list"
			role="listbox"
			aria-multiselectable="true"
			aria-label={t('prop.labels')}
			class="mt-1.5 max-h-64 overflow-y-auto"
		>
			{#each found as label, i (label.id)}
				{const fixed = $derived(isInherited(label))}
				{const on = $derived(fixed || task.label_ids.includes(label.id))}
				<!-- The keyboard stays in the field above (aria-activedescendant). -->
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<div
					id="{uid}-{i}"
					role="option"
					tabindex="-1"
					aria-selected={on}
					aria-disabled={fixed || undefined}
					data-highlighted={active === i ? '' : undefined}
					class="bee-menu-item {fixed ? 'cursor-default' : ''}"
					onclick={() => toggle(label)}
					onpointermove={() => (active = i)}
				>
					<span class="size-2.5 shrink-0 rounded-full" style="background: {label.color}"></span>
					<span class="min-w-0 flex-1 truncate">{label.name}</span>
					{#if fixed}<span class="shrink-0 text-xs text-muted">{t('labels.inherited')}</span>{/if}
					{#if on}<Check
							size={15}
							class="shrink-0 {fixed ? 'text-subtle' : 'text-accent-text'}"
							aria-hidden="true"
						/>{/if}
				</div>
			{/each}
			{#if canCreate}
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<div
					id="{uid}-{found.length}"
					role="option"
					tabindex="-1"
					aria-selected="false"
					data-highlighted={active === found.length ? '' : undefined}
					class="bee-menu-item"
					onclick={create}
					onpointermove={() => (active = found.length)}
				>
					<Plus size={15} class="shrink-0 text-muted" aria-hidden="true" />
					<span class="min-w-0 flex-1 truncate">{t('labels.create', { name: wanted })}</span>
				</div>
			{/if}
		</div>
		{#if rows === 0}
			<p class="px-2 py-2 text-[0.8125rem] text-muted">{t('labels.empty')}</p>
		{/if}
	</Popover>
{:else}
	<div class="flex min-h-8 flex-wrap items-center gap-1.5">
		{#if chosen.length}{@render chips(chosen)}{:else}<span class="text-sm text-subtle">–</span>{/if}
	</div>
{/if}

{#if inherited.length && task.parent}
	<div class="flex flex-wrap items-center gap-1.5 pb-1.5" data-inherited-labels>
		<span class="max-w-full truncate text-xs text-muted">
			{t('labels.from', { title: task.parent.title })}
		</span>
		{@render chips(inherited)}
	</div>
{/if}
