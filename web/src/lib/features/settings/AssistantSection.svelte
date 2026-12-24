<script lang="ts">
	/** What the assistant knows about oneself: instructions and notes, one's own and everybody's. */
	import { onMount } from 'svelte';
	import { api, type Instructions, type NoteList } from '$lib/api';
	import { Button, Card, ErrorState, Skeleton, Switch, Textarea } from '$lib/components/ui';
	import { failure } from '$lib/features/assistant/logic';
	import Privacy from '$lib/features/assistant/Privacy.svelte';
	import SettingsSection from '$lib/features/projects/settings/SettingsSection.svelte';
	import { toast } from '$lib/stores/toasts.svelte';
	import { t } from './assistant-messages';
	import AssistantNotes from './AssistantNotes.svelte';
	import { settings } from './settings.svelte';

	let mine = $state.raw<Instructions | null>(null);
	let notes = $state.raw<NoteList | null>(null);
	let error = $state.raw<unknown>(null);
	let text = $state('');
	let saving = $state(false);

	async function load() {
		error = null;
		try {
			const [own, list] = await Promise.all([api.assistant.instructions(), api.assistant.notes()]);
			text = own.instructions;
			mine = own;
			notes = list;
		} catch (e) {
			error = e;
		}
	}
	onMount(load);

	const change = (next: Partial<NoteList>) => notes && (notes = { ...notes, ...next });

	async function save(data: Partial<Pick<Instructions, 'instructions' | 'notes'>>) {
		if (!mine) return;
		const before = mine;
		mine = { ...mine, ...data };
		saving = true;
		try {
			mine = await api.assistant.saveInstructions(data);
			settings.noteSaved();
		} catch (e) {
			mine = before;
			toast.error(failure(e));
		} finally {
			saving = false;
		}
	}
</script>

<SettingsSection title={t('mine.title')} description={t('mine.hint')}>
	{#if error}
		<Card><ErrorState {error} size="sm" onretry={load} /></Card>
	{:else if !mine || !notes}
		<Skeleton class="h-72 w-full rounded-xl" />
	{:else}
		<Card padding="none" class="divide-y divide-line">
			<form
				class="flex flex-col gap-3 px-4 py-4 sm:px-5"
				onsubmit={(e) => {
					e.preventDefault();
					void save({ instructions: text.trim() });
				}}
			>
				<Textarea
					label={t('mine.instructions')}
					hint={t('mine.instructionsHint')}
					placeholder={t('mine.instructionsExample')}
					bind:value={text}
					maxlength={mine.max_length}
				/>
				{#if text.trim() !== mine.instructions}
					<div class="flex items-center justify-end gap-3">
						<span class="text-xs text-subtle tabular">{text.length} / {mine.max_length}</span>
						<Button type="submit" size="sm" variant="primary" loading={saving}>
							{t('form.save')}
						</Button>
					</div>
				{/if}
			</form>
			{#if mine.shared}
				<div class="px-4 py-4 sm:px-5" data-testid="shared-instructions">
					<h3 class="text-sm leading-5 font-medium text-fg">{t('mine.shared')}</h3>
					<p class="mt-0.5 text-[0.8125rem] leading-5 text-muted">{t('mine.sharedHint')}</p>
					<p class="mt-2 text-sm leading-6 whitespace-pre-wrap text-fg">{mine.shared}</p>
				</div>
			{/if}
			<div class="px-4 py-4 sm:px-5">
				<Switch
					checked={mine.notes}
					label={t('mine.notes')}
					description={t('mine.notesHint')}
					onchange={(on) => void save({ notes: on })}
				/>
			</div>
			<AssistantNotes
				scope="personal"
				notes={notes.personal}
				max={notes.max_notes}
				maxLength={notes.max_length}
				onchange={(personal) => change({ personal })}
			/>
			{#if notes.shared_enabled || notes.shared.length}
				<AssistantNotes
					scope="shared"
					notes={notes.shared}
					max={notes.max_notes}
					maxLength={notes.max_length}
					onchange={(shared) => change({ shared })}
				/>
			{/if}
			<div class="px-4 py-4 sm:px-5">
				<h3 class="mb-1.5 text-sm leading-5 font-medium text-fg">{t('mine.privacy')}</h3>
				<Privacy />
			</div>
		</Card>
	{/if}
</SettingsSection>
