<script lang="ts">
	/** The project's labels; every member may change them. */
	import { Plus, Trash2 } from '@lucide/svelte';
	import { api, isApiError, type Label, type LabelUpdate, type ProjectDetail } from '$lib/api';
	import {
		Button,
		Card,
		ColorPicker,
		confirm,
		EmptyState,
		IconButton,
		Input,
		LabelChip,
		toast
	} from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { SWATCHES } from '$lib/utils/color';
	import { allLabelIds } from '$lib/utils/labels';
	import { freeColor, labelNameTaken } from '../logic';
	import { t } from '../messages';
	import InlineName from './InlineName.svelte';
	import ReadonlyNote from './ReadonlyNote.svelte';
	import SettingsSection from '$lib/components/settings/SettingsSection.svelte';

	let { project }: { project: ProjectDetail } = $props();

	const canEdit = $derived(project.role !== 'viewer');
	const labels = $derived(project.labels);
	const counts = $derived.by(() => {
		const map: Record<number, number> = {};
		for (const x of tasks.inProject(project.id))
			for (const id of allLabelIds(x)) map[id] = (map[id] ?? 0) + 1;
		return map;
	});
	const countsKnown = $derived(tasks.isLoaded(project.id));

	function fail(e: unknown) {
		toast.error(isApiError(e, 'conflict') ? t('labels.taken') : e);
		void currentProject.refresh();
	}

	async function update(label: Label, data: LabelUpdate) {
		currentProject.patch({
			labels: currentProject.labels.map((l) => (l.id === label.id ? { ...l, ...data } : l))
		});
		try {
			await api.labels.update(label.id, data);
		} catch (e) {
			fail(e);
		}
	}

	async function remove(label: Label) {
		const ok = await confirm({
			title: t('labels.deleteTitle', { name: label.name }),
			body: t('labels.deleteBody', { count: counts[label.id] ?? 0 }),
			confirmLabel: core('common.delete'),
			danger: true
		});
		if (!ok) return;
		currentProject.patch({ labels: currentProject.labels.filter((l) => l.id !== label.id) });
		try {
			await api.labels.remove(label.id);
		} catch (e) {
			fail(e);
		}
	}

	let newName = $state('');
	let newColor = $state<string | null>(null);
	let adding = $state(false);
	const color = $derived(
		newColor ??
			freeColor(
				SWATCHES,
				labels.map((l) => l.color)
			)
	);
	const newError = $derived(
		!adding && newName.trim() && labelNameTaken(labels, newName) ? t('labels.taken') : null
	);

	async function add(e: SubmitEvent) {
		e.preventDefault();
		if (!newName.trim() || newError || adding) return;
		adding = true;
		try {
			const label = await api.labels.create(project.id, { name: newName.trim(), color });
			newName = '';
			newColor = null;
			// The live event may have brought it already.
			if (!currentProject.label(label.id))
				currentProject.patch({ labels: [...currentProject.labels, label] });
		} catch (err) {
			fail(err);
		} finally {
			adding = false;
		}
	}
</script>

<div class="flex flex-col gap-8">
	{#if !canEdit}<ReadonlyNote text={t('readonly.labels')} />{/if}

	<SettingsSection title={t('labels.title')} description={t('labels.body')}>
		<Card padding="none">
			{#if labels.length === 0}
				<EmptyState
					size="sm"
					title={t('labels.empty')}
					description={canEdit ? t('labels.emptyHint') : undefined}
					class="border-b border-line py-8"
				/>
			{:else}
				<ul>
					{#each labels as label (label.id)}
						<li class="flex items-start gap-1.5 border-b border-line px-2 py-2.5 sm:px-3">
							<ColorPicker
								label={t('labels.color', { name: label.name })}
								value={label.color}
								disabled={!canEdit}
								onchange={(c) => update(label, { color: c })}
							/>
							<InlineName
								value={label.name}
								label={t('labels.name')}
								disabled={!canEdit}
								check={(name) =>
									labelNameTaken(labels, name, label.id) ? t('labels.taken') : null}
								save={(name) => update(label, { name })}
								class="flex-1"
							/>
							<div
								class="flex h-9 w-40 items-center justify-end gap-3 overflow-hidden max-md:hidden"
								aria-hidden="true"
							>
								<LabelChip {label} />
							</div>
							<span
								class="flex h-9 w-28 shrink-0 items-center justify-end pr-1 text-right text-[0.8125rem] text-muted tabular touch:h-11"
							>
								{countsKnown ? t('labels.used', { count: counts[label.id] ?? 0 }) : ''}
							</span>
							{#if canEdit}
								<IconButton
									icon={Trash2}
									label={t('labels.delete', { name: label.name })}
									class="hover:!text-danger-text"
									onclick={() => remove(label)}
								/>
							{/if}
						</li>
					{/each}
				</ul>
			{/if}
			{#if canEdit}
				<form
					onsubmit={add}
					class="flex flex-wrap items-start gap-x-1.5 gap-y-3 rounded-b-xl bg-sunken/60 px-2 py-3.5 sm:flex-nowrap sm:px-3"
				>
					<ColorPicker
						label={t('labels.newColor')}
						bind:value={() => color, (c) => (newColor = c)}
						class="mt-[1.625rem]"
					/>
					<Input
						label={t('labels.new')}
						placeholder={t('labels.newPlaceholder')}
						bind:value={newName}
						error={newError}
						maxlength={50}
						autocomplete="off"
						class="flex-1 max-sm:basis-[calc(100%-4rem)]"
					/>
					<Button
						type="submit"
						icon={Plus}
						loading={adding}
						disabled={!newName.trim() || !!newError}
						class="max-sm:ml-[2.625rem] sm:mt-[1.625rem] touch:max-sm:ml-[3.125rem]"
					>
						{t('labels.add')}
					</Button>
				</form>
			{/if}
		</Card>
	</SettingsSection>
</div>
