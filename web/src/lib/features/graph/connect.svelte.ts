/**
 * Dependencies made and removed in the graph itself: by drawing an arrow from one card to
 * another, or by choosing the other task from the list. Both can be undone from the toast; what
 * the server refuses is said at the card it is about (`problem`).
 */
import { api, isApiError, type Id } from '$lib/api';
import { t as core } from '$lib/i18n/index.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { toast, type ToastOptions } from '$lib/stores/toasts.svelte';
import { errorMessage } from '$lib/utils/errors';
import { t } from './messages';

export interface Problem {
	from: Id;
	/** The card the arrow was dropped on. */
	to: Id;
	text: string;
	/** Said in the list the task was chosen from, or at the card. */
	inList: boolean;
}

export class Connector {
	/** The arrow on its way to the server. */
	saving = $state.raw<{ from: Id; to: Id } | null>(null);
	problem = $state.raw<Problem | null>(null);
	readonly #nameOf: (id: Id) => string;
	readonly #changed: () => Promise<void>;
	#toast: number | null = null;
	/** The arrow saved last; never rejects. */
	#last: Promise<unknown> = Promise.resolve();

	/** `name`: how the view calls a task. `changed`: fetch the graph again. */
	constructor(opts: { name: (id: Id) => string; changed: () => Promise<void> }) {
		this.#nameOf = opts.name;
		this.#changed = opts.changed;
	}

	/** One message for the last step, not one for each: an order is made of many arrows. */
	#tell(message: string, opts: ToastOptions) {
		if (this.#toast === null || !toast.update(this.#toast, message, opts))
			this.#toast = toast.success(message, opts);
	}

	/**
	 * `to` waits for `from` from now on. True when it is saved. One after the other: an arrow drawn
	 * while the last one is still on its way is saved after it, not dropped.
	 */
	link(from: Id, to: Id, opts: { undoable?: boolean; inList?: boolean } = {}): Promise<boolean> {
		this.problem = null;
		const saved = this.#last.then(() => this.#save(from, to, opts));
		this.#last = saved;
		return saved;
	}

	async #save(
		from: Id,
		to: Id,
		{ undoable = true, inList = false }: { undoable?: boolean; inList?: boolean }
	): Promise<boolean> {
		this.saving = { from, to };
		const names = { from: this.#nameOf(from), to: this.#nameOf(to) };
		try {
			tasks.setDetail(await api.tasks.addDependency(to, from));
			await this.#changed();
			if (undoable)
				this.#tell(t('graph.linked', names), {
					action: { label: core('common.undo'), run: () => void this.unlink(from, to, false) }
				});
			return true;
		} catch (e) {
			this.problem = {
				from,
				to,
				inList,
				text: isApiError(e, 'dependency_cycle')
					? t('graph.cycle', names)
					: isApiError(e, 'forbidden')
						? t('graph.forbidden', names)
						: errorMessage(e)
			};
			return false;
		} finally {
			this.saving = null;
		}
	}

	async unlink(from: Id, to: Id, undoable = true): Promise<void> {
		this.problem = null;
		const names = { from: this.#nameOf(from), to: this.#nameOf(to) };
		try {
			tasks.setDetail(await api.tasks.removeDependency(to, from));
			await this.#changed();
			if (undoable)
				this.#tell(t('graph.unlinked', names), {
					action: {
						label: core('common.undo'),
						run: () => void this.link(from, to, { undoable: false })
					}
				});
		} catch (e) {
			toast.error(e);
			void this.#changed();
		}
	}
}
