<script lang="ts">
	/**
	 * "+": something to show the assistant. With a mouse it opens the file dialog; under a finger it asks
	 * first, so that the camera is one tap away.
	 */
	import { Camera, FileText, Image, Plus } from '@lucide/svelte';
	import { IconButton, Popover } from '$lib/components/ui';
	import { viewport } from '$lib/stores/viewport.svelte';
	import { assistant } from './assistant.svelte';
	import { DOCUMENTS, files, PICTURES } from './files.svelte';
	import { t } from './messages';

	/** `onadd`: something was chosen. */
	let { onadd }: { onadd: () => void } = $props();

	let open = $state(false);
	let camera = $state<HTMLInputElement>();
	let gallery = $state<HTMLInputElement>();
	let documents = $state<HTMLInputElement>();
	let anything = $state<HTMLInputElement>();

	const choices = $derived([
		{ icon: Camera, label: t('attach.camera'), input: camera },
		{ icon: Image, label: t('attach.picture'), input: gallery },
		{ icon: FileText, label: t('attach.file'), input: documents }
	]);
	const accept = $derived(
		assistant.status?.attachments.includes('pdf')
			? DOCUMENTS
			: DOCUMENTS.split(',')
					.filter((x) => !x.endsWith('pdf'))
					.join()
	);

	function pick(e: Event & { currentTarget: HTMLInputElement }) {
		const chosen = [...(e.currentTarget.files ?? [])];
		// The same file again is a change too.
		e.currentTarget.value = '';
		if (!chosen.length) return;
		files.add(chosen);
		onadd();
	}
</script>

{#if viewport.isTouch}
	<Popover bind:open side="top" label={t('attach.add')} class="p-1">
		{#snippet trigger(props)}
			<IconButton {...props} icon={Plus} label={t('attach.add')} tooltip={false} />
		{/snippet}
		<!-- Plain buttons: a phone opens the camera only right out of a tap. -->
		<ul class="flex min-w-52 flex-col">
			{#each choices as c (c.label)}
				<li>
					<button
						type="button"
						class="flex min-h-11 w-full items-center gap-3 rounded-md px-3 text-left text-sm text-fg hover:bg-hover"
						onclick={() => {
							c.input?.click();
							open = false;
						}}
					>
						<c.icon size={18} class="shrink-0 text-muted" aria-hidden="true" />
						{c.label}
					</button>
				</li>
			{/each}
		</ul>
	</Popover>
{:else}
	<IconButton
		icon={Plus}
		label={t('attach.addDesktop')}
		tooltipSide="top"
		onclick={() => anything?.click()}
	/>
{/if}

<input
	bind:this={camera}
	type="file"
	accept="image/*"
	capture="environment"
	class="hidden"
	tabindex="-1"
	aria-hidden="true"
	data-attach="camera"
	onchange={pick}
/>
<!-- `image/*`: iPhones then send their photos as JPEG and not as HEIC. -->
<input
	bind:this={gallery}
	type="file"
	accept="image/*"
	multiple
	class="hidden"
	tabindex="-1"
	aria-hidden="true"
	data-attach="picture"
	onchange={pick}
/>
<input
	bind:this={documents}
	type="file"
	{accept}
	multiple
	class="hidden"
	tabindex="-1"
	aria-hidden="true"
	data-attach="file"
	onchange={pick}
/>
<input
	bind:this={anything}
	type="file"
	accept="{PICTURES},{accept}"
	multiple
	class="hidden"
	tabindex="-1"
	aria-hidden="true"
	data-attach="any"
	onchange={pick}
/>
