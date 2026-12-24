<script lang="ts">
	/**
	 * One open decision at a time over the whole screen: pick with a click or a number key,
	 * Enter, next. What happens is in `review.svelte.ts`; this is the desktop view of it.
	 */
	import { ArrowLeft, ArrowRight, Check, CircleAlert, X } from '@lucide/svelte';
	import { Dialog as D } from 'bits-ui';
	import { tick, untrack } from 'svelte';
	import { cubicOut } from 'svelte/easing';
	import { prefersReducedMotion } from 'svelte/motion';
	import { fade, fly } from 'svelte/transition';
	import { api, type Id, type ProjectDecision } from '$lib/api';
	import { Button, EmptyState, IconButton, Kbd, toast } from '$lib/components/ui';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { optionIndexForKey } from './logic';
	import { t } from './messages';
	import { Review } from './review.svelte';
	import ReviewQuestion from './ReviewQuestion.svelte';
	import ReviewSummary from './ReviewSummary.svelte';

	interface Props {
		/** The open decisions in the order to ask them. */
		open: readonly ProjectDecision[];
		/** Open and decided ones, kept fresh by the host. */
		all: readonly ProjectDecision[];
		startId?: Id | null;
		/** Fetch the list again (after an option was added here). */
		onchanged?: () => unknown;
		onclose: () => void;
	}
	let { open, all, startId = null, onchanged, onclose }: Props = $props();

	const review = new Review({ pause: prefersReducedMotion.current ? 0 : 420 });
	untrack(() => review.start(open, startId));
	$effect(() => {
		const fresh = all;
		untrack(() => review.sync(fresh));
	});

	let content = $state<HTMLElement | null>(null);
	let reason = $state<HTMLTextAreaElement | null>(null);
	let scroller = $state<HTMLElement>();
	const step = $derived(review.current);
	const stepId = $derived(
		review.phase === 'review' ? review.current?.entry.decision.id : review.phase
	);
	const ms = (n: number) => (prefersReducedMotion.current ? 0 : n);

	/** The answer first: the arrow keys work at once and a screen reader reads the question. */
	async function focusAnswer() {
		await tick();
		const target = content?.querySelector<HTMLElement>(
			'[data-step]:not([inert]) input[type=radio]:checked, [data-step]:not([inert]) [data-autofocus]'
		);
		const first = content?.querySelector<HTMLElement>('[data-step]:not([inert]) input[type=radio]');
		(target ?? first ?? content)?.focus({ preventScroll: true });
	}
	$effect(() => {
		void stepId;
		if (!content) return;
		scroller?.scrollTo?.({ top: 0 });
		void focusAnswer();
	});

	// Back from a look at the task.
	let peeked = false;
	$effect(() => {
		const ref = taskPanel.ref;
		if (!ref && peeked) void focusAnswer();
		peeked = ref !== null;
	});

	let error = $state.raw<unknown>(null);
	$effect(() => {
		void stepId;
		error = null;
	});

	async function decide() {
		error = null;
		try {
			await review.decide();
		} catch (e) {
			// Next to the button, not as a toast on top of it.
			error = e;
			void onchanged?.();
			void focusAnswer();
		}
	}

	async function addOption(title: string): Promise<boolean> {
		const id = review.current?.entry.decision.id;
		if (!id) return false;
		try {
			const d = await api.decisions.addOption(id, { title });
			await onchanged?.();
			await tick();
			const added = d.options.at(-1);
			if (added && review.current?.entry.decision.id === id) review.pick(added.id);
			return true;
		} catch (e) {
			toast.error(e);
			return false;
		}
	}

	/**
	 * On the window, before anybody else: the keys work wherever the focus went, and no global
	 * shortcut answers to them. A dialog, picture or task on top of the review keeps its own.
	 */
	function onkeydown(e: KeyboardEvent) {
		const el = e.target as HTMLElement;
		if (e.isComposing || e.altKey || taskPanel.ref) return;
		if (el !== document.body && !content?.contains(el)) return;
		const command = e.ctrlKey || e.metaKey;
		const handled = () => {
			e.preventDefault();
			e.stopPropagation();
		};
		if (e.key === 'Enter' && command) {
			handled();
			void decide();
			return;
		}
		if (command || review.phase !== 'review') return;
		if (el.matches('textarea, input:not([type=radio])')) return;
		const place = optionIndexForKey(e.key);
		if (place !== null) {
			handled();
			review.pickAt(place);
			void focusAnswer();
			return;
		}
		switch (e.key) {
			case 'Enter':
				// On a button or a link Enter does what it says there.
				if (el.closest('button, a')) return;
				handled();
				void decide();
				break;
			case 's':
			case 'S':
				handled();
				if (!e.repeat) review.skip();
				break;
			case 'Backspace':
				handled();
				if (!e.repeat) review.back();
				break;
			case 'r':
			case 'R':
				handled();
				reason?.focus();
				break;
		}
	}
</script>

<svelte:window onkeydowncapture={onkeydown} />

<D.Root
	open
	onOpenChange={(v) => {
		if (!v) onclose();
	}}
