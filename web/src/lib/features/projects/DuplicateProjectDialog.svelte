<script lang="ts">
	/**
	 * "Duplicate project": last year's birthday as the plan for this one. A name, a key and what comes
	 * along; everything in the copy is open again. Mounted once by the app layout; opens through
	 * `duplicateProject.open(project)`.
	 */
	import { tick, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, isApiError } from '$lib/api';
	import { projectHref } from '$lib/components/shell/nav';
	import { Checkbox, DateField, Dialog, FormActions, Input, toast } from '$lib/components/ui';
	import { formatDate, t as core, today } from '$lib/i18n/index.svelte';
	import { projects } from '$lib/stores/projects.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { duplicateProject } from './duplicate-project.svelte';
	import { KeyDraft } from './key-draft.svelte';
	import KeyField from './KeyField.svelte';
	import { nextYearOf, suggestCopyKey, withNextYear } from './logic';
	import { t } from './messages';
	import { overview } from './overview.svelte';

	const all = { tasks: true, decisions: true, shopping: true, members: true };

	let name = $state('');
	let parts = $state({ ...all });
	let moveDates = $state(false);
	let targetDate = $state('');
	let dateInvalid = $state(false);
	let saving = $state(false);
	let nameInput = $state<HTMLInputElement | null>(null);
	let dates = $state<HTMLElement | null>(null);

	const source = $derived(duplicateProject.source);
	const others = $derived(
		(source?.members ?? []).filter((m) => m.user.id !== session.user?.id).map((m) => m.user.name)
	);
	const key = new KeyDraft((taken) => (source ? suggestCopyKey(source.key, name, taken) : ''));
	const valid = $derived(
		name.trim().length > 0 && key.valid && (!moveDates || (targetDate !== '' && !dateInvalid))
	);

	$effect(() => {
		if (duplicateProject.isOpen) untrack(start);
	});

	function start() {
		if (!source) return;
		void overview.loadArchived();
		const next = source.target_date ? nextYearOf(source.target_date, today()) : null;
		name =
			withNextYear(source.name, next?.years ?? 1) ?? t('duplicate.copyName', { name: source.name });
		targetDate = next?.date ?? '';
		parts = { ...all };
		moveDates = false;
		dateInvalid = false;
		key.reset();
		void tick().then(() => nameInput?.select());
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (!valid || saving || !source) return;
		saving = true;
		const tried = key.value;
		try {
			const project = await api.projects.duplicate(source.id, {
				name: name.trim(),
				key: tried,
				...parts,
				target_date: moveDates ? targetDate : null
			});
			projects.upsert(project);
			duplicateProject.isOpen = false;
			toast.success(core('project.new.created', { name: project.name }));
			await goto(projectHref(project.key));
		} catch (err) {
			if (isApiError(err, 'conflict')) key.refuse(tried);
			else toast.error(err);
		} finally {
			saving = false;
		}
	}
</script>

<Dialog
	bind:open={duplicateProject.isOpen}
	title={t('duplicate.title', { name: source?.name ?? '' })}
	description={t('duplicate.description')}
	dismissible={!saving}
>
	<form id="duplicate-project" class="flex flex-col gap-5" onsubmit={submit}>
		<Input
			label={core('project.new.name')}
			bind:value={name}
			bind:ref={nameInput}
			autofocus
			required
			maxlength={100}
			autocomplete="off"
		/>
		<KeyField draft={key} />
		<fieldset class="flex flex-col gap-3 touch:gap-4">
			<legend class="mb-2.5 text-[0.8125rem] leading-5 font-medium text-fg">
				{t('duplicate.parts')}
			</legend>
			<Checkbox
				bind:checked={parts.tasks}
				label={t('duplicate.tasks')}
				description={t('duplicate.tasksHint')}
			/>
			<!-- Both hang on the tasks. -->
			<Checkbox
				bind:checked={() => parts.tasks && parts.decisions, (v) => (parts.decisions = v)}
				disabled={!parts.tasks}
				label={t('duplicate.decisions')}
				description={t('duplicate.decisionsHint')}
			/>
			<Checkbox
				bind:checked={() => parts.tasks && parts.shopping, (v) => (parts.shopping = v)}
				disabled={!parts.tasks}
				label={t('duplicate.shopping')}
				description={t('duplicate.shoppingHint')}
			/>
			{#if others.length > 0}
				<Checkbox
					bind:checked={parts.members}
					label={t('duplicate.members')}
					description={others.join(', ')}
				/>
			{/if}
			<p class="text-xs leading-5 text-pretty text-muted">{t('duplicate.not')}</p>
		</fieldset>
		{#if source?.target_date}
			<div bind:this={dates} class="flex flex-col gap-4 border-t border-line pt-5">
				<Checkbox
					bind:checked={moveDates}
					onchange={() =>
						// The field comes in below the edge of the dialog.
						void tick().then(() => dates?.scrollIntoView({ block: 'end' }))}
					label={t('duplicate.move')}
					description={t('duplicate.moveHint')}
				/>
				{#if moveDates}
					<DateField
						label={t('duplicate.date')}
						bind:value={targetDate}
						bind:invalid={dateInvalid}
						clearable={false}
						hint={t('duplicate.dateHint', { date: formatDate(source.target_date, 'long') })}
						inputClass="sm:max-w-44"
						class="pl-6.5"
					/>
				{/if}
			</div>
		{/if}
	</form>
	{#snippet footer()}
		<FormActions
			form="duplicate-project"
			submit={t('duplicate.submit')}
			disabled={!valid}
			busy={saving}
			oncancel={() => (duplicateProject.isOpen = false)}
		/>
	{/snippet}
</Dialog>
