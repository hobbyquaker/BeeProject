<script lang="ts">
	/**
	 * The project's statuses: the board's columns (D-3). Order by dragging the grip or with the
	 * arrow keys on it; name, colour and kind are edited in place.
	 */
	import { GripVertical, Lock, Plus, Trash2 } from '@lucide/svelte';
	import { onDestroy, tick } from 'svelte';
	import {
		api,
		STATUS_CATEGORIES,
		type ProjectDetail,
		type Status,
		type StatusCategory,
		type StatusUpdate
	} from '$lib/api';
	import {
		Button,
		Card,
		ColorPicker,
		confirm,
		IconButton,
		Input,
		Select,
		StatusDot,
		toast,
		Tooltip
	} from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import {
		categoryEffect,
		dropIndex,
		insertIndex,
		isLastDone,
		moveItem,
		rowShift,
		settleOffset,
		type RowBox
	} from '../logic';
	import { t } from '../messages';
	import DeleteStatusDialog from './DeleteStatusDialog.svelte';
	import Explainer from './Explainer.svelte';
	import InlineName from './InlineName.svelte';
	import ReadonlyNote from './ReadonlyNote.svelte';
	import SettingsSection from '$lib/components/settings/SettingsSection.svelte';

	let { project }: { project: ProjectDetail } = $props();

	const isOwner = $derived(project.role === 'owner');
	const statuses = $derived(project.statuses);
	const counts = $derived.by(() => {
		const map: Record<number, number> = {};
		for (const x of tasks.inProject(project.id)) map[x.status_id] = (map[x.status_id] ?? 0) + 1;
		return map;
	});
	const countsKnown = $derived(tasks.isLoaded(project.id));

	const kinds = $derived(
		STATUS_CATEGORIES.map((c) => ({ value: c, label: core(`category.${c}`) }))
	);

	// ── Changing one column ──

	async function update(status: Status, data: StatusUpdate) {
		const before = currentProject.statuses;
		currentProject.patch({
			statuses: before.map((s) => (s.id === status.id ? { ...s, ...data } : s))
		});
		try {
			await api.statuses.update(status.id, data);
		} catch (e) {
			toast.error(e);
			void currentProject.refresh();
		}
	}

	async function changeKind(status: Status, category: StatusCategory | null) {
		if (!category || category === status.category) return;
		const count = counts[status.id] ?? 0;
		const effect = categoryEffect(status.category, category);
		if (
			effect &&
			count > 0 &&
			!(await confirm({
				title: t('effect.title', { name: status.name }),
				body: t(`effect.${effect}`, { count }),
				confirmLabel: t('effect.confirm')
			}))
		)
			return;
		await update(status, { category });
		// The tasks in it carry the kind of their column too.
		if (count > 0) void tasks.loadProject(project.id, { force: true }).catch(() => {});
	}

	// ── Order ──

	let list = $state<HTMLUListElement>();
	let announcement = $state('');
	let orderTimer: ReturnType<typeof setTimeout> | undefined;

	function applyOrder(from: number, to: number, wait = 0) {
		if (from === to || to < 0 || to >= statuses.length) return;
		const name = statuses[from].name;
		const next = moveItem(statuses, from, to).map((s, i) => ({ ...s, position: i }));
		currentProject.patch({ statuses: next });
		announcement = t('columns.moved', { name, position: to + 1, count: next.length });
		clearTimeout(orderTimer);
		pendingOrder = { projectId: project.id, ids: next.map((s) => s.id) };
		// Several key presses in a row become one request.
		orderTimer = setTimeout(saveOrder, wait);
	}

	let pendingOrder: { projectId: number; ids: number[] } | null = null;
	async function saveOrder() {
		clearTimeout(orderTimer);
		const order = pendingOrder;
		pendingOrder = null;
		if (!order) return;
		try {
			await api.statuses.reorder(order.projectId, order.ids);
		} catch (e) {
			toast.error(e);
			void currentProject.refresh();
		}
	}
	onDestroy(() => void saveOrder());

	async function onGripKey(e: KeyboardEvent, index: number) {
		if (drag) {
			if (e.key === 'Escape') {
				e.preventDefault();
				drag = null;
			}
			return;
		}
		const step = e.key === 'ArrowUp' ? -1 : e.key === 'ArrowDown' ? 1 : 0;
		if (!step) return;
		e.preventDefault();
		const grip = e.currentTarget as HTMLElement;
		applyOrder(index, index + step, 500);
		await tick();
		// Moving the row in the page drops the focus.
		grip.focus();
	}

	interface Drag {
		id: number;
		from: number;
		to: number;
		dy: number;
		rows: RowBox[];
		startY: number;
		pointerY: number;
		scroller: HTMLElement | null;
		settling: boolean;
	}
	let drag = $state<Drag | null>(null);
	let frame = 0;

	function onGripDown(e: PointerEvent, index: number) {
		if (e.button !== 0 || !list || drag) return;
		const grip = e.currentTarget as HTMLElement;
		grip.setPointerCapture(e.pointerId);
		const scroller = list.closest('main');
		const rows = [...list.children].map((el) => ({
			top: (el as HTMLElement).offsetTop,
			height: (el as HTMLElement).offsetHeight
		}));
		drag = {
			id: statuses[index].id,
			from: index,
			to: index,
			dy: 0,
			rows,
			startY: e.clientY + (scroller?.scrollTop ?? 0),
			pointerY: e.clientY,
			scroller,
			settling: false
		};
		frame = requestAnimationFrame(autoScroll);
	}

	function follow() {
		if (!drag || drag.settling) return;
		const { rows, from } = drag;
		const last = rows[rows.length - 1];
		const dy = drag.pointerY + (drag.scroller?.scrollTop ?? 0) - drag.startY;
		drag.dy = Math.min(
			Math.max(dy, rows[0].top - rows[from].top),
			last.top + last.height - rows[from].top - rows[from].height
		);
		drag.to = dropIndex(rows, from, drag.dy);
	}

	/** Near the edge of the page the list scrolls along. */
	function autoScroll() {
		if (!drag || drag.settling) return;
		const box = drag.scroller?.getBoundingClientRect();
		if (box && drag.scroller) {
			const edge = 56;
			const speed =
				drag.pointerY < box.top + edge
					? drag.pointerY - box.top - edge
					: drag.pointerY > box.bottom - edge
						? drag.pointerY - box.bottom + edge
						: 0;
			if (speed) {
				drag.scroller.scrollTop += speed / 5;
				follow();
			}
		}
		frame = requestAnimationFrame(autoScroll);
	}
	onDestroy(() => cancelAnimationFrame(frame));

	function onGripMove(e: PointerEvent) {
		if (!drag) return;
		drag.pointerY = e.clientY;
		follow();
	}

	function onGripUp() {
		if (!drag || drag.settling) return;
		const { id, to, from, rows } = drag;
		drag.settling = true;
		drag.dy = settleOffset(rows, from, to);
		setTimeout(() => {
			// The list may have changed meanwhile (someone else added a column).
			const now = statuses.findIndex((s) => s.id === id);
			drag = null;
			if (now === from) applyOrder(from, to);
		}, 160);
	}

	function rowStyle(index: number): string | undefined {
		if (!drag) return undefined;
		if (index === drag.from) return `transform: translateY(${drag.dy}px)`;
		return `transform: translateY(${rowShift(drag.rows, drag.from, drag.to, index)}px)`;
	}

	// ── New column ──

	let newName = $state('');
	let newKind = $state<StatusCategory>('ready');
	let newColor = $state<string | null>(null);
	let adding = $state(false);
	const kindColor: Record<StatusCategory, string> = {
		backlog: '#9a8f85',
		ready: '#3b82f6',
		active: '#f08a00',
		done: '#2e9e62'
	};
	const color = $derived(newColor ?? kindColor[newKind]);

	async function add(e: SubmitEvent) {
		e.preventDefault();
		if (!newName.trim() || adding) return;
		adding = true;
		try {
			await saveOrder();
			const at = insertIndex(statuses, newKind);
			const status = await api.statuses.create(project.id, {
				name: newName.trim(),
				category: newKind,
				color
			});
			newName = '';
			newColor = null;
			// The server appends it; behind "Done" is rarely where it belongs.
			const others = currentProject.statuses.filter((s) => s.id !== status.id);
			const next = [...others.slice(0, at), status, ...others.slice(at)];
			currentProject.patch({ statuses: next.map((s, i) => ({ ...s, position: i })) });
			if (at < others.length)
				await api.statuses.reorder(
					project.id,
					next.map((s) => s.id)
				);
		} catch (err) {
			toast.error(err);
			void currentProject.refresh();
		} finally {
			adding = false;
		}
	}

	// ── Deleting ──

	let deleting = $state<Status | null>(null);
	let deleteOpen = $state(false);
