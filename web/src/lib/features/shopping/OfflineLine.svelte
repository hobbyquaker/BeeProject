<script lang="ts">
	/** Over a shopping list without a connection: quiet, because ticking works and nothing is lost. */
	import { CloudOff } from '@lucide/svelte';
	import { t } from './messages';
</script>

<p
	class="flex shrink-0 animate-fade-in items-center justify-center gap-2 bg-sunken px-4 py-2 text-[0.8125rem] leading-snug text-muted"
	role="status"
>
	<CloudOff size={16} class="shrink-0" aria-hidden="true" />
	{t('sync.offline')}
</p>
