/**
 * The mock's service providers and bookings (docs/api.md, *Contractors and commissions*), apart
 * from `mock.ts` to keep that readable. The order of the groups is simplified like the todo's.
 */
import type * as T from '$lib/api/types';
import { sums } from '$lib/features/contractors/logic';

interface Reply {
	status: number;
	body?: unknown;
}
interface Host {
	tasks: T.TaskSummary[];
	projects: T.ProjectDetail[];
	user: () => T.User;
	id: () => number;
	/** A task's bookings changed: tell the listeners. */
	changed: (t: T.TaskSummary) => void;
}

const now = () => new Date().toISOString();
const err = (status: number, code: string, fields?: Record<string, string>): Reply => ({
	status,
	body: { error: { code, message: code, ...(fields ? { fields } : {}) } }
});
const day = (offset: number) => {
	const d = new Date();
	d.setDate(d.getDate() + offset);
	const p = (n: number) => String(n).padStart(2, '0');
	return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
};

export function mockCommissions(host: Host) {
	const contractors: T.Contractor[] = [];
	const commissions: T.Commission[] = [];

	function addContractor(data: T.ContractorCreate): T.Contractor {
		const c: T.Contractor = {
			id: host.id(),
			trade: null,
			contact_person: null,
			phone: null,
			email: null,
			website: null,
			address: null,
			note: null,
			created_at: now(),
			...data
		};
		contractors.push(c);
		return c;
	}
	/** What follows from the payments (docs/api.md). */
	function derive(c: T.Commission) {
		c.payments.sort((a, b) => a.date.localeCompare(b.date) || a.id - b.id);
		c.paid_cents = c.payments.reduce((sum, p) => sum + p.amount_cents, 0);
		const booked = c.state === 'commissioned' || c.state === 'done';
		c.paid = booked && settled(c);
		const price = c.final_cents ?? c.quote_cents;
		c.open_cents = !booked || c.paid ? 0 : price === null ? null : price - c.paid_cents;
	}
	function settled(c: T.Commission): boolean {
		const price = c.final_cents ?? c.quote_cents;
		const sum = c.payments.reduce((s, p) => s + p.amount_cents, 0);
		return price === null
			? c.payments.some((p) => p.amount_cents === 0)
			: c.payments.length > 0 && sum >= price;
	}
	function pay(c: T.Commission, data: T.PaymentCreate): T.Payment {
		const p = { id: host.id(), date: day(0), note: null, created_at: now(), ...data };
		c.payments = [...c.payments, p];
		c.updated_at = now();
		derive(c);
		return p;
	}
	/** Returns the id of the payment that `paid: true` added. */
	function change(c: T.Commission, data: T.CommissionUpdate): T.Id | undefined {
		const { contractor_id, paid, ...rest } = data;
		const state = c.state;
		if (contractor_id !== undefined)
			c.contractor = contractors.find((x) => x.id === contractor_id) ?? null;
		Object.assign(c, rest, { updated_at: now() });
		c.title = c.title?.trim() ?? '';
		if (c.state !== state) Object.assign(c, { state_since: now(), quote_overdue: false });
		let added: T.Id | undefined;
		if (paid && !settled(c)) {
			const price = c.final_cents ?? c.quote_cents;
			const rest = price === null ? 0 : Math.max(0, price - c.paid_cents);
			added = pay(c, { amount_cents: rest }).id;
		} else if (paid === false)
			while (settled(c)) {
				const last = Math.max(...c.payments.map((p) => p.id));
				c.payments = c.payments.filter((p) => p.id !== last);
			}
		derive(c);
		return added;
	}
	function add(task: T.TaskSummary, data: T.CommissionCreate): T.Commission {
		const c: T.Commission = {
			id: host.id(),
			task_id: task.id,
			contractor: null,
			title: '',
			state: 'planned',
			state_since: now(),
			quote_overdue: false,
			quote_cents: null,
			final_cents: null,
			payments: [],
			paid_cents: 0,
			open_cents: 0,
			paid: false,
			appointment_start: null,
			appointment_end: null,
			appointment_start_time: null,
			appointment_end_time: null,
			note: null,
			position: (commissions.length + 1) * 1024,
			created_by: host.user(),
			created_at: now(),
			updated_at: now()
		};
		commissions.push(c);
		change(c, data);
		summarize(task);
		return c;
	}
	const ofTask = (id: number) => commissions.filter((c) => c.task_id === id);
	/** By day and time, those without a time first on their day. */
	const begin = (c: T.Commission) =>
		`${c.appointment_start ?? '9999'} ${c.appointment_start_time ?? ''}`;
	/** The summary's `commissioned`. */
	function summarize(t: T.TaskSummary) {
		const c = ofTask(t.id)
			.filter((c) => c.state === 'commissioned')
			.sort((a, b) => begin(a).localeCompare(begin(b)))
			.at(0);
		t.commissioned = c
			? {
					title: c.title,
					contractor: c.contractor?.name ?? null,
					appointment_start: c.appointment_start,
					appointment_end: c.appointment_end,
					appointment_start_time: c.appointment_start_time,
					appointment_end_time: c.appointment_end_time
				}
			: null;
	}
	function announce(t: T.TaskSummary) {
		t.commission_open_count = ofTask(t.id).filter((c) => actionOf(c)).length;
		summarize(t);
		host.changed(t);
	}

	function actionOf(c: T.Commission): T.CommissionAction | null {
		const last = c.appointment_end ?? c.appointment_start;
		switch (c.state) {
			case 'planned':
				return 'find';
			case 'requested':
				return 'wait_for_quote';
			case 'quoted':
				return 'decide';
			case 'commissioned':
				return last && last < day(0) ? 'confirm_done' : 'wait_for_appointment';
			case 'done':
				return c.paid ? null : 'pay';
			default:
				return null;
		}
	}
	function overview(p: T.ProjectDetail): T.CommissionOverview {
		const groups = host.tasks
			.filter((t) => t.project_id === p.id && ofTask(t.id).length > 0)
			.map((task) => ({ task, parent: null, commissions: ofTask(task.id).map((c) => ({ ...c })) }));
		const all = groups.flatMap((g) =>
			g.commissions.map((commission) => ({ commission, task: g.task }))
		);
		const totals = { quoted_cents: 0, commissioned_cents: 0, done_unpaid_cents: 0, paid_cents: 0 };
		for (const g of groups) {
			const s = sums(g.commissions);
			totals.quoted_cents += s.quoted ?? 0;
			totals.commissioned_cents += s.booked;
			totals.done_unpaid_cents += s.unpaid;
			totals.paid_cents += s.paid;
		}
		return {
			currency: p.currency,
			totals,
			next_actions: all.flatMap(({ commission, task }) => {
				const idle = { planned: 'drop', requested: 'turn_down', quoted: 'turn_down' } as const;
				const action =
					task.status_category === 'done' && commission.state in idle
						? idle[commission.state as keyof typeof idle]
						: actionOf(commission);
				return action ? [{ action, commission, task, effective_priority: task.priority }] : [];
			}),
			appointments: all
				.filter(
					({ commission: c }) =>
						c.appointment_start &&
						c.state !== 'done' &&
						c.state !== 'rejected' &&
						(c.appointment_end ?? c.appointment_start) >= day(0)
				)
				.sort((a, b) => begin(a.commission).localeCompare(begin(b.commission))),
			groups
		};
	}

	/** The answer for a path of this area, `null` for any other. */
	function handle(
		method: string,
		path: string,
		body: Record<string, unknown>,
		query?: URLSearchParams
	): Reply | null {
		let r: RegExpExecArray | null;
		if (path === '/contractors') {
			if (method === 'GET')
				return {
					status: 200,
					body: [...contractors].sort((a, b) => a.name.localeCompare(b.name))
				};
			if (!body.name) return err(422, 'validation', { name: 'is required' });
			return { status: 201, body: addContractor(body as unknown as T.ContractorCreate) };
		}
		if ((r = /^\/contractors\/(\d+)(\/commissions)?$/.exec(path))) {
			const c = contractors.find((x) => x.id === Number(r![1]));
			if (!c) return err(404, 'not_found');
			const uses = commissions.filter((x) => x.contractor?.id === c.id);
			if (r[2])
				return {
					status: 200,
					body: [...uses].reverse().map((commission) => ({
						commission,
						task: host.tasks.find((t) => t.id === commission.task_id)
					}))
				};
			if (method === 'DELETE') {
				if (uses.length > 0) return err(409, 'conflict');
				contractors.splice(contractors.indexOf(c), 1);
				return { status: 204 };
			}
			Object.assign(c, body);
			return { status: 200, body: { ...c } };
		}
		if ((r = /^\/projects\/(\d+)\/commissions$/.exec(path))) {
			const p = host.projects.find((x) => x.id === Number(r![1]));
			return p ? { status: 200, body: overview(p) } : err(404, 'not_found');
		}
		if ((r = /^\/tasks\/(\d+)\/commissions$/.exec(path))) {
			const t = host.tasks.find((x) => x.id === Number(r![1]));
			if (!t) return err(404, 'not_found');
			if (method === 'GET') {
				const from = [t];
				if (query?.get('include_subtasks') === 'true')
					from.push(...host.tasks.filter((x) => x.parent_id === t.id));
				return { status: 200, body: from.flatMap((x) => ofTask(x.id)).map((c) => ({ ...c })) };
			}
			const c = add(t, body as unknown as T.CommissionCreate);
			announce(t);
			return { status: 201, body: { ...c } };
		}
		if ((r = /^\/commissions\/(\d+)$/.exec(path))) {
			const c = commissions.find((x) => x.id === Number(r![1]));
			const t = host.tasks.find((x) => x.id === c?.task_id);
			if (!c || !t) return err(404, 'not_found');
			let added: T.Id | undefined;
			if (method === 'DELETE') commissions.splice(commissions.indexOf(c), 1);
			else added = change(c, body as T.CommissionUpdate);
			announce(t);
			const target = host.tasks.find((x) => x.id === c.task_id);
			if (target && target !== t) announce(target);
			return method === 'DELETE'
				? { status: 204 }
				: { status: 200, body: { ...c, ...(added ? { added_payment_id: added } : {}) } };
		}
		if ((r = /^\/commissions\/(\d+)\/payments$/.exec(path))) {
			const c = commissions.find((x) => x.id === Number(r![1]));
			const t = host.tasks.find((x) => x.id === c?.task_id);
			if (!c || !t) return err(404, 'not_found');
			const p = pay(c, body as unknown as T.PaymentCreate);
			announce(t);
			return { status: 201, body: p };
		}
		if ((r = /^\/commission-payments\/(\d+)$/.exec(path))) {
			const id = Number(r[1]);
			const c = commissions.find((x) => x.payments.some((p) => p.id === id));
			const t = host.tasks.find((x) => x.id === c?.task_id);
			if (!c || !t) return err(404, 'not_found');
			c.payments =
				method === 'DELETE'
					? c.payments.filter((p) => p.id !== id)
					: c.payments.map((p) => (p.id === id ? { ...p, ...body } : p));
			derive(c);
			announce(t);
			return method === 'DELETE'
				? { status: 204 }
				: { status: 200, body: c.payments.find((p) => p.id === id) };
		}
		return null;
	}

	return { add, pay, addContractor, overview, handle, contractors, commissions, day };
}
