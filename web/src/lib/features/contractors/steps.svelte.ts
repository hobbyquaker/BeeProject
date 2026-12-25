/**
 * Doing the next step of a booking: one click where that is enough, a small question (the price,
 * the date, the final amount) where it is not. Every step can be taken back from its toast.
 *
 *   const step = new StepRunner(() => commission, () => store, { edit });
 *   <Button onclick={() => step.start(kind)}>…</Button>
 *   {#if step.asking}<StepQuestion {step} … />{/if}
 */
import type { Commission, CommissionUpdate, Id, Payment, PaymentCreate } from '$lib/api';
import { confirm, toast } from '$lib/components/ui';
import { t as core } from '$lib/i18n/index.svelte';
import { money, nameOf, names } from './format';
import { lastPayments, rivals, type StepKind } from './logic';
import { t } from './messages';
import { makeSubtask } from './moves.svelte';
import { attempt, type CommissionData } from './store.svelte';

/** Say what happened and offer the way back. */
function tell(message: string, undo: () => Promise<unknown>) {
	toast.success(message, {
		action: { label: core('common.undo'), run: () => void attempt(undo()) }
	});
}

/** Change a booking and say so. `false` when it failed (the error is shown). */
export async function apply(
	store: CommissionData,
	c: Commission,
	data: CommissionUpdate
): Promise<boolean> {
	let now = c;
	if (!(await attempt(store.update(c, data).then((r) => (now = r))))) return false;
	const p = { who: nameOf(c), title: c.title };
	const undo = () => store.restore([c], now.added_payment_id);
	if (now.added_payment_id !== undefined) tell(t('did.paid', p), undo);
	else if (data.state && data.state !== c.state)
		tell(
			t(data.state === 'planned' && !c.title ? 'did.plannedPlain' : `did.${data.state}`, p),
			undo
		);
	else if (data.appointment_start) toast.success(t('did.date', p));
	return true;
}

/** Enter a payment: a deposit, a part, the rest. */
export async function pay(
	store: CommissionData,
	c: Commission,
	data: PaymentCreate,
	currency: string
): Promise<boolean> {
	let added: Payment[] = [];
	if (!(await attempt(store.pay(c, [data]).then((r) => (added = r))))) return false;
	const covered = c.open_cents !== null && data.amount_cents >= c.open_cents;
	tell(
		covered
			? t('did.paid', { who: nameOf(c) })
			: t('did.payment', { who: nameOf(c), money: money(data.amount_cents, currency) }),
		() => store.unpay(added.map((p) => p.id))
	);
	return true;
}

/** Remove these payments; the way back enters the same ones again. */
export async function unpay(
	store: CommissionData,
	c: Commission,
	payments: readonly Payment[] = lastPayments(c)
): Promise<boolean> {
	const ids: Id[] = payments.map((p) => p.id);
	if (!(await attempt(store.unpay(ids)))) return false;
	tell(t('did.unpaid', { who: nameOf(c) }), () => store.pay(c, payments));
	return true;
}

/** Book this one, and ask what to do with the other offers for the same job. */
export async function book(store: CommissionData, c: Commission): Promise<void> {
	const others = rivals(c, store.ofTask(c.task_id));
	if (others.length === 0) {
		await apply(store, c, { state: 'commissioned' });
		return;
	}
	if (!(await attempt(store.update(c, { state: 'commissioned' })))) return;
	const reject = await confirm({
		title: t('book.title', { who: nameOf(c), names: names(others), count: others.length }),
		body: t('book.body', { names: names(others) }),
		confirmLabel: t('book.yes'),
		cancelLabel: t('book.no')
	});
	if (reject && !(await attempt(store.reject(others)))) return;
	tell(t('did.commissioned', { who: nameOf(c) }), () =>
		store.restore(reject ? [c, ...others] : [c])
	);
}

export async function turnDown(store: CommissionData, list: readonly Commission[]): Promise<void> {
	if (await attempt(store.reject(list)))
		tell(t('did.rejected', { who: names(list) }), () => store.restore(list));
}

export async function remove(store: CommissionData, c: Commission): Promise<void> {
	try {
		const undo = await store.remove(c);
		toast.info(c.title ? t('did.removed', { title: c.title }) : t('did.removedPlain'), {
			action: { label: core('common.undo'), run: () => void attempt(undo()) }
		});
	} catch (e) {
		toast.error(e);
	}
}

/** `name`: what the subtask is called that the booking gets. */
export type Question = 'quote' | 'date' | 'final' | 'pay' | 'name';

export class StepRunner {
	asking = $state<Question | null>(null);
	/** The form for a payment is open: for a new one, or to correct this one. */
	paying = $state.raw<'new' | Payment | null>(null);
	busy = $state(false);
	#commission: () => Commission;
	#store: () => CommissionData;
	#edit: () => void;

	constructor(
		commission: () => Commission,
		store: () => CommissionData,
		hooks: { edit: () => void }
	) {
		this.#commission = commission;
		this.#store = store;
		this.#edit = hooks.edit;
	}
	get commission() {
		return this.#commission();
	}

	async run(change: () => Promise<unknown>): Promise<void> {
		if (this.busy) return;
		this.busy = true;
		try {
			await change();
		} finally {
			this.busy = false;
		}
	}

	/** Make the work a subtask of its own. */
	split(): void {
		const { title } = this.commission;
		if (title) void this.splitAs(title);
		else this.asking = 'name';
	}
	async splitAs(title: string): Promise<void> {
		await this.run(async () => {
			if (await makeSubtask(this.#store(), this.commission, title)) this.asking = null;
		});
	}

	start(kind: StepKind): void {
		const c = this.commission;
		const store = this.#store();
		switch (kind) {
			case 'find':
				return this.#edit();
			case 'ask':
				return void this.run(() => apply(store, c, { state: 'requested' }));
			case 'wait_quote':
			case 'chase':
				this.asking = 'quote';
				return;
			case 'decide':
			case 'compare':
				return void this.run(() => book(store, c));
			case 'turn_down':
				return void this.run(() => turnDown(store, [c]));
			case 'drop':
				return void this.run(() => remove(store, c));
			case 'make_appointment':
			case 'appointment':
				this.asking = 'date';
				return;
			case 'running':
			case 'confirm_done':
				this.asking = 'final';
				return;
			case 'pay':
				if (c.final_cents === null) this.asking = 'pay';
				else void this.run(() => apply(store, c, { paid: true }));
		}
	}

	/** The answer to the question. */
	async answer(data: CommissionUpdate): Promise<void> {
		await this.run(async () => {
			if (await apply(this.#store(), this.commission, data)) this.asking = null;
		});
	}
}