>
	<D.Portal>
		<D.Content
			bind:ref={content}
			tabindex={-1}
			interactOutsideBehavior="ignore"
			onOpenAutoFocus={(e) => {
				e.preventDefault();
				void focusAnswer();
			}}
			class="fixed inset-0 z-30 flex animate-fade-in flex-col bg-canvas outline-none"
		>
			<D.Title class="sr-only">{t('review.title')}</D.Title>

			<header class="shrink-0 pt-safe px-safe">
				<div class="mx-auto flex h-16 w-full max-w-[68rem] items-center gap-4 px-4 sm:px-8">
					{#if review.total > 0}
						<div
							class="flex h-1.5 min-w-0 flex-1 gap-1"
							role="progressbar"
							aria-valuemin={0}
							aria-valuemax={review.total}
							aria-valuenow={review.total - review.left.length}
							aria-label={t('review.title')}
						>
							{#each review.steps as s, i (s.entry.decision.id)}
								<span
									class="h-full min-w-1 flex-1 rounded-full transition-colors duration-300 {s.state ===
										'decided' || s.state === 'elsewhere'
										? 'bg-success'
										: review.phase === 'review' && i === review.index
											? 'bg-accent'
											: s.state === 'skipped'
												? 'bg-subtle/60'
												: 'bg-line-strong/70'}"
								></span>
							{/each}
						</div>
					{:else}
						<span class="flex-1"></span>
					{/if}
					{#if review.phase === 'review'}
						<span class="shrink-0 text-sm font-medium text-muted tabular" aria-live="polite">
							{t('review.progress', { n: review.index + 1, total: review.total })}
						</span>
					{/if}
					<IconButton icon={X} label={t('review.close')} shortcut="Esc" onclick={onclose} />
				</div>
			</header>

			<div bind:this={scroller} class="relative min-h-0 flex-1 overflow-x-hidden overflow-y-auto">
				<div class="grid min-h-full">
					{#key stepId}
						<div
							class="col-start-1 row-start-1 flex min-w-0 flex-col px-4 pt-4 pb-10 sm:px-8 sm:pt-[min(6vh,4rem)]"
							data-step
							in:fly={{
								x: 48 * review.direction,
								duration: ms(320),
								delay: ms(90),
								easing: cubicOut
							}}
							out:fade={{ duration: ms(110) }}
						>
							{#if step}
								<ReviewQuestion {review} {step} bind:reason onaddoption={addOption} />
							{:else if review.phase === 'summary'}
								<ReviewSummary {review} {onclose} />
							{:else}
								<div class="m-auto">
									<EmptyState title={t('review.nothing')} description={t('review.nothingText')}>
										<Button variant="primary" onclick={onclose}>{t('summary.done')}</Button>
									</EmptyState>
								</div>
							{/if}
						</div>
					{/key}
				</div>
			</div>

			{#if review.phase === 'review'}
				<footer class="shrink-0 border-t border-line bg-surface px-safe pb-safe">
					{#if error}
						<p
							class="mx-auto flex w-full max-w-[68rem] items-center gap-2 px-4 pt-3 text-sm text-danger-text sm:px-8"
							role="alert"
						>
							<CircleAlert size={16} class="shrink-0" aria-hidden="true" />
							{errorMessage(error)}
						</p>
					{/if}
					<div
						class="mx-auto flex w-full max-w-[68rem] items-center justify-between gap-2 px-4 py-3 sm:px-8"
					>
						<Button
							variant="ghost"
							size="lg"
							icon={ArrowLeft}
							disabled={!review.canGoBack}
							onclick={() => review.back()}
						>
							<span class="phone:sr-only">{t('review.back')}</span>
						</Button>
						<p class="hidden items-center gap-2 text-[0.8125rem] text-muted lg:flex touch:!hidden">
							{#if (step?.entry.decision.options.length ?? 0) > 0}
								<Kbd keys="1" />–<Kbd
									keys={String(Math.min(9, step?.entry.decision.options.length ?? 1))}
								/>
								{t('decision.pick')}
								<span class="mx-1 text-subtle" aria-hidden="true">·</span>
								<Kbd keys="R" />
								{t('review.rationaleKey')}
							{/if}
						</p>
						<div class="flex items-center gap-2">
							<Button
								variant="ghost"
								size="lg"
								disabled={review.busy}
								onclick={() => review.skip()}
							>
								{t('review.skip')}
								<Kbd keys="S" class="max-lg:hidden touch:hidden" />
							</Button>
							<Button
								variant="primary"
								size="lg"
								class="min-w-36"
								icon={review.confirmed ? Check : undefined}
								iconRight={review.unchanged && !review.confirmed ? ArrowRight : undefined}
								loading={review.saving}
								disabled={!review.canDecide && !review.confirmed}
								onclick={decide}
							>
								{review.confirmed ||
								(!review.unchanged && step?.state !== 'decided' && step?.state !== 'elsewhere')
									? t('review.decide')
									: review.unchanged
										? t('review.next')
										: t('review.change')}
								{#if !review.confirmed && !review.unchanged}
									<span
										class="rounded-xs border border-on-accent/25 px-1 text-[0.6875rem] leading-[1.125rem] font-medium max-lg:hidden touch:hidden"
										aria-hidden="true"
									>
										↵
									</span>
								{/if}
							</Button>
						</div>
					</div>
				</footer>
			{/if}
		</D.Content>
	</D.Portal>
</D.Root>
