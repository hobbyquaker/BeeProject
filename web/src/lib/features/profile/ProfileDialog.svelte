<script lang="ts">
	/**
	 * "Profile picture" (item 40, D-25): choose, drop or paste a photo, pick the detail, see it
	 * as the others will, save; or remove the picture again. Mounted once by the app layout and
	 * opened with `profile.open()`.
	 */
	import { ImagePlus, Trash2 } from '@lucide/svelte';
	import { tick } from 'svelte';
	import { api } from '$lib/api';
	import { Avatar, Button, Dialog, FormActions, Spinner, toast } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { people } from '$lib/stores/people.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { initialCrop, placementStyle, type Crop } from './crop';
	import Cropper from './Cropper.svelte';
	import { t } from './messages';
	import { loadPicture, pictureFrom, renderCrop, type Picture } from './picture';
	import { profile } from './profile.svelte';

	const user = $derived(session.user);
	const shown = $derived(user ? people.avatarUrl(user) : null);
	const uploaded = $derived(api.avatar.isUploaded({ avatar_url: shown }));

	let picture = $state.raw<Picture | null>(null);
	let crop = $state<Crop>({ x: 0, y: 0, zoom: 1 });
	let opening = $state(false);
	let saving = $state(false);
	let removing = $state(false);
	let error = $state<string | null>(null);
	let dragDepth = $state(0);
	let input = $state<HTMLInputElement | null>(null);
	let stage = $state<HTMLElement | null>(null);
	/** Counts the files opened, so that a slow one does not replace a later one. */
	let turn = 0;

	const busy = $derived(saving || removing);

	function reset() {
		turn++;
		picture?.release();
		picture = null;
		opening = false;
		saving = false;
		removing = false;
		error = null;
		dragDepth = 0;
	}

	$effect(() => {
		if (!profile.isOpen) reset();
	});

	async function open(file: Blob | null | undefined) {
		if (!file || busy) return;
		const mine = ++turn;
		error = null;
		opening = true;
		try {
			const next = await loadPicture(file);
			if (mine !== turn || !profile.isOpen) return next.release();
			picture?.release();
			picture = next;
			crop = initialCrop(next);
			await tick();
			stage?.focus();
		} catch {
			if (mine === turn) error = t('unreadable');
		} finally {
			if (mine === turn) opening = false;
		}
	}

	function choose() {
		if (!input) return;
		input.value = ''; // the same file again is a choice too
		input.click();
	}

	async function save() {
		if (!picture || busy) return;
		saving = true;
		error = null;
		try {
			const me = await api.avatar.upload(await renderCrop(picture, crop));
			people.apply(me);
			session.update(me);
			toast.success(t('saved'));
			profile.close();
		} catch (e) {
			error = errorMessage(e);
			saving = false;
		}
	}

	async function remove() {
		if (busy) return;
		removing = true;
		error = null;
		try {
			const me = await api.avatar.remove();
			people.apply(me);
			session.update(me);
			toast.success(t('removed'));
		} catch (e) {
			error = errorMessage(e);
		} finally {
			removing = false;
		}
	}

	// Paste a picture from the clipboard while the dialog is open.
	$effect(() => {
		if (!profile.isOpen) return;
		const onpaste = (e: ClipboardEvent) => {
			const file = pictureFrom(e.clipboardData);
			if (!file) return;
			e.preventDefault();
			void open(file);
		};
		document.addEventListener('paste', onpaste);
		return () => document.removeEventListener('paste', onpaste);
	});

	const hasFiles = (e: DragEvent) => e.dataTransfer?.types.includes('Files') ?? false;

	function ondrop(e: DragEvent) {
		if (!hasFiles(e)) return;
		e.preventDefault();
		dragDepth = 0;
		const file = pictureFrom(e.dataTransfer);
		if (file) void open(file);
		else error = t('notAPicture');
	}
</script>

