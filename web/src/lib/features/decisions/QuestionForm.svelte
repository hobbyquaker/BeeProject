<script lang="ts">
	/** Edit the question and the background of a decision in place. */
	import { onMount } from 'svelte';
	import type { Decision, DecisionUpdate, Id } from '$lib/api';
	import { Button, Input } from '$lib/components/ui';
	import { createUploader, MarkdownEditor } from '$lib/features/markdown';
	import { t as core } from '$lib/i18n/index.svelte';
	import { dropForm, keepForm, questionField, readForm } from './drafts';
	import { formKeys } from './escape';
	import { MAX_TITLE, textOrNull } from './logic';
	import { t } from './messages';

	interface Props {
		decision: Decision;
		projectId: Id;
		onsave: (data: DecisionUpdate) => Promise<unknown>;
		onclose: () => void;
	}
	let { decision, projectId, onsave, onclose }: Props = $props();

	// svelte-ignore state_referenced_locally
	const { id, task_id: owner } = decision;
	const field = questionField(id);
	// svelte-ignore state_referenced_locally
	const saved = { question: decision.question, context: decision.context ?? '' };
	const kept = readForm(owner, field, saved);
	const base = kept?.base ?? saved;
	let question = $state((kept?.values ?? saved).question);
	let context = $state((kept?.values ?? saved).context);
	// svelte-ignore state_referenced_locally
	const upload = createUploader(projectId);
	let uploading = $state(false);
	let saving = $state(false);
	let input = $state<HTMLInputElement | null>(null);

	let closed = false;

	onMount(() => {
		// A kept draft shows itself without taking the focus.
		if (!kept) input?.focus();
	});
	$effect(() => {
		const now = { question, context };
		if (!closed && !uploading) keepForm(owner, field, now, base);
	});

	function close() {
		closed = true;
		dropForm(owner, field);
		onclose();
	}

	async function save() {
		if (!question.trim() || uploading || saving) return;
		// A draft can be days old: what was not touched here stays as others left it.
		const data: DecisionUpdate = {};
		if (question !== base.question) data.question = question.trim();
		if (context !== base.context) data.context = textOrNull(context);
		if (!Object.keys(data).length) return close();
		saving = true;
		const ok = await onsave(data);
		saving = false;
		if (ok) close();
	}
</script>

<div class="flex flex-col gap-3" {@attach formKeys({ escape: close, submit: save })}>
	<Input
		bind:ref={input}
		bind:value={question}
		label={t('form.question')}
		error={question.trim() ? null : t('form.needQuestion')}
		maxlength={MAX_TITLE}
		onkeydown={(e: KeyboardEvent) => {
			if (e.key !== 'Enter' || e.isComposing || e.ctrlKey || e.metaKey) return;
			e.preventDefault();
			void save();
		}}
	/>
	<MarkdownEditor
		bind:value={context}
		bind:uploading
		label={t('form.context')}
		optional
		{upload}
		rows={2}
		placeholder={t('form.contextPlaceholder')}
		onsubmit={save}
		oncancel={close}
	>
		{#snippet actions()}
			<Button size="sm" variant="ghost" onclick={close}>{core('common.cancel')}</Button>
			<Button
				size="sm"
				variant="primary"
				loading={saving}
				disabled={!question.trim() || uploading}
				onclick={save}
			>
				{core('common.save')}
			</Button>
		{/snippet}
	</MarkdownEditor>
</div>
