<script lang="ts">
	/** The assistant's notes of one kind: each can be changed and deleted. */
	import { Pencil, Trash2 } from '@lucide/svelte';
	import { api, isApiError, type AssistantNote, type NoteScope } from '$lib/api';
	import { Button, confirm, FormActions, IconButton, Textarea } from '$lib/components/ui';
	import { failure } from '$lib/features/assistant/logic';
	import { formatRelative } from '$lib/i18n/index.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { toast } from '$lib/stores/toasts.svelte';
	import { t } from './assistant-messages';

	interface Props {
		scope: NoteScope;
		notes: AssistantNote[];
		max: number;
		maxLength: number;
		onchange: (notes: AssistantNote[]) => void;
	}
	let { scope, notes, max, maxLength, onchange }: Props = $props();

	let editing = $state<number | null>(null);
	let draft = $state('');
	let busy = $state(false);
	let problem = $state<string | null>(null);

	function origin(n: AssistantNote): string {
		const own = !n.author || n.author === session.user?.name;
		if (n.by === 'assistant')
			return own ? t('notes.byAssistant') : t('notes.byAssistantFor', { name: n.author });
		return own ? t('notes.byYou') : t('notes.byPerson', { name: n.author });
	}

	async function save(e: SubmitEvent, id: number) {
		e.preventDefault();
		busy = true;
		problem = null;
		try {
			const now = await api.assistant.updateNote(id, draft.trim());
			onchange(notes.map((n) => (n.id === id ? now : n)));
			editing = null;
		} catch (err) {
			problem = failure(err);
		} finally {
			busy = false;
		}
	}
	async function remove(id: number) {
		try {
			await api.assistant.removeNote(id);
		} catch (err) {
			if (!isApiError(err, 'not_found')) return void toast.error(failure(err));
		}
		onchange(notes.filter((n) => n.id !== id));
	}
	async function clear() {
		const ok = await confirm({
			title: t(scope === 'personal' ? 'notes.clearMine' : 'notes.clearShared'),
			body: t('notes.clearBody'),
			danger: true,
			confirmLabel: t('notes.clear')
		});
		if (!ok) return;
		try {
			await api.assistant.clearNotes(scope);
			onchange([]);
		} catch (err) {
			toast.error(failure(err));
		}
	}
</script>

<div class="px-4 py-4 sm:px-5">
	<div class="flex min-h-7 items-center gap-2">
		<h3 class="text-sm leading-5 font-medium text-fg">
			{t(scope === 'personal' ? 'notes.mine' : 'notes.shared')}
		</h3>
		{#if notes.length}
			<span class="text-xs text-subtle tabular">
				{t('notes.count', { count: notes.length, max })}
			</span>
			<Button size="sm" variant="ghost" class="-mr-2.5 ml-auto" onclick={clear}>
				{t('notes.clear')}
			</Button>
		{/if}
	</div>
	{#if scope === 'shared'}<p class="text-[0.8125rem] text-muted">{t('notes.sharedHint')}</p>{/if}
	{#if !notes.length}
		<p class="mt-1 text-[0.8125rem] text-subtle">{t('notes.none')}</p>
	{:else}
		<ul class="mt-1.5 -mb-2 divide-y divide-line">
			{#each notes as n (n.id)}
				<li class="py-2">
					{#if editing === n.id}
						<form class="flex flex-col gap-2" onsubmit={(e) => save(e, n.id)}>
							<Textarea
								aria-label={t('notes.field')}
								bind:value={draft}
								maxlength={maxLength}
								rows={2}
								error={problem}
							/>
							<FormActions
								submit={t('form.save')}
								{busy}
								disabled={!draft.trim()}
								oncancel={() => (editing = null)}
							/>
						</form>
					{:else}
						<div class="flex items-start gap-2">
							<div class="min-w-0 flex-1">
								<p class="text-sm [overflow-wrap:anywhere] text-fg">{n.text}</p>
								<p class="text-xs text-subtle">
									{origin(n)}, {formatRelative(n.created_at)}
								</p>
							</div>
							<IconButton
								icon={Pencil}
								size="sm"
								label={t('notes.edit')}
								onclick={() => {
									editing = n.id;
									draft = n.text;
									problem = null;
								}}
							/>
							<IconButton
								icon={Trash2}
								size="sm"
								label={t('notes.delete')}
								onclick={() => void remove(n.id)}
							/>
						</div>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</div>
