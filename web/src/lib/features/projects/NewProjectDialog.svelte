<script lang="ts">
	/**
	 * "New project": a name, the key suggested from it, and the target date if there is one.
	 * Mounted once by the app layout; opens through `ui.newProjectOpen` or `newProject.open(name)`.
	 */
	import { tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, isApiError } from '$lib/api';
	import { projectHref } from '$lib/components/shell/nav';
	import { DateField, Dialog, FormActions, Input, toast } from '$lib/components/ui';
	import { formatCountdown, i18n, t as core } from '$lib/i18n/index.svelte';
	import { projects } from '$lib/stores/projects.svelte';
	import { ui } from '$lib/stores/ui.svelte';
	import { isValidProjectKey } from '$lib/utils/project';
	import { suggestFreeKey } from './logic';
	import { t } from './messages';
	import { newProject } from './new-project.svelte';
	import { overview } from './overview.svelte';

	let name = $state('');
	let key = $state('');
	let keyTouched = $state(false);
	let targetDate = $state('');
	let dateInvalid = $state(false);
	let saving = $state(false);
	/** Keys the server refused: projects of others, which this person cannot see. */
	let refused = $state<string[]>([]);
	let nameInput = $state<HTMLInputElement | null>(null);

	const taken = $derived(
		new Set([...projects.list, ...overview.archived].map((p) => p.key).concat(refused))
	);
	const effectiveKey = $derived(keyTouched ? key : suggestFreeKey(name, taken));
	const keyError = $derived.by(() => {
		if (!effectiveKey) return null;
		if (!isValidProjectKey(effectiveKey)) return core('project.new.keyInvalid');
		return taken.has(effectiveKey) ? core('project.new.keyTaken') : null;
	});
	const valid = $derived(
		name.trim().length > 0 && effectiveKey !== '' && !keyError && !dateInvalid
	);

	$effect(() => {
		if (ui.newProjectOpen) {
			void overview.loadArchived();
			name = newProject.suggestedName;
			void tick().then(() => nameInput?.select());
		} else {
			name = '';
			key = '';
			keyTouched = false;
			targetDate = '';
			refused = [];
			newProject.clear();
		}
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (!valid || saving) return;
		saving = true;
		const tried = effectiveKey;
		try {
			const project = await api.projects.create({
				name: name.trim(),
				key: tried,
				target_date: targetDate || null,
				// The default columns are created in the language one is using (D-25).
				locale: i18n.locale
			});
			projects.upsert(project);
			ui.newProjectOpen = false;
			toast.success(core('project.new.created', { name: project.name }));
			await goto(projectHref(project.key));
		} catch (err) {
			if (isApiError(err, 'conflict')) {
				// Keep what was tried in the field, so the message has something to point at.
				key = tried;
				keyTouched = true;
				refused.push(tried);
			} else toast.error(err);
		} finally {
			saving = false;
		}
	}
</script>

<Dialog
	bind:open={ui.newProjectOpen}
	title={core('project.new.title')}
	description={core('project.new.description')}
	dismissible={!saving}
>
	<form id="new-project" class="flex flex-col gap-5" onsubmit={submit}>
		<Input
			label={core('project.new.name')}
			placeholder={core('project.new.namePlaceholder')}
			bind:value={name}
			bind:ref={nameInput}
			autofocus
			required
			maxlength={100}
			autocomplete="off"
		/>
		<Input
			label={core('project.new.key')}
			value={effectiveKey}
			oninput={(e) => {
				keyTouched = true;
				key = e.currentTarget.value.toUpperCase().replace(/[^A-Z0-9]/g, '');
				e.currentTarget.value = key;
			}}
			onblur={() => {
				// Emptied: go back to the suggestion.
				if (!key) keyTouched = false;
			}}
			hint={core('project.new.keyHint', { key: effectiveKey || 'KEY' })}
			error={keyError}
			maxlength={6}
			autocomplete="off"
			spellcheck={false}
			inputClass="font-mono uppercase tracking-wide sm:max-w-32"
		/>
		<DateField
			label={t('new.date')}
			optional
			bind:value={targetDate}
			bind:invalid={dateInvalid}
			hint={targetDate
				? t('new.dateCountdown', { countdown: formatCountdown(targetDate) })
				: t('new.dateHint')}
			inputClass="sm:max-w-44"
		/>
	</form>
	{#snippet footer()}
		<FormActions
			form="new-project"
			submit={core('project.new.submit')}
			disabled={!valid}
			busy={saving}
			oncancel={() => (ui.newProjectOpen = false)}
		/>
	{/snippet}
</Dialog>