{#snippet preview(size: number)}
	{#if picture}
		<span
			class="relative block shrink-0 overflow-hidden rounded-full bg-sunken"
			style="width:{size}px;height:{size}px"
		>
			<img
				src={picture.displayUrl}
				alt=""
				class="absolute top-0 left-0 max-w-none"
				style={placementStyle(crop, picture, size)}
			/>
		</span>
	{/if}
{/snippet}

{#if user}
	<Dialog
		bind:open={profile.isOpen}
		title={t('title')}
		description={t('description')}
		size={picture ? 'lg' : 'md'}
		dismissible={!busy}
	>
		<!-- A drop anywhere in the dialog counts. -->
		<div
			role="presentation"
			class="relative"
			ondragenter={(e) => hasFiles(e) && dragDepth++}
			ondragleave={(e) => hasFiles(e) && (dragDepth = Math.max(0, dragDepth - 1))}
			ondragover={(e) => hasFiles(e) && e.preventDefault()}
			{ondrop}
		>
			<input
				bind:this={input}
				type="file"
				accept="image/*"
				class="sr-only"
				tabindex="-1"
				aria-hidden="true"
				data-testid="avatar-file"
				onchange={(e) => open(e.currentTarget.files?.[0])}
			/>

			{#if picture}
				<div class="flex flex-col gap-6 sm:flex-row sm:items-start">
					<div class="mx-auto w-full max-w-80 shrink-0 sm:mx-0 sm:w-72">
						<Cropper {picture} bind:crop bind:ref={stage} disabled={busy} />
						<p class="mt-1 text-center text-xs text-subtle">{t('crop.hint')}</p>
					</div>

					<!-- The detail as the product shows it: large, on a comment, on a card. -->
					<div class="min-w-0 flex-1" aria-hidden="true">
						<p class="mb-3 text-xs font-semibold tracking-wide text-subtle uppercase">
							{t('preview')}
						</p>
						<div class="flex items-center gap-4 sm:flex-col sm:items-stretch sm:gap-5">
							<div class="flex items-center gap-3">
								{@render preview(64)}
								<div class="hidden min-w-0 sm:block">
									<p class="truncate text-sm font-semibold text-fg">{user.name}</p>
									<p class="truncate text-xs text-muted">{user.email}</p>
								</div>
							</div>
							<div
								class="flex min-w-0 flex-1 items-start gap-2.5 rounded-xl border border-line bg-surface p-3"
							>
								{@render preview(32)}
								<div class="min-w-0">
									<p class="truncate text-[0.8125rem] font-semibold text-fg">{user.name}</p>
									<p class="truncate text-[0.8125rem] text-muted">{t('preview.comment')}</p>
								</div>
							</div>
							<div class="flex items-center gap-2 sm:rounded-xl sm:border sm:border-line sm:p-3">
								{@render preview(24)}
								{@render preview(20)}
								<span class="hidden truncate text-xs text-muted sm:inline">{user.name}</span>
							</div>
						</div>
					</div>
				</div>
			{:else}
				<div
					class="flex flex-col items-center gap-4 rounded-2xl border-2 border-dashed border-line-strong px-5 py-8 text-center"
				>
					<Avatar {user} size="2xl" />
					<div class="max-w-xs">
						<p class="text-base font-semibold text-fg">{user.name}</p>
						<p class="mt-1 text-[0.8125rem] leading-5 text-muted">
							{t(uploaded ? 'source.uploaded' : shown ? 'source.signIn' : 'source.none')}
						</p>
					</div>
					{#if opening}
						<p class="flex h-11 items-center gap-2 text-sm text-muted" role="status">
							<Spinner size={16} />
							{t('opening')}
						</p>
					{:else}
						<Button variant="primary" size="lg" icon={ImagePlus} onclick={choose} autofocus>
							{t(shown ? 'chooseOther' : 'choose')}
						</Button>
					{/if}
					<p class="text-xs leading-5 text-subtle touch:hidden">
						{t('dropHint')}<br />{t('pasteHint')}
					</p>
				</div>
			{/if}

			{#if error}
				<p
					class="mt-4 rounded-md bg-danger-soft px-3 py-2 text-[0.8125rem] text-danger-text"
					role="alert"
				>
					{error}
				</p>
			{/if}

			{#if dragDepth > 0}
				<div
					class="pointer-events-none absolute -inset-2 flex animate-fade-in items-center justify-center rounded-2xl border-2 border-dashed border-accent bg-raised/90 text-sm font-semibold text-accent-text"
				>
					<ImagePlus class="mr-2 size-5" aria-hidden="true" />
					{t('dropNow')}
				</div>
			{/if}
		</div>

		{#snippet footer()}
			{#if picture}
				<FormActions
					submit={t('save')}
					busy={saving}
					onsubmit={() => void save()}
					oncancel={() => profile.close()}
				>
					<Button variant="ghost" disabled={busy} onclick={choose}>{t('back')}</Button>
				</FormActions>
			{:else}
				{#if uploaded}
					<Button variant="ghost" icon={Trash2} class="mr-auto" loading={removing} onclick={remove}>
						{t('remove')}
					</Button>
				{/if}
				<Button disabled={busy} onclick={() => profile.close()}>{core('common.close')}</Button>
			{/if}
		{/snippet}
	</Dialog>
{/if}
