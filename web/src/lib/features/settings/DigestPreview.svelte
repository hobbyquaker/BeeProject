<script lang="ts">
	/** The summary as it would come now, in a dialog. The mail's own HTML, shut in a frame. */
	import { Eye } from '@lucide/svelte';
	import { api, type SummaryPreview } from '$lib/api';
	import { Button, Dialog, EmptyState, ErrorState, Skeleton } from '$lib/components/ui';
	import { t } from './messages';

	let { digest }: { digest: 'daily' | 'weekly' } = $props();

	let open = $state(false);
	let mail = $state.raw<SummaryPreview | null>(null);
	let error = $state.raw<unknown>(null);

	/** Its style sheet (dark mode in mail programs) is refused by our Content-Security-Policy. */
	const page = $derived(mail?.html.replace(/<style[\s\S]*?<\/style>/gi, ''));

	async function load() {
		mail = null;
		error = null;
		try {
			mail = await api.settings.preview(digest);
		} catch (e) {
			error = e;
		}
	}
</script>

<Button
	size="sm"
	class="mt-3"
	icon={Eye}
	onclick={() => {
		open = true;
		void load();
	}}
>
	{t('preview.open')}
</Button>

<Dialog bind:open title={t('preview.title')} size="lg">
	{#if error}
		<ErrorState {error} size="sm" onretry={() => void load()} />
	{:else if !mail}
		<Skeleton class="h-80 w-full rounded-lg" />
	{:else if mail.empty}
		<EmptyState size="sm" title={t('preview.empty')} />
	{:else}
		<p class="mb-3 text-sm font-semibold text-fg">{mail.subject}</p>
		<!-- No scripts, no forms; links open beside the app. -->
		<iframe
			title={mail.subject}
			srcdoc={page}
			sandbox="allow-popups allow-popups-to-escape-sandbox"
			class="h-[min(34rem,60vh)] w-full rounded-lg border border-line bg-white"
		></iframe>
	{/if}
</Dialog>
