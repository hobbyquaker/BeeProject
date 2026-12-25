<script lang="ts">
	/**
	 * The sheet behind the "+": type, done. Project, column and "I'll do it" are set already.
	 * Task 15 builds a capture dialog for the desktop; this one is made for the thumb and the camera.
	 */
	import { Camera, Image, UserCheck, UserPlus, X } from '@lucide/svelte';
	import {
		Dialog,
		FormActions,
		ProjectMark,
		ProjectTile,
		Select,
		StatusDot,
		toast
	} from '$lib/components/ui';
	import { newTaskProject } from '$lib/features/all/filter.svelte';
	import { projectOf } from '$lib/stores/allProjects.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { capture } from './capture.svelte';
	import { t } from './messages';

	/** In the views over all projects one says here which of them it is for. */
	let { all = false }: { all?: boolean } = $props();

	let camera = $state<HTMLInputElement>();
	let gallery = $state<HTMLInputElement>();
	let field = $state<HTMLTextAreaElement>();

	const project = $derived(projectOf(capture.projectId));
	/** Alone in a project nobody needs to say whose task it is. */
	const shared = $derived((project?.members.length ?? 0) > 1);
	const statuses = $derived(
		(project?.statuses ?? [])
			.filter((s) => s.category !== 'done')
			.map((s) => ({ value: s.id, label: s.name }))
	);

	async function save() {
		try {
			const done = await capture.save(shared && capture.mine ? (session.user?.id ?? null) : null);
			if (!done) return;
			const { task, failed } = done;
			const open = { label: t('new.open'), run: () => void taskPanel.open(task.ref) };
			if (failed.length)
				toast.error(t('new.photoFailed'), { description: errorMessage(failed[0]), action: open });
			else toast.success(t('new.created', { ref: task.ref }), { action: open });
		} catch (e) {
			toast.error(e);
			field?.focus();
		}
	}
	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'Enter' || e.isComposing) return;
		e.preventDefault();
		void save();
	}
	function pick(e: Event & { currentTarget: HTMLInputElement }) {
		capture.add(e.currentTarget.files ?? []);
		e.currentTarget.value = '';
	}
	// A long title wraps instead of running out of sight.
	$effect(() => {
		void capture.title;
		if (!field) return;
		field.style.height = 'auto';
		field.style.height = `${field.scrollHeight}px`;
	});
	const chip =
		'inline-flex h-11 items-center gap-2 rounded-full border px-4 text-sm font-medium transition-colors active:scale-[0.98]';
</script>

<Dialog
	bind:open={capture.open}
	title={t(capture.parent ? 'new.subtask' : 'new.title')}
	description={capture.parent ? t('new.subtaskOf', { title: capture.parent.title }) : undefined}
	dismissible={!capture.saving}
>
	<form
		class="flex flex-col gap-4"
		onsubmit={(e) => {
			e.preventDefault();
			void save();
		}}
	>
		<!-- svelte-ignore a11y_autofocus -->
		<textarea
			bind:this={field}
			bind:value={capture.title}
			autofocus
			rows="1"
			maxlength="500"
			enterkeyhint="done"
			autocapitalize="sentences"
			placeholder={t('new.placeholder')}
			aria-label={t('new.what')}
			class="max-h-40 w-full resize-none bg-transparent text-xl leading-snug font-medium text-fg outline-none placeholder:font-normal placeholder:text-subtle focus-visible:outline-none"
			{onkeydown}></textarea>

		{#if capture.pictures.length > 0}
			<ul class="flex gap-2 overflow-x-auto pt-1 pb-0.5">
				{#each capture.pictures as p, i (p.url)}
					<li class="relative shrink-0">
						<img src={p.url} alt="" class="size-20 rounded-lg bg-sunken object-cover" />
						<button
							type="button"
							class="absolute top-0 right-0 flex size-9 items-start justify-end p-1"
							aria-label={t('new.removePhoto', { n: i + 1 })}
							onclick={() => capture.remove(p)}
						>
							<span
								class="flex size-6 items-center justify-center rounded-full bg-black/60 text-white"
							>
								<X size={14} strokeWidth={2.6} aria-hidden="true" />
							</span>
						</button>
					</li>
				{/each}
			</ul>
		{/if}

		<div class="flex flex-wrap gap-2">
			<button
				type="button"
				class="{chip} border-line-strong bg-surface text-fg"
				onclick={() => camera?.click()}
			>
				<Camera size={18} aria-hidden="true" />{t('new.photo')}
			</button>
			<button
				type="button"
				class="{chip} border-line-strong bg-surface text-fg"
				onclick={() => gallery?.click()}
			>
				<Image size={18} aria-hidden="true" />{t('new.picture')}
			</button>
			{#if shared}
				<button
					type="button"
					aria-pressed={capture.mine}
					class="{chip} {capture.mine
						? 'border-accent bg-accent-soft text-accent-text'
						: 'border-line-strong bg-surface text-muted'}"
					onclick={() => (capture.mine = !capture.mine)}
				>
					{#if capture.mine}<UserCheck size={18} aria-hidden="true" />{:else}<UserPlus
							size={18}
							aria-hidden="true"
						/>{/if}
					{t('new.forMe')}
				</button>
			{/if}
		</div>

		<div class="flex items-center gap-3">
			{#if all && !capture.parent}
				<Select
					value={capture.projectId}
					items={newTaskProject.options.map((p) => ({ value: p.id, label: p.name }))}
					aria-label={t('new.project')}
					class="min-w-0 flex-1"
					onchange={(id) => {
						newTaskProject.choose(id);
						capture.choose(id);
					}}
				>
					{#snippet item(it)}
						{const p = $derived(projectOf(it.value))}
						{#if p}<ProjectMark project={p} as="chip" />{/if}
						<span class="truncate">{it.label}</span>
					{/snippet}
				</Select>
			{:else if project}
				<span class="flex min-w-0 flex-1 items-center gap-2 text-sm text-muted">
					<ProjectTile {project} size="sm" />
					<span class="truncate">{project.name}</span>
				</span>
			{/if}
			<Select
				bind:value={capture.statusId}
				items={statuses}
				aria-label={t('new.status')}
				class="w-40 shrink-0"
			>
				{#snippet item(it)}
					{const s = $derived(project?.statuses.find((x) => x.id === it.value))}
					{#if s}<StatusDot category={s.category} color={s.color} label="" />{/if}
					<span class="truncate">{it.label}</span>
				{/snippet}
			</Select>
		</div>

		<FormActions
			submit={t(capture.parent ? 'new.createSubtask' : 'new.create')}
			busy={capture.saving}
			disabled={!capture.title.trim()}
			oncancel={() => (capture.open = false)}
		/>
	</form>
	<input
		bind:this={camera}
		type="file"
		accept="image/*"
		capture="environment"
		class="hidden"
		tabindex="-1"
		aria-hidden="true"
		onchange={pick}
	/>
	<input
		bind:this={gallery}
		type="file"
		accept="image/*"
		multiple
		class="hidden"
		tabindex="-1"
		aria-hidden="true"
		onchange={pick}
	/>
</Dialog>
