<script lang="ts">
	/** An address book entry: how to reach them, what is noted, where they were booked before. */
	import { MapPin, Pencil, Trash2, UserRound } from '@lucide/svelte';
	import { api, isApiError, type Contractor, type ContractorCommission } from '$lib/api';
	import type { Id } from '$lib/api';
	import {
		Button,
		confirm,
		Dialog,
		FormActions,
		Skeleton,
		TaskRef,
		toast
	} from '$lib/components/ui';
	import { Markdown } from '$lib/features/markdown';
	import { formatDate, t as core } from '$lib/i18n/index.svelte';
	import { projects } from '$lib/stores/projects.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import ContactLinks from './ContactLinks.svelte';
	import ContractorFields from './ContractorFields.svelte';
	import { commonTrades, appointmentText, money } from './format';
	import {
		amount,
		checkContractor,
		contractorData,
		contractorDraft,
		tradeSuggestions
	} from './logic';
	import { t } from './messages';
	import StateBadge from './StateBadge.svelte';
	import type { AddressBook } from './store.svelte';

	interface Props {
		/** The entry to show, `'new'` to add one, `null` when closed. */
		entry: Contractor | 'new' | null;
		book: AddressBook;
	}
	let { entry = $bindable(), book }: Props = $props();

	// What is shown stays while the dialog slides out.
	let shown = $state.raw<Contractor | 'new'>('new');
	let editing = $state(false);
	let draft = $state(contractorDraft());
	let errors = $state<Partial<Record<string, string>>>({});
	let saving = $state(false);
	let history = $state.raw<ContractorCommission[] | null>(null);
	let historyError = $state<unknown>(null);
	let archived = $state.raw<{ id: Id; name: string; currency: string }[]>([]);

	const contractor = $derived(
		shown === 'new' ? null : (book.list.find((c) => c.id === (shown as Contractor).id) ?? shown)
	);

	$effect(() => {
		const now = entry;
		if (!now) return;
		shown = now;
		editing = now === 'new';
		errors = {};
		draft = contractorDraft(now === 'new' ? null : now);
		history = historyError = null;
		if (now === 'new') return;
		const ctl = new AbortController();
		void load(now.id, ctl.signal);
		return () => ctl.abort();
	});

	async function load(id: Id, signal: AbortSignal) {
		try {
			const list = await api.contractors.commissions(id, { signal });
			// The amounts are in the currency of each task's project, archived ones included.
			if (list.some((x) => !projects.byId(x.task.project_id)))
				archived = await api.projects.list({ archived: true });
			if (!signal.aborted) history = list;
		} catch (e) {
			if (!signal.aborted) historyError = e;
		}
	}
	const projectOf = (id: Id) => projects.byId(id) ?? archived.find((p) => p.id === id);

	function edit() {
		draft = contractorDraft(contractor);
		errors = {};
		editing = true;
	}

	async function save() {
		if (saving) return;
		errors = Object.fromEntries(checkContractor(draft).map((f) => [f, t(`error.${f}`)]));
		if (Object.keys(errors).length > 0) return;
		saving = true;
		try {
			if (contractor) {
				await book.update(contractor.id, contractorData(draft));
				editing = false;
			} else {
				const added = await book.add(contractorData(draft));
				toast.success(t('book.added', { name: added.name }));
				entry = null;
			}
		} catch (e) {
			if (isApiError(e, 'validation') && Object.keys(e.fields).length)
				errors = { ...e.fields, ...(e.fields.website ? { website: t('error.website') } : {}) };
			else toast.error(e);
		} finally {
			saving = false;
		}
	}

	async function remove() {
		const c = contractor;
		if (!c) return;
		const ok = await confirm({
			title: t('book.deleteTitle', { name: c.name }),
			body: t('book.deleteBody'),
			danger: true,
			confirmLabel: core('common.remove')
		});
		if (!ok) return;
		try {
			await book.remove(c.id);
			entry = null;
			toast.success(t('book.removed', { name: c.name }));
		} catch (e) {
			toast.error(isApiError(e, 'conflict') ? t('book.inUse', { name: c.name }) : e);
		}
	}
