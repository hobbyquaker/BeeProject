<script lang="ts">
	/**
	 * Something to buy, written down in a second: name, how many, where, what for. Stays open for the
	 * next one. A pasted link becomes the article's link. Price and note are added in the item's own
	 * sheet, where there is time for them.
	 */
	import { Check, Minus, Plus } from '@lucide/svelte';
	import { tick, untrack } from 'svelte';
	import type { Id } from '$lib/api';
	import { Dialog, FormActions, IconButton, Select, Skeleton, toast } from '$lib/components/ui';
	import { nameFromUrl, vendorFromUrl, webUrl } from '$lib/features/shopping/logic';
	import { titleOf } from '$lib/features/task/title';
	import { t as shopping } from '$lib/features/shopping/messages';
	import type { ProjectShopping } from '$lib/features/shopping/store.svelte';
	import { t as core } from '$lib/i18n/index.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { t } from './messages';

	interface Props {
		open: boolean;
		shop: ProjectShopping;
		/** The shops on the list, and the one that is picked: offered first. */
		vendors: readonly string[];
		vendor: string | null;
	}
	let { open = $bindable(), shop, vendors, vendor }: Props = $props();

	let field = $state<HTMLInputElement>();
	let name = $state('');
	let url = $state<string | null>(null);
	let quantity = $state(1);
	let where = $state<string | null>(null);
	let taskId = $state<Id | null>(null);
	let saving = $state(false);
	let added = $state<string | null>(null);
	let missing = $state<string | null>(null);

	/** The shop one is in comes first. */
	const offered = $derived([
		...vendors.filter((v) => v === vendor),
		...vendors.filter((v) => v !== vendor)
	]);
	/** Open tasks, each followed by its subtasks. */
	const choices = $derived.by(() => {
		const all = tasks.inProject(shop.projectId).filter((x) => x.status_category !== 'done');
		const top = all.filter((x) => !all.some((p) => p.id === x.parent_id));
		return top.flatMap((x) => [x, ...all.filter((s) => s.parent_id === x.id)]);
	});
	$effect(() => {
		if (!open) return;
		untrack(() => {
			where = vendor || null;
			missing = added = null;
			if (!choices.some((x) => x.id === taskId))
				// What one is shopping for right now; alone it needs no question.
				taskId =
					shop.groups.find((g) => g.next)?.task.id ?? (choices.length === 1 ? choices[0].id : null);
		});
	});

	function onpaste(e: ClipboardEvent) {
		const link = webUrl(e.clipboardData?.getData('text'));
		if (!link) return;
		e.preventDefault();
		url = link;
		if (!name.trim()) name = nameFromUrl(link);
		void tick().then(() => field?.select());
	}

	async function add() {
		const text = name.trim();
		if (!text || saving) return;
		const task = choices.find((x) => x.id === taskId);
		if (!task) {
			missing = shopping('form.taskMissing');
			return;
		}
		saving = true;
		try {
			await shop.add(task.id, {
				name: text,
				quantity,
				...(url ? { url } : {}),
				...(where && !url ? { vendor: where } : {})
			});
			// Here and not as a toast, which would lie on the button for the next one.
			added = shopping('form.added', { name: text, ref: task.ref });
			name = '';
			url = null;
			quantity = 1;
			field?.focus();
		} catch (e) {
			toast.error(e);
		} finally {
			saving = false;
		}
	}
</script>

<Dialog bind:open title={t('shop.add')}>
	{#if !tasks.isLoaded(shop.projectId)}
		<Skeleton class="h-40 w-full" />
	{:else if choices.length === 0}
		<p class="text-base text-muted">{shopping('form.noTasks')}</p>
	{:else}
		<form
			class="flex flex-col gap-4"
			onsubmit={(e) => {
				e.preventDefault();
				void add();
			}}
		>
			<div class="flex items-center gap-2">
				<!-- svelte-ignore a11y_autofocus -->
				<input
					bind:this={field}
					bind:value={name}
					autofocus
					type="text"
					maxlength="300"
					autocomplete="off"
					autocapitalize="sentences"
					enterkeyhint="done"
					aria-label={shopping('form.name')}
					placeholder={shopping('form.name')}
					class="h-12 min-w-0 flex-1 bg-transparent text-xl font-medium text-fg outline-none placeholder:font-normal placeholder:text-subtle focus-visible:outline-none"
					{onpaste}
				/>
				<div
					class="flex shrink-0 items-center rounded-full bg-sunken"
					role="group"
					aria-label={shopping('form.quantity')}
				>
					<IconButton
						icon={Minus}
						label={t('shop.less')}
						tooltip={false}
						disabled={quantity <= 1}
						class="!rounded-full"
						onclick={() => quantity--}
					/>
					<span class="min-w-6 text-center text-base font-semibold tabular" aria-live="polite">
						{quantity}
					</span>
					<IconButton
						icon={Plus}
						label={t('shop.plus')}
						tooltip={false}
						class="!rounded-full"
						onclick={() => quantity++}
					/>
				</div>
			</div>

			{#if url}
				<p class="truncate text-sm text-muted">{vendorFromUrl(url)}</p>
			{:else if vendors.length > 0}
				<div
					class="-mx-5 flex [scrollbar-width:none] gap-2 overflow-x-auto px-5"
					role="group"
					aria-label={shopping('form.vendor')}
				>
					{#each offered as v (v)}
						<button
							type="button"
							aria-pressed={where === v}
							class="inline-flex h-11 shrink-0 items-center rounded-full border px-4 text-sm font-medium transition-colors {where ===
							v
								? 'border-accent bg-accent-soft text-accent-text'
								: 'border-line-strong bg-surface text-fg'}"
							onclick={() => (where = where === v ? null : v)}
						>
							{v}
						</button>
					{/each}
				</div>
			{/if}

			<Select
				bind:value={taskId}
				label={shopping('form.task')}
				placeholder={shopping('form.taskPlaceholder')}
				error={missing}
				onchange={() => (missing = null)}
				items={choices.map((x) => ({
					value: x.id,
					label: titleOf(x)
				}))}
			/>
			{#if added}
				<p class="flex items-center gap-2 text-sm font-medium text-success-text" role="status">
					<Check size={17} strokeWidth={2.6} class="shrink-0" aria-hidden="true" />{added}
				</p>
			{/if}
			<FormActions
				submit={shopping('form.addMore')}
				cancel={added ? core('common.close') : undefined}
				busy={saving}
				disabled={!name.trim()}
				oncancel={() => (open = false)}
			/>
		</form>
	{/if}
</Dialog>
