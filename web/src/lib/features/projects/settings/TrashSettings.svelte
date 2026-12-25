<script lang="ts">
	/** The deleted tasks of the project: bring them back, or (owners) delete them for good. */
	import { Trash2, Undo2 } from '@lucide/svelte';
	import { api, isApiError, type ProjectDetail, type TaskLink, type TrashedTask } from '$lib/api';
	import SettingsSection from '$lib/components/settings/SettingsSection.svelte';
	import {
		Button,
		Card,
		confirm,
		EmptyState,
		ErrorState,
		IconButton,
		Skeleton,
		TaskRef,
		toast
	} from '$lib/components/ui';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { titleOf } from '$lib/features/task/title';
	import { formatDateTime, formatRelative } from '$lib/i18n/index.svelte';
	import { onLive, onLiveReconnect } from '$lib/stores/live.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { t } from '../messages';

	let { project }: { project: ProjectDetail } = $props();

	const projectId = $derived(project.id);
	const isOwner = $derived(project.role === 'owner');
	let list = $state.raw<TrashedTask[] | null>(null);
	let error = $state<unknown>(null);
	let busy = $state<number | null>(null);
	/** The newest request; answers to older ones are dropped. */
	let request = 0;

	async function load() {
		const mine = ++request;
		try {
			const got = await api.trash.list(projectId);
			if (mine !== request) return;
			list = got;
			error = null;
		} catch (e) {
			if (mine === request) error = e;
		}
	}
	$effect(() => {
		void projectId;
		list = null;
		void load();
	});
	onLive('trash.changed', (e) => {
		if (e.project_id === projectId) void load();
	});
	onLiveReconnect(() => void load());

	/** All that the name needs of the parent. */
	const parentOf = (x: TrashedTask) =>
		x.parent_title ? ({ ref: '', title: x.parent_title } as TaskLink) : null;
	const nameOf = (x: TrashedTask) => titleOf({ title: x.title, parent_id: null }, parentOf(x));
	const daysLeft = (x: TrashedTask) =>
		Math.max(0, Math.ceil((Date.parse(x.expires_at) - Date.now()) / 86_400_000));

	const rest = (x: TrashedTask) =>
		[
			...(x.subtask_count ? [t('trash.subtasks', { count: x.subtask_count })] : []),
			t('trash.left', { count: daysLeft(x) })
		].join(' · ');

	async function run(x: TrashedTask, action: () => Promise<void>) {
		busy = x.task_id;
		try {
			await action();
			list = list?.filter((y) => y.task_id !== x.task_id) ?? null;
		} catch (e) {
			// Somebody else was faster: the list says what is still there.
			if (!isApiError(e, 'not_found')) toast.error(e);
			void load();
		} finally {
			busy = null;
		}
	}

	const restore = (x: TrashedTask) =>
		run(x, async () => {
			tasks.setDetail(await api.trash.restore(x.task_id));
			toast.success(t('trash.restored', { ref: x.ref }), {
				action: { label: t('trash.show'), run: () => void taskPanel.open(x.ref) }
			});
		});

	async function purge(x: TrashedTask) {
		const ok = await confirm({
			title: t('trash.purgeTitle', { name: nameOf(x) }),
			body: t('trash.purgeBody'),
			confirmLabel: t('trash.purge'),
			danger: true
		});
		if (ok) await run(x, () => api.trash.purge(x.task_id));
	}
</script>

<SettingsSection title={t('trash.title')} description={t('trash.body')}>
	<Card padding="none">
		{#if error && !list}
			<ErrorState {error} onretry={() => void load()} size="sm" class="py-8" />
		{:else if !list}
			<div class="flex flex-col gap-3 p-5"><Skeleton class="h-9" /><Skeleton class="h-9" /></div>
		{:else if list.length === 0}
			<EmptyState
				size="sm"
				title={t('trash.empty')}
				description={t('trash.emptyHint')}
				class="py-8"
			/>
		{:else}
			<ul data-testid="trash">
				{#each list as x (x.task_id)}
					<li
						class="flex flex-wrap items-center gap-x-3 gap-y-2.5 border-b border-line px-4 py-3 last:border-0 sm:flex-nowrap sm:px-5"
					>
						<div class="min-w-0 flex-1 max-sm:basis-full">
							<p class="flex min-w-0 items-baseline gap-2 text-sm font-medium text-fg">
								<TaskRef ref={x.ref} />
								<span class="min-w-0 break-words">
									<TaskTitle task={{ title: x.title, parent_id: null }} parent={parentOf(x)} wrap />
								</span>
							</p>
							<p class="mt-0.5 text-[0.8125rem] text-pretty text-muted">
								<time datetime={x.deleted_at} title={formatDateTime(x.deleted_at)}>
									{x.deleted_by
										? t('trash.by', {
												name: x.deleted_by.name,
												when: formatRelative(x.deleted_at)
											})
										: t('trash.when', { when: formatRelative(x.deleted_at) })}
								</time>
								· {rest(x)}
							</p>
						</div>
						<Button
							size="sm"
							icon={Undo2}
							class="touch:!h-11"
							disabled={busy !== null}
							aria-label={t('trash.restoreName', { name: nameOf(x) })}
							onclick={() => void restore(x)}
						>
							{t('trash.restore')}
						</Button>
						{#if isOwner}
							<IconButton
								icon={Trash2}
								label={t('trash.purgeName', { name: nameOf(x) })}
								class="hover:!text-danger-text"
								disabled={busy !== null}
								onclick={() => void purge(x)}
							/>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</Card>
</SettingsSection>
