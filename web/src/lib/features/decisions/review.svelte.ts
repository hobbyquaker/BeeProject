/**
 * Going through open decisions one at a time: the queue, where one is, and what has been picked.
 * No markup and nothing about keys or swipes, so the desktop view and the phone layout share it.
 *
 *   const review = new Review({ pause: 350 });
 *   review.start(list.open, startId);          // ProjectDecision[], in the order of the API
 *   $effect(() => review.sync(list.all));      // what others change meanwhile
 *
 *   review.phase                               // 'empty' | 'review' | 'summary'
 *   review.current                             // { entry, state, picked, rationale }
 *   review.pick(optionId); review.setRationale(text);
 *   await review.decide();                     // saves and goes on; throws what the API throws
 *   review.skip(); review.back(); review.goTo(i); review.again();
 */
import { api, type Decision, type Id, type ProjectDecision } from '$lib/api';
import { textOrNull } from './logic';

/** `elsewhere`: somebody else decided it while it was in this queue. */
export type StepState = 'pending' | 'decided' | 'skipped' | 'elsewhere';

export interface ReviewStep {
	readonly entry: ProjectDecision;
	readonly state: StepState;
	readonly picked: Id | null;
	readonly rationale: string;
}

export type DecideFn = (id: Id, optionId: Id, rationale: string | null) => Promise<Decision>;

export interface ReviewOptions {
	/** Milliseconds the choice stays on screen after it is saved (`review.confirmed`). */
	pause?: number;
	/** For tests. */
	decide?: DecideFn;
}

const settled = (s: ReviewStep) => s.state === 'decided' || s.state === 'elsewhere';

function stepFor(entry: ProjectDecision): ReviewStep {
	return { entry, state: 'pending', picked: null, rationale: entry.decision.rationale ?? '' };
}

export class Review {
	#steps = $state.raw<readonly ReviewStep[]>([]);
	#index = $state(0);
	#summary = $state(false);
	#saving = $state(false);
	#confirmed = $state(false);
	#direction = $state<1 | -1>(1);
	#pause: number;
	#decide: DecideFn;

	constructor(options: ReviewOptions = {}) {
		this.#pause = options.pause ?? 0;
		this.#decide = options.decide ?? api.decisions.decide;
	}

