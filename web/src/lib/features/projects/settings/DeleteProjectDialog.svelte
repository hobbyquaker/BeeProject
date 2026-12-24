<script lang="ts">
	/** Deleting a project takes everything with it, so its key has to be typed. */
	import { goto } from '$app/navigation';
	import { api, isApiError, type ProjectDetail } from '$lib/api';
	import { Dialog, FormActions, Input, toast } from '$lib/components/ui';
	import { projects } from '$lib/stores/projects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { t } from '../messages';
	import type { GeneralForm } from './general-form.svelte';

	interface Props {
		open: boolean;
		project: ProjectDetail;
		/** Its unsaved changes no longer matter once the project is gone. */
		form: GeneralForm;
	}
	let { open = $bindable(), project, form }: Props = $props();

	let typed = $state('');
	let deleting = $state(false);
	const matches = $derived(typed.trim().toUpperCase() === project.key);
	const count = $derived(tasks.inProject(project.id).filter((x) => x.parent_id === null).length);

	$effect(() => {
		if (!open) typed = '';
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (!matches || deleting) return;
		deleting = true;
		const { id, name } = project;
		try {
			await api.projects.remove(id);
		} catch (err) {
			// Someone else was faster: the result is the same.
			if (!isApiError(err, 'not_found')) {
				deleting = false;
				toast.error(err);
				return;
			}
		}
		form.discard();
		open = false;
		await goto('/', { replace: true });
		projects.remove(id);
		tasks.removeProject(id);
		toast.success(t('delete.done', { name }));
	}
</script>

<Dialog bind:open title={t('delete.dialogTitle', { name: project.name })} dismissible={!deleting}>
	<form id="delete-project" class="flex flex-col gap-4" onsubmit={submit}>
		<div class="flex flex-col gap-2 text-sm text-pretty text-muted">
			<p>{t('delete.dialogTasks', { count })}</p>
			{#if !project.archived}<p>{t('delete.dialogArchive')}</p>{/if}
		</div>
		<Input
			label={t('delete.type', { key: project.key })}
			bind:value={typed}
			autofocus
			autocomplete="off"
			spellcheck={false}
			inputClass="font-mono uppercase tracking-wide sm:max-w-40"
		/>
	</form>
	{#snippet footer()}
		<FormActions
			form="delete-project"
			submit={t('delete.confirm')}
			danger
			disabled={!matches}
			busy={deleting}
			oncancel={() => (open = false)}
		/>
	{/snippet}
</Dialog>