</script>

<div class="flex flex-col gap-8">
	{#if !isOwner}<ReadonlyNote text={t('readonly.owner')} />{/if}

	<SettingsSection title={t('columns.title')} description={t('columns.body')}>
		<Card padding="none">
			<ul bind:this={list} class="relative {drag ? 'select-none' : ''}">
				{#each statuses as status, i (status.id)}
					{const dragged = $derived(drag?.id === status.id)}
					{const locked = $derived(isLastDone(statuses, status.id))}
					<li
						class="flex flex-wrap items-start gap-x-1.5 gap-y-2 border-b border-line px-2 py-2.5 sm:flex-nowrap sm:px-3
						{dragged
							? 'relative z-10 !rounded-lg !border-transparent bg-surface shadow-lg ring-1 ring-line-strong'
							: ''}
						{drag && (!dragged || drag.settling) ? 'transition-transform duration-150 ease-out' : ''}"
						style={rowStyle(i)}
					>
						{#if isOwner}
							<button
								type="button"
								class="flex h-9 w-7 shrink-0 touch-none items-center justify-center rounded-md text-subtle hover:bg-hover hover:text-fg touch:h-11 touch:w-9 {dragged
									? 'cursor-grabbing'
									: 'cursor-grab'}"
								aria-label={t('columns.move', { name: status.name })}
								onpointerdown={(e) => onGripDown(e, i)}
								onpointermove={onGripMove}
								onpointerup={onGripUp}
								onpointercancel={() => (drag = null)}
								onkeydown={(e) => onGripKey(e, i)}
							>
								<GripVertical size={16} aria-hidden="true" />
							</button>
						{/if}
						<ColorPicker
							label={t('columns.color', { name: status.name })}
							value={status.color}
							disabled={!isOwner}
							onchange={(c) => update(status, { color: c })}
						>
							{#snippet icon()}
								<StatusDot
									category={status.category}
									color={status.color}
									size={18}
									label={core(`category.${status.category}`)}
								/>
							{/snippet}
						</ColorPicker>
						<InlineName
							value={status.name}
							label={t('columns.name')}
							disabled={!isOwner}
							save={(name) => update(status, { name })}
							class="flex-1"
						/>
						<div
							class="flex items-center gap-3 max-sm:order-last max-sm:w-full {isOwner
								? 'max-sm:pl-[4.375rem] touch:max-sm:pl-[5.75rem]'
								: 'max-sm:pl-[2.625rem]'}"
						>
							<Select
								aria-label={t('columns.kind', { name: status.name })}
								items={kinds}
								bind:value={() => status.category, (c) => void changeKind(status, c)}
								disabled={!isOwner || locked}
								class="w-32 shrink-0"
							/>
							<span class="w-24 text-[0.8125rem] text-muted tabular sm:text-right">
								{countsKnown ? t('columns.tasks', { count: counts[status.id] ?? 0 }) : ''}
							</span>
						</div>
						{#if isOwner}
							{#if locked}
								<Tooltip text={t('columns.lastDone')} side="left">
									<button
										type="button"
										class="flex size-9 shrink-0 cursor-help items-center justify-center rounded-md text-subtle touch:size-11"
										aria-label={t('columns.lastDone')}
										onclick={() => toast.info(t('columns.lastDone'))}
									>
										<Lock size={16} strokeWidth={1.9} aria-hidden="true" />
									</button>
								</Tooltip>
							{:else}
								<IconButton
									icon={Trash2}
									label={t('columns.delete', { name: status.name })}
									class="hover:!text-danger-text"
									onclick={() => {
										deleting = status;
										deleteOpen = true;
									}}
								/>
							{/if}
						{/if}
					</li>
				{/each}
			</ul>
			{#if isOwner}
				<form
					onsubmit={add}
					class="flex flex-wrap items-end gap-x-1.5 gap-y-3 rounded-b-xl bg-sunken/60 px-2 py-3.5 sm:flex-nowrap sm:px-3"
				>
					<div class="w-7 max-sm:hidden"></div>
					<ColorPicker
						label={t('columns.newColor')}
						bind:value={() => color, (c) => (newColor = c)}
					>
						{#snippet icon()}
							<StatusDot category={newKind} {color} size={18} />
						{/snippet}
					</ColorPicker>
					<Input
						label={t('columns.new')}
						placeholder={t('columns.newPlaceholder')}
						bind:value={newName}
						maxlength={50}
						autocomplete="off"
						class="flex-1"
					/>
					<div
						class="flex items-end gap-3 max-sm:w-full max-sm:flex-wrap max-sm:pl-[2.625rem] touch:max-sm:pl-[3.125rem]"
					>
						<Select
							label={t('columns.newKind')}
							items={kinds}
							bind:value={newKind}
							class="shrink-0 max-sm:w-full sm:w-32"
						/>
						<Button type="submit" icon={Plus} loading={adding} disabled={!newName.trim()}>
							{t('columns.add')}
						</Button>
					</div>
				</form>
			{/if}
		</Card>
		<p class="sr-only" aria-live="polite">{announcement}</p>
	</SettingsSection>

	<Explainer
		title={t('columns.kinds')}
		intro={t('columns.kindsBody')}
		items={STATUS_CATEGORIES.map((c) => ({
			key: c,
			term: core(`category.${c}`),
			text: t(`kind.${c}`)
		}))}
	>
		{#snippet icon(c)}<StatusDot category={c} size={15} />{/snippet}
	</Explainer>
</div>

{#if deleting}
	<DeleteStatusDialog
		bind:open={deleteOpen}
		status={deleting}
		{statuses}
		count={counts[deleting.id] ?? 0}
	/>
{/if}