	get steps(): readonly ReviewStep[] {
		return this.#steps;
	}
	get index(): number {
		return this.#index;
	}
	get total(): number {
		return this.#steps.length;
	}
	get phase(): 'empty' | 'review' | 'summary' {
		if (this.#steps.length === 0) return 'empty';
		return this.#summary ? 'summary' : 'review';
	}
	get current(): ReviewStep | null {
		return this.phase === 'review' ? (this.#steps[this.#index] ?? null) : null;
	}
	/** A choice is on its way to the server. */
	get saving(): boolean {
		return this.#saving;
	}
	/** The choice is saved and stays on screen for a moment before the next question. */
	get confirmed(): boolean {
		return this.#confirmed;
	}
	/** Nothing can be changed right now. */
	get busy(): boolean {
		return this.#saving || this.#confirmed;
	}
	/** Which way the last move went, for the animation. */
	get direction(): 1 | -1 {
		return this.#direction;
	}
	get canGoBack(): boolean {
		return !this.busy && (this.#summary ? this.total > 0 : this.#index > 0);
	}
	/** An answered question whose answer has not been touched: "decide" only goes on. */
	get unchanged(): boolean {
		const s = this.current;
		return (
			!!s &&
			settled(s) &&
			s.picked === s.entry.decision.chosen_option_id &&
			textOrNull(s.rationale) === s.entry.decision.rationale
		);
	}
	get canDecide(): boolean {
		return !this.busy && this.current !== null && this.current.picked !== null;
	}
	/** Decided in this review by whoever is looking at it. */
	get decided(): readonly ReviewStep[] {
		return this.#steps.filter((s) => s.state === 'decided');
	}
	/** Not answered yet: skipped, or not reached. */
	get left(): readonly ReviewStep[] {
		return this.#steps.filter((s) => !settled(s));
	}

	start(entries: readonly ProjectDecision[], startId: Id | null = null): void {
		this.#steps = entries.map(stepFor);
		this.#index = Math.max(
			0,
			entries.findIndex((e) => e.decision.id === startId)
		);
		this.#summary = false;
		this.#direction = 1;
	}

	#patch(index: number, part: Partial<ReviewStep>): void {
		this.#steps = this.#steps.map((s, i) => (i === index ? { ...s, ...part } : s));
	}

	pick(optionId: Id): void {
		const s = this.current;
		if (!s || this.busy || !s.entry.decision.options.some((o) => o.id === optionId)) return;
		this.#patch(this.#index, { picked: optionId });
	}

	/** Pick by place, for number keys. */
	pickAt(place: number): void {
		const option = this.current?.entry.decision.options[place];
		if (option) this.pick(option.id);
	}

	setRationale(text: string): void {
		if (this.current && !this.busy) this.#patch(this.#index, { rationale: text });
	}

	/** Save the choice and go on. On an error everything stays as it was. */
	async decide(): Promise<void> {
		const step = this.current;
		if (!step || step.picked === null || this.busy) return;
		if (this.unchanged) {
			this.#advance();
			return;
		}
		const { id } = step.entry.decision;
		this.#saving = true;
		try {
			const decision = await this.#decide(id, step.picked, textOrNull(step.rationale));
			// The queue may have become shorter while waiting.
			const at = this.#steps.findIndex((s) => s.entry.decision.id === id);
			if (at >= 0)
				this.#patch(at, {
					entry: { ...step.entry, decision },
					state: 'decided',
					picked: decision.chosen_option_id
				});
		} finally {
			this.#saving = false;
		}
		if (this.#pause > 0) {
			this.#confirmed = true;
			await new Promise((r) => setTimeout(r, this.#pause));
			this.#confirmed = false;
		}
		if (this.current?.entry.decision.id === id) this.#advance();
	}

	/** Leave it for later. A question that is already answered keeps its answer. */
	skip(): void {
		const s = this.current;
		if (!s || this.busy) return;
		if (!settled(s)) this.#patch(this.#index, { state: 'skipped' });
		this.#advance();
	}

	back(): void {
		if (!this.canGoBack) return;
		this.#direction = -1;
		if (this.#summary) this.#summary = false;
		else this.#index--;
	}

	/** To one question, e.g. from the summary to change its answer. */
	goTo(index: number): void {
		if (this.busy || index < 0 || index >= this.total) return;
		this.#direction = this.#summary || index < this.#index ? -1 : 1;
		this.#index = index;
		this.#summary = false;
	}

	/** Once more through everything that is not answered. */
	again(): void {
		if (this.busy || this.left.length === 0) return;
		this.#steps = this.#steps.map((s) => (settled(s) ? s : { ...s, state: 'pending' }));
		this.#index = this.#steps.findIndex((s) => s.state === 'pending');
		this.#summary = false;
		this.#direction = 1;
	}

	/** The next question nobody has looked at, also one before this; the summary after the last. */
	#advance(): void {
		this.#direction = 1;
		const pending = (s: ReviewStep) => s.state === 'pending';
		let next = this.#steps.findIndex((s, i) => i > this.#index && pending(s));
		if (next < 0) next = this.#steps.findIndex((s, i) => i !== this.#index && pending(s));
		if (next < 0) this.#summary = true;
		else this.#index = next;
	}

	/**
	 * Take over what has changed on the server: texts and options, answers by others, reopened
	 * and deleted decisions. New decisions wait for the next review. Pass open and decided ones.
	 */
	sync(entries: readonly ProjectDecision[]): void {
		const fresh = new Map(entries.map((e) => [e.decision.id, e]));
		const shown = this.#steps[this.#index]?.entry.decision.id;
		const steps: ReviewStep[] = [];
		let index = this.#index;
		this.#steps.forEach((step, i) => {
			const id = step.entry.decision.id;
			const entry = fresh.get(id);
			if (id === shown && this.busy) {
				steps.push(step); // the answer to our own request decides
				return;
			}
			if (!entry) {
				if (i < this.#index) index--;
				return;
			}
			// A list that was fetched before our own change arrives after it.
			if (entry.decision.updated_at < step.entry.decision.updated_at) {
				steps.push(step);
				return;
			}
			steps.push(merge(step, entry));
		});
		this.#steps = steps;
		if (index >= steps.length) {
			index = Math.max(0, steps.length - 1);
			// The question on screen was the last one and is gone.
			if (shown !== undefined && !steps.some((s) => s.entry.decision.id === shown))
				this.#summary = true;
		}
		this.#index = index;
	}
}

function merge(step: ReviewStep, entry: ProjectDecision): ReviewStep {
	const { decision } = entry;
	const old = step.entry.decision;
	const picked = decision.options.some((o) => o.id === step.picked) ? step.picked : null;
	if (decision.state === 'open') {
		const state = settled(step) ? 'pending' : step.state;
		return { ...step, entry, state, picked };
	}
	const changed = old.state === 'open' || old.chosen_option_id !== decision.chosen_option_id;
	if (!changed) return { ...step, entry, picked };
	return {
		entry,
		state: 'elsewhere',
		picked: decision.chosen_option_id,
		rationale: decision.rationale ?? ''
	};
}
