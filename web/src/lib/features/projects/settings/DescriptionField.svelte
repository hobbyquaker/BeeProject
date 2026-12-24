<script lang="ts">
	/** The project description: the markdown editor for owners, the rendered text for the others. */
	import { createUploader, Markdown, MarkdownEditor } from '$lib/features/markdown';
	import { t } from '../messages';

	interface Props {
		projectId: number;
		value?: string;
		/** True while pictures are on their way: the text still has placeholders, do not save. */
		uploading?: boolean;
		readonly?: boolean;
		/** Ctrl/Cmd+Enter. */
		onsubmit?: () => void;
	}
	let {
		projectId,
		value = $bindable(''),
		uploading = $bindable(false),
		readonly = false,
		onsubmit
	}: Props = $props();

	const upload = $derived(createUploader(projectId));
</script>

{#if readonly}
	{#if value.trim()}
		<div class="flex flex-col gap-1.5">
			<h3 class="text-[0.8125rem] leading-5 font-medium text-fg">{t('general.description')}</h3>
			<Markdown source={value} />
		</div>
	{/if}
{:else}
	<MarkdownEditor
		bind:value
		bind:uploading
		{upload}
		{onsubmit}
		label={t('general.description')}
		placeholder={t('general.descriptionPlaceholder')}
		rows={5}
		maxRows={20}
	/>
{/if}
