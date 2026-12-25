<script lang="ts">
	/** What leaves this system and to whom, for what is switched on right now. */
	import { assistant } from './assistant.svelte';
	import { kindName } from './logic';
	import { t } from './messages';

	const status = $derived(assistant.status);
	const provider = $derived(
		status?.provider ? kindName(status.provider.kind) : t('privacy.provider')
	);
</script>

<div class="flex flex-col gap-1.5 text-[0.8125rem] leading-5 text-pretty text-muted">
	<p>{t('privacy.what', { provider })}</p>
	<ul class="flex list-disc flex-col gap-1 pl-4.5">
		<li>{t('privacy.reads')}</li>
		{#if status?.attachments?.length}<li>{t('privacy.files')}</li>{/if}
		<li>{t(status?.wiki_access ? 'privacy.wikiOn' : 'privacy.wikiOff')}</li>
		{#if status?.web_access}<li>{t('privacy.web', { provider })}</li>{/if}
		<li>{t('privacy.not')}</li>
	</ul>
	<p>{t('privacy.others')}</p>
</div>
