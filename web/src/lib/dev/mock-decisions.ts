/**
 * The mock's decisions and the tasks that depend on them (docs/api.md, *Decisions* and *Depending on a
 * decision*), apart from `mock.ts` to keep that readable.
 */
import type * as T from '$lib/api/types';

interface Reply {
	status: number;
	body?: unknown;
}
interface Host {
	tasks: T.TaskSummary[];
	user: () => T.User;
	id: () => number;
	/** Decisions or dependencies changed: work everything out again and tell the listeners about these tasks. */
	changed: (tasks: T.TaskSummary[]) => void;
	detail: (t: T.TaskSummary) => T.Task;
}

const now = () => new Date().toISOString();
const err = (status: number, code: string, fields?: Record<string, string>): Reply => ({
	status,
	body: { error: { code, message: code, ...(fields ? { fields } : {}) } }
});

export function mockDecisions(host: Host) {
	const decisions: T.Decision[] = [];
	/** Task id and option id. */
	let links: [number, number][] = [];
	/** Task id and decision id: waits for it, whatever is chosen. */
	let whole: [number, number][] = [];

	const taskOf = (id: number) => host.tasks.find((t) => t.id === id);
	const byOption = (id: number) => decisions.find((d) => d.options.some((o) => o.id === id));
	const dependents = (d: T.Decision) =>
		host.tasks.filter(
			(t) =>
				waits(t, d) ||
				links.some(([task, option]) => task === t.id && d.options.some((o) => o.id === option))
		);
	const waits = (t: T.TaskSummary, d: T.Decision) =>
		whole.some(([task, id]) => task === t.id && id === d.id);
	const holder = (d: T.Decision) => taskOf(d.task_id);

	function option(data: T.DecisionOptionInput, position: number): T.DecisionOption {
		return { id: host.id(), description: null, price_cents: null, ...data, position, tasks: [] };
	}
	function add(t: T.TaskSummary, data: T.DecisionCreate): T.Decision {
		const d: T.Decision = {
			id: host.id(),
			task_id: t.id,
			question: data.question,
			context: data.context ?? null,
			state: 'open',
			options: (data.options ?? []).map((o, i) => option(o, i + 1)),
			chosen_option_id: null,
			rationale: null,
			decided_by: null,
			decided_at: null,
			created_by: host.user(),
			created_at: now(),
			updated_at: now(),
			tasks: []
		};
		decisions.push(d);
		if (data.task_waits) wait(t, d);
		return d;
	}
	const link = (t: T.TaskSummary, d: T.Decision, index: number) =>
		links.push([t.id, d.options[index].id]);

	/** Replaces what it depends on of the decision's options. */
	const wait = (t: T.TaskSummary, d: T.Decision) => {
		links = links.filter(([task, id]) => task !== t.id || !d.options.some((o) => o.id === id));
		if (!waits(t, d)) whole.push([t.id, d.id]);
	};

	const ref = (d: T.Decision, reader: T.TaskSummary): T.DecisionRef => {
		const on = holder(d)!;
		return {
			id: d.id,
			task_id: on.id,
			ref: on.ref,
			question: on.project_id === reader.project_id ? d.question : null
		};
	};
	/** The options a task depends on, by decision. */
	function groups(id: number): [T.Decision, number[]][] {
		const out = new Map<T.Decision, number[]>();
		for (const [task, optionId] of links) {
			const d = task === id ? byOption(optionId) : undefined;
			if (d && holder(d)) out.set(d, [...(out.get(d) ?? []), optionId]);
		}
		return [...out];
	}
	/** Why a task is not needed, whatever its status is. */
	function lostTo(t: T.TaskSummary, seen: Set<number>): T.Decision | null {
		if (seen.has(t.id)) return null;
		seen.add(t.id);
		const mine = groups(t.id);
		const own = mine.find(
			([d, ids]) => d.state === 'decided' && !ids.includes(d.chosen_option_id!)
		);
		if (own) return own[0];
		const parent = t.parent_id === null ? undefined : taskOf(t.parent_id);
		const above = [parent, ...mine.filter(([d]) => d.state === 'open').map(([d]) => holder(d))];
		for (const x of above) {
			const d = x && lostTo(x, seen);
			if (d) return d;
		}
		return null;
	}
	/** Before the blockers and subtasks are counted. */
	function recount() {
		for (const t of host.tasks) {
			const d = t.status_category === 'done' ? null : lostTo(t, new Set());
			t.not_needed = d && {
				...ref(d, t),
				chosen:
					holder(d)!.project_id === t.project_id
						? (d.options.find((o) => o.id === d.chosen_option_id)?.title ?? null)
						: null
			};
			t.waiting_decisions = d
				? []
				: decisions
						.filter(
							(x) =>
								x.state === 'open' &&
								(groups(t.id).some(([g]) => g === x) ||
									(waits(t, x) && !lostTo(holder(x)!, new Set())))
						)
						.map((x) => ref(x, t));
			t.open_decision_count = decisions.filter(
				(x) => x.task_id === t.id && x.state === 'open'
			).length;
		}
	}

	const shown = (d: T.Decision): T.Decision => ({
		...d,
		tasks: host.tasks.filter((t) => waits(t, d)),
		options: d.options.map((o) => ({
			...o,
			tasks: host.tasks.filter((t) => links.some(([task, id]) => task === t.id && id === o.id))
		}))
	});
	const dependencies = (t: T.TaskSummary): T.OptionDependency[] =>
		groups(t.id).flatMap(([d, ids]) =>
			ids.map((id) => ({
				option_id: id,
				decision_id: d.id,
				state: d.state === 'open' ? 'open' : d.chosen_option_id === id ? 'chosen' : 'not_chosen',
				option: d.options.find((o) => o.id === id)!.title,
				question: d.question,
				chosen: d.options.find((o) => o.id === d.chosen_option_id)?.title ?? null,
				task: holder(d)!
			}))
		);
	const waitsFor = (t: T.TaskSummary): T.DecisionDependency[] =>
		decisions
			.filter((d) => holder(d) && waits(t, d))
			.map((d) => ({
				decision_id: d.id,
				state: d.state,
				question: d.question,
				chosen: d.options.find((o) => o.id === d.chosen_option_id)?.title ?? null,
				options: d.options.map((o) => ({ id: o.id, title: o.title })),
				task: holder(d)!
			}));
	const parentOf = (t: T.TaskSummary) =>
		t.parent_id === null ? null : (taskOf(t.parent_id) ?? null);

	function graph(projectIds: readonly number[], done: boolean): T.GraphDecision[] {
		return decisions.flatMap((d) => {
			const on = holder(d);
			const tasks = dependents(d).filter((t) => done || t.status_category !== 'done');
			if (!on || ![on, ...tasks].some((t) => projectIds.includes(t.project_id)) || !tasks.length)
				return [];
			return {
				id: d.id,
				question: d.question,
				state: d.state,
				task: on,
				parent: parentOf(on),
				options: d.options.map((o) => ({
					id: o.id,
					title: o.title,
					chosen: d.chosen_option_id === o.id,
					task_ids: tasks
						.filter((t) => links.some(([task, id]) => task === t.id && id === o.id))
						.map((t) => t.id)
				})),
				task_ids: tasks.filter((t) => waits(t, d)).map((t) => t.id)
			};
		});
	}
	function todo(blocked: readonly T.TodoBlocked[]): T.TodoDecision[] {
		return decisions.flatMap((d) => {
			const waiting = blocked.filter((b) => b.waiting_decisions.some((x) => x.id === d.id));
			const task = holder(d);
			if (!waiting.length || !task) return [];
			return {
				decision: shown(d),
				task,
				parent: parentOf(task),
				effective_priority: waiting[0].effective_priority,
				waiting_count: waiting.length
			};
		});
	}

	function handle(
		method: string,
		path: string,
		body: Record<string, unknown>,
		query: URLSearchParams
	): Reply | null {
		let r: RegExpExecArray | null;
		const change = (d: T.Decision, run: () => void, status = 200): Reply => {
			const before = dependents(d);
			run();
			d.updated_at = now();
			host.changed([holder(d)!, ...before]);
			return { status, body: shown(d) };
		};
		if ((r = /^\/tasks\/(\d+)\/decisions$/.exec(path))) {
			const t = taskOf(Number(r[1]));
			if (!t) return err(404, 'not_found');
			if (method === 'POST') {
				const d = add(t, body as unknown as T.DecisionCreate);
				return change(d, () => {}, 201);
			}
			return {
				status: 200,
				body: decisions
					.filter((d) => d.task_id === t.id)
					.sort((a, b) => Number(a.state === 'decided') - Number(b.state === 'decided'))
					.map(shown)
			};
		}
		if ((r = /^\/projects\/(\d+)\/decisions$/.exec(path))) {
			const state = query.get('state') ?? 'open';
			return {
				status: 200,
				body: decisions
					.filter((d) => holder(d)?.project_id === Number(r![1]))
					.filter((d) => state === 'all' || d.state === state)
					.map((d) => ({
						decision: shown(d),
						task: holder(d)!,
						effective_priority: holder(d)!.priority
					}))
			};
		}
		if ((r = /^\/tasks\/(\d+)\/option-dependencies(?:\/(\d+))?$/.exec(path))) {
			const t = taskOf(Number(r[1]));
			const id = Number(r[2] ?? body.option_id);
			const d = byOption(id);
			if (!t || !d) return err(404, 'not_found');
			if (d.task_id === t.id) return err(409, 'dependency_cycle');
			links = links.filter(([task, o]) => task !== t.id || o !== id);
			if (method === 'POST') {
				links.push([t.id, id]);
				whole = whole.filter(([task, x]) => task !== t.id || x !== d.id);
			}
			host.changed([t, holder(d)!]);
			return { status: 200, body: host.detail(t) };
		}
		if ((r = /^\/tasks\/(\d+)\/decision-dependencies(?:\/(\d+))?$/.exec(path))) {
			const t = taskOf(Number(r[1]));
			const d = decisions.find((x) => x.id === Number(r![2] ?? body.decision_id));
			if (!t || !d) return err(404, 'not_found');
			if (method === 'POST') wait(t, d);
			else whole = whole.filter(([task, x]) => task !== t.id || x !== d.id);
			host.changed([t, holder(d)!]);
			return { status: 200, body: host.detail(t) };
		}
		if ((r = /^\/decisions\/(\d+)(?:\/(options|options\/order|decide|reopen))?$/.exec(path))) {
			const d = decisions.find((x) => x.id === Number(r![1]));
			if (!d) return err(404, 'not_found');
			switch (r[2]) {
				case 'options':
					return change(d, () =>
						d.options.push(option(body as unknown as T.DecisionOptionInput, d.options.length + 1))
					);
				case 'options/order': {
					const ids = body.ids as number[];
					return change(d, () => d.options.sort((a, b) => ids.indexOf(a.id) - ids.indexOf(b.id)));
				}
				case 'decide':
					return change(d, () => {
						d.state = 'decided';
						d.chosen_option_id = Number(body.option_id);
						if (body.rationale !== undefined) d.rationale = body.rationale as string | null;
						d.decided_by = host.user();
						d.decided_at = now();
					});
				case 'reopen':
					return change(d, () => {
						d.state = 'open';
						d.chosen_option_id = d.decided_by = d.decided_at = null;
					});
			}
			if (method === 'PATCH') return change(d, () => Object.assign(d, body));
			const touched = [holder(d)!, ...dependents(d)];
			links = links.filter(([, id]) => !d.options.some((o) => o.id === id));
			whole = whole.filter(([, id]) => id !== d.id);
			decisions.splice(decisions.indexOf(d), 1);
			host.changed(touched);
			return { status: 204 };
		}
		if ((r = /^\/decision-options\/(\d+)$/.exec(path))) {
			const id = Number(r[1]);
			const d = byOption(id);
			if (!d) return err(404, 'not_found');
			if (method === 'PATCH')
				return change(d, () =>
					Object.assign(
						d.options.find((o) => o.id === id)!,
						body
					)
				);
			if (d.chosen_option_id === id) return err(409, 'conflict');
			return change(d, () => {
				d.options = d.options.filter((o) => o.id !== id);
				links = links.filter(([, o]) => o !== id);
			});
		}
		return null;
	}

	return { add, link, recount, dependencies, waitsFor, graph, todo, handle };
}
