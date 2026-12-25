<script lang="ts">
	/** Name, description, target date, currency; the colour, the rule for assignees; archiving and deleting. */
	import { Archive, ArchiveRestore, Copy, Trash2 } from '@lucide/svelte';
	import { goto } from '$app/navigation';
	import { api, type ProjectDetail } from '$lib/api';
	import { Button, Card, DateField, Input, Select, toast } from '$lib/components/ui';
	import { formatCountdown, formatDate, i18n, t as core } from '$lib/i18n/index.svelte';
	import { currentProject, projects } from '$lib/stores/projects.svelte';
	import { duplicateProject } from '../duplicate-project.svelte';
	import { currencyItems } from '../logic';
	import { t } from '../messages';
	import AssigneeRule from './AssigneeRule.svelte';
	import ColorSetting from './ColorSetting.svelte';
	import DeleteProjectDialog from './DeleteProjectDialog.svelte';
	import DescriptionField from './DescriptionField.svelte';
	import type { GeneralForm } from './general-form.svelte';
	import ReadonlyNote from './ReadonlyNote.svelte';
	import SettingsSection from '$lib/components/settings/SettingsSection.svelte';

	interface Props {
		project: ProjectDetail;
		form: GeneralForm;
		/** Something that applies at once was saved. */
		onsaved?: () => void;
	}
	let { project, form, onsaved }: Props = $props();

	const isOwner = $derived(project.role === 'owner');
	let saving = $state(false);
	let uploading = $state(false);
	let formElement = $state<HTMLFormElement | null>(null);
	let archiving = $state(false);
	let deleteOpen = $state(false);
	let dateInvalid = $state(false);

	const nameError = $derived(form.values.name.trim() ? null : t('general.nameRequired'));
	const canSave = $derived(!nameError && !dateInvalid && !uploading);

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!form.dirty || !canSave || saving) return;
		saving = true;
		try {
			const p = await api.projects.update(project.id, form.update());
			projects.upsert(p);
			form.sync(p);
			toast.success(t('general.saved'));
		} catch (err) {
			toast.error(err);
		} finally {
			saving = false;
		}
	}

	async function setArchived(archived: boolean) {
		archiving = true;
		try {
			const p = await api.projects.update(project.id, { archived });
			projects.upsert(p);
			if (archived) {
				toast.success(t('archive.done', { name: p.name }), {
					duration: 7000,
					action: { label: core('common.undo'), run: () => void unarchive(p.id) }
				});
				await goto('/');
			} else toast.success(t('archived.restored', { name: p.name }));
		} catch (err) {
			toast.error(err);
		} finally {
			archiving = false;
		}
	}

	async function unarchive(id: number) {
		try {
			projects.upsert(await api.projects.update(id, { archived: false }));
			void currentProject.refresh();
		} catch (err) {
			toast.error(err);
		}
	}
</script>