</script>

<Dialog
	bind:open={() => entry !== null, (v) => !v && (entry = null)}
	title={editing
		? contractor
			? t('book.edit', { name: contractor.name })
			: t('book.new')
		: (contractor?.name ?? '')}
	description={editing ? undefined : (contractor?.trade ?? undefined)}
>
	{#if editing}
		<form
			id="contractor-form"
			novalidate
			onsubmit={(e) => {
				e.preventDefault();
				void save();
			}}
		>
			<ContractorFields
				bind:draft
				{errors}
				trades={tradeSuggestions(book.list, commonTrades())}
				autofocus="name"
				onsubmit={() => void save()}
			/>
		</form>
	{:else if contractor}
		<div class="flex flex-col gap-5">
			<div class="flex flex-col gap-2">
				{#if contractor.contact_person}
					<p class="flex items-center gap-1.5 text-[0.8125rem] text-fg">
						<UserRound size={13} class="text-muted" aria-hidden="true" />
						{contractor.contact_person}
					</p>
				{/if}
				<ContactLinks {contractor} />
				{#if contractor.address}
					<p class="flex items-start gap-1.5 text-[0.8125rem] whitespace-pre-line text-muted">
						<MapPin size={13} class="mt-0.5 shrink-0" aria-hidden="true" />
						{contractor.address}
					</p>
				{/if}
				{#if !contractor.phone && !contractor.email && !contractor.website && !contractor.address}
					<p class="text-[0.8125rem] text-muted">{t('book.noContact')}</p>
				{/if}
			</div>
			{#if contractor.note}<Markdown source={contractor.note} size="sm" />{/if}
			<section>
				<h3 class="mb-2 text-sm font-semibold text-fg">{t('book.history')}</h3>
				{#if historyError}
					<p class="text-[0.8125rem] text-muted">{errorMessage(historyError)}</p>
				{:else if !history}
					<Skeleton class="h-14 w-full rounded-lg" />
				{:else if history.length === 0}
					<p class="text-[0.8125rem] text-muted">{t('book.historyNone')}</p>
				{:else}
					<ul class="divide-y divide-line overflow-hidden rounded-lg border border-line bg-surface">
						{#each history as { commission: c, task } (c.id)}
							{const project = $derived(projectOf(task.project_id))}
							<li>
								<a
									href="/t/{task.ref}"
									class="flex items-start gap-3 px-3 py-2.5 -outline-offset-2 transition-colors hover:bg-hover"
								>
									<span class="min-w-0 flex-1">
										<span class="block leading-5 font-medium text-fg">{c.title || task.title}</span>
										<span
											class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted"
										>
											<StateBadge commission={c} />
											<TaskRef ref={task.ref} />
											{#if project}<span>{project.name}</span>{/if}
											<span>
												{c.appointment_start ? appointmentText(c) : formatDate(c.created_at)}
											</span>
										</span>
									</span>
									{#if amount(c) !== null && project}
										<span
											class="shrink-0 font-medium tabular {c.state === 'rejected'
												? 'text-subtle line-through'
												: 'text-fg'}"
										>
											{money(amount(c), project.currency)}
										</span>
									{/if}
								</a>
							</li>
						{/each}
					</ul>
				{/if}
			</section>
		</div>
	{/if}

	{#snippet footer()}
		{#if editing}
			<FormActions
				form="contractor-form"
				submit={contractor ? core('common.save') : core('common.create')}
				busy={saving}
				oncancel={() => (contractor ? (editing = false) : (entry = null))}
			/>
		{:else}
			<Button variant="ghost" icon={Trash2} class="mr-auto" onclick={() => void remove()}>
				{core('common.remove')}
			</Button>
			<Button icon={Pencil} onclick={edit}>{core('common.edit')}</Button>
		{/if}
	{/snippet}
</Dialog>
