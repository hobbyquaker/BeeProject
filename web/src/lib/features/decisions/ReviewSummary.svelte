<script lang="ts">
	/** The end of the review: what was decided, and what still waits. */
	import { Check, ChevronRight, CircleDashed, RotateCcw } from '@lucide/svelte';
	import { Button, TaskRef } from '$lib/components/ui';
	import { formatMoney } from '$lib/i18n/index.svelte';
	import { useCurrency } from './currency';
	import { chosenOption } from './logic';
	import { t } from './messages';
	import type { Review } from './review.svelte';

	let { review, onclose }: { review: Review; onclose: () => void } = $props();

	const currency = useCurrency();
	const items = $derived(review.steps.map((step, index) => ({ step, index })));
	const left = $derived(items.filter(({ step }) => review.left.includes(step)));
	const answered = $derived(items.filter(({ step }) => !review.left.includes(step)));
</script>

<div class="mx-auto flex w-full max-w-2xl flex-col gap-8">
	<header class="flex flex-col items-center gap-2 text-center">
		<img src="/brand/logo.svg" alt="" class="size-20 animate-pop-in" draggable="false" />
		<h2 class="text-2xl font-semibold tracking-tight text-fg sm:text-[1.75rem]" aria-live="polite">
			{left.length === 0
				? t('summary.titleAll')
				: t('summary.title', { count: review.decided.length })}
		</h2>
		<p class="text-[0.9375rem] text-muted">
			{left.length === 0 ? t('summary.textAll') : t('summary.textLeft', { count: left.length })}
		</p>
		<div class="mt-4 flex flex-wrap items-center justify-center gap-2">
			{#if left.length > 0}
				<Button size="lg" icon={RotateCcw} onclick={() => review.again()}>
					{t('summary.again')}
				</Button>
			{/if}
			<Button size="lg" variant="primary" data-autofocus onclick={onclose}>
				{t('summary.done')}
			</Button>
		</div>
	</header>

	{#if answered.length > 0}
		<section class="flex flex-col gap-2">
			<h3 class="text-sm font-semibold text-muted">{t('summary.decided')}</h3>
			<ul
				class="divide-y divide-line overflow-hidden rounded-xl border border-line bg-surface shadow-xs"
			>
				{#each answered as { step, index } (step.entry.decision.id)}
					{const d = $derived(step.entry.decision)}
					{const chosen = $derived(chosenOption(d))}
					<li>
						<button
							type="button"
							class="group flex w-full items-center gap-3.5 px-4 py-3 text-left transition-colors hover:bg-hover focus-visible:-outline-offset-2"
							aria-label={t('summary.change', { question: d.question })}
							onclick={() => review.goTo(index)}
						>
							<span
								class="inline-flex size-6 shrink-0 items-center justify-center rounded-full bg-success-soft text-success-text"
								aria-hidden="true"
							>
								<Check size={15} strokeWidth={3} />
							</span>
							<span class="min-w-0 flex-1">
								<span class="block text-[0.8125rem] text-muted">{d.question}</span>
								<span class="block text-[0.9375rem] font-semibold text-fg">
									{chosen?.title}
									{#if chosen && chosen.price_cents !== null}
										<span class="text-muted tabular" data-price>
											· {formatMoney(chosen.price_cents, currency(), { whole: true })}
										</span>
									{/if}
								</span>
								{#if step.state === 'elsewhere' && d.decided_by}
									<span class="block text-xs text-muted">
										{t('summary.by', { name: d.decided_by.name })}
									</span>
								{/if}
							</span>
							<TaskRef ref={step.entry.task.ref} />
							<ChevronRight
								size={16}
								class="shrink-0 text-subtle transition-transform group-hover:translate-x-0.5"
								aria-hidden="true"
							/>
						</button>
					</li>
				{/each}
			</ul>
		</section>
	{/if}
	{#if left.length > 0}
		<section class="flex flex-col gap-2">
			<h3 class="text-sm font-semibold text-muted">{t('summary.left')}</h3>
			<ul
				class="divide-y divide-line overflow-hidden rounded-xl border border-line bg-surface shadow-xs"
			>
				{#each left as { step, index } (step.entry.decision.id)}
					<li>
						<button
							type="button"
							class="group flex w-full items-center gap-3.5 px-4 py-3 text-left transition-colors hover:bg-hover focus-visible:-outline-offset-2"
							aria-label={t('summary.answer', { question: step.entry.decision.question })}
							onclick={() => review.goTo(index)}
						>
							<CircleDashed size={22} class="mx-px shrink-0 text-subtle" aria-hidden="true" />
							<span class="min-w-0 flex-1 text-[0.9375rem] text-fg">
								{step.entry.decision.question}
							</span>
							<TaskRef ref={step.entry.task.ref} />
							<ChevronRight
								size={16}
								class="shrink-0 text-subtle transition-transform group-hover:translate-x-0.5"
								aria-hidden="true"
							/>
						</button>
					</li>
				{/each}
			</ul>
		</section>
	{/if}
</div>