<div class="flex flex-col gap-10">
	{#if !isOwner}<ReadonlyNote text={t('readonly.owner')} />{/if}

	<form bind:this={formElement} onsubmit={save} class="contents" novalidate>
		<SettingsSection title={t('general.title')}>
			<Card class="flex flex-col gap-5">
				<div class="grid gap-5 sm:grid-cols-[1fr_8rem]">
					<Input
						label={t('general.name')}
						bind:value={form.values.name}
						error={nameError}
						maxlength={100}
						autocomplete="off"
						disabled={!isOwner}
					/>
					<Input
						label={t('general.key')}
						value={project.key}
						readonly
						disabled
						inputClass="font-mono tracking-wide"
					/>
				</div>
				<p class="-mt-3 text-xs text-muted">{t('general.keyHint', { key: project.key })}</p>

				<DescriptionField
					projectId={project.id}
					bind:value={form.values.description}
					bind:uploading
					readonly={!isOwner}
					onsubmit={() => formElement?.requestSubmit()}
				/>

				<div class="grid gap-5 sm:grid-cols-2">
					<DateField
						label={t('general.date')}
						optional={isOwner}
						bind:value={form.values.target_date}
						bind:invalid={dateInvalid}
						hint={form.values.target_date
							? isOwner
								? `${formatDate(form.values.target_date, 'long')}, ${formatCountdown(form.values.target_date)}`
								: formatCountdown(form.values.target_date)
							: t('general.dateHint')}
						readonly={!isOwner}
					/>
					<Select
						label={t('general.currency')}
						items={currencyItems(form.values.currency, i18n.locale)}
						bind:value={() => form.values.currency, (v) => (form.values.currency = v ?? 'EUR')}
						hint={t('general.currencyHint')}
						disabled={!isOwner}
					/>
				</div>
			</Card>
		</SettingsSection>

		{#if isOwner && (form.dirty || dateInvalid)}
			<div
				class="sticky bottom-4 z-20 -mt-4 flex animate-pop-in flex-wrap items-center gap-x-4 gap-y-2 rounded-xl border border-line-strong bg-raised px-4 py-3 shadow-lg"
			>
				<p class="flex-1 text-sm font-medium text-fg" role="status">{t('general.unsaved')}</p>
				<div class="flex gap-2 max-sm:w-full max-sm:justify-end">
					<Button
						variant="ghost"
						disabled={saving}
						onclick={() => {
							form.discard();
							dateInvalid = false;
						}}
					>
						{t('general.discard')}
					</Button>
					<Button variant="primary" type="submit" loading={saving} disabled={!canSave}>
						{core('common.save')}
					</Button>
				</div>
			</div>
		{/if}
	</form>

	<SettingsSection title={t('color.title')} description={t('color.hint')}>
		<ColorSetting {project} {onsaved} />
	</SettingsSection>

	<SettingsSection title={t('rules.title')}>
		<AssigneeRule {project} {onsaved} />
	</SettingsSection>

	<!-- For everybody: a viewer may take it as a template too. -->
	<SettingsSection title={t('duplicate.section')}>
		<Card class="flex flex-wrap items-center justify-between gap-x-8 gap-y-3">
			<p class="min-w-0 flex-1 basis-72 text-[0.8125rem] leading-5 text-pretty text-muted">
				{t('duplicate.body')}
			</p>
			<Button icon={Copy} onclick={() => duplicateProject.open(project)}>
				{t('duplicate.action')}
			</Button>
		</Card>
	</SettingsSection>

	{#if isOwner}
		<SettingsSection title={`${t('archive.title')} & ${t('delete.title')}`}>
			<Card padding="none" class="divide-y divide-line">
				<div class="flex flex-wrap items-center justify-between gap-x-8 gap-y-3 p-4 sm:p-5">
					<div class="min-w-0 flex-1 basis-72">
						<h3 class="text-sm font-medium text-fg">
							{project.archived ? t('archive.isArchived') : t('archive.title')}
						</h3>
						<p class="mt-0.5 text-[0.8125rem] leading-5 text-pretty text-muted">
							{project.archived ? t('archive.isArchivedBody') : t('archive.body')}
						</p>
					</div>
					<Button
						icon={project.archived ? ArchiveRestore : Archive}
						loading={archiving}
						onclick={() => setArchived(!project.archived)}
					>
						{project.archived ? t('archived.restore') : t('archive.action')}
					</Button>
				</div>
				<div class="flex flex-wrap items-center justify-between gap-x-8 gap-y-3 p-4 sm:p-5">
					<div class="min-w-0 flex-1 basis-72">
						<h3 class="text-sm font-medium text-fg">{t('delete.title')}</h3>
						<p class="mt-0.5 text-[0.8125rem] leading-5 text-pretty text-muted">
							{t('delete.body')}
						</p>
					</div>
					<Button
						icon={Trash2}
						class="!text-danger-text hover:!bg-danger-soft"
						onclick={() => (deleteOpen = true)}
					>
						{t('delete.action')}
					</Button>
				</div>
			</Card>
		</SettingsSection>
		<DeleteProjectDialog bind:open={deleteOpen} {project} {form} />
	{/if}
</div>
