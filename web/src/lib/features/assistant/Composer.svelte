<script lang="ts">
	/**
	 * Where one writes. The line above the field always has its place, so nothing moves when the
	 * assistant starts to work; Stop stands exactly where Send was.
	 */
	import { ArrowUp, Eye, Square } from '@lucide/svelte';
	import { IconButton, Popover, Spinner, Textarea } from '$lib/components/ui';
	import { i18n } from '$lib/i18n/index.svelte';
	import { viewport } from '$lib/stores/viewport.svelte';
	import { assistant } from './assistant.svelte';
	import { chat } from './chat.svelte';
	import { seen } from './context';
	import { codeText, cost, fullness, tokens, totalTokens } from './logic';
	import { t } from './messages';

	const MAX = 8000;

	let field = $state<HTMLTextAreaElement | null>(null);
	export function focus() {
		field?.focus();
		field?.setSelectionRange(field.value.length, field.value.length);
	}

	/** Drafts live in the browser's storage, which does not say when they change: typing does. */
	let typed = $state(0);
	const look = () => setTimeout(() => typed++, 50);
	const sees = $derived.by(() => {
		void typed;
		return seen(assistant.status?.wiki_access ?? false);
	});
	const usage = $derived(chat.shown.usage);
	const full = $derived(fullness(usage));
	const ended = $derived(chat.current?.full ?? false);
	const tooLong = $derived(chat.text.length > MAX);
	const canSend = $derived(chat.text.trim() !== '' && !tooLong && !ended);
	const money = $derived(cost(usage, i18n.tag));
	const today = $derived(usage?.today ?? assistant.status?.usage.tokens ?? 0);
	const limit = $derived(usage?.limit ?? assistant.status?.usage.limit ?? 0);

	const line = $derived.by((): { text: string; bad?: boolean; busy?: boolean } => {
		if (chat.error) return { text: chat.error, bad: true };
		if (tooLong) return { text: t('input.tooLong'), bad: true };
		if (chat.lost) return { text: t('state.connecting') };
		if (chat.running)
			return {
				text: t(chat.shown.state === 'writing' ? 'state.writing' : 'state.working'),
				busy: true
			};
		if (ended) return { text: codeText('full') ?? '' };
		return { text: t('empty.wrong') };
	});

	function onkeydown(e: KeyboardEvent) {
		// On a touch keyboard Enter is a new line; the button is right there.
		if (e.key !== 'Enter' || e.shiftKey || e.isComposing || viewport.isTouch) return;
		e.preventDefault();
		if (canSend) void chat.send();
	}
</script>

<svelte:document oninput={look} onfocusin={look} />

<form
	class="flex flex-col px-3 pt-1.5 pb-2"
	onsubmit={(e) => {
		e.preventDefault();
		if (canSend) void chat.send();
	}}
>
	<p
		role="status"
		class="flex h-6 items-center gap-1.5 px-1 text-xs {line.bad
			? 'text-danger-text'
			: 'text-subtle'}"
		title={line.text}
	>
		{#if line.busy}<Spinner size={12} label={null} />{/if}
		<span class="truncate">{line.text}</span>
	</p>
	<div class="relative">
		<Textarea
			bind:ref={field}
			bind:value={chat.text}
			rows={2}
			maxRows={9}
			aria-label={t('input.label')}
			placeholder={viewport.isTouch
				? t('input.placeholder')
				: `${t('input.placeholder')} (${t('input.keys')})`}
			inputClass="pr-12"
			{onkeydown}
		/>
		<div class="absolute right-1.5 bottom-1.5">
			{#if chat.running}
				<IconButton
					icon={Square}
					label={t('input.stop')}
					variant="secondary"
					disabled={!chat.current || chat.stopping}
					onclick={() => {
						// The button goes away; the focus has to stay somewhere.
						focus();
						void chat.stop();
					}}
				/>
			{:else}
				<IconButton
					type="submit"
					icon={ArrowUp}
					label={t('input.send')}
					variant="primary"
					disabled={!canSend}
				/>
			{/if}
		</div>
	</div>
	<div class="flex h-7 items-center gap-3 px-1 text-xs text-subtle">
		<span class="flex min-w-0 flex-1 items-center gap-1.5">
			{#if sees}
				{const what = $derived(sees.draft ? t('input.draft', { what: sees.what }) : sees.what)}
				<Eye size={13} class="shrink-0" aria-hidden="true" />
				<span class="truncate" title={t('input.sees', { what })}>{t('input.sees', { what })}</span>
			{/if}
		</span>
		{#if usage}
			<Popover align="end" side="top" label={t('foot.details')} class="w-72 p-3.5">
				{#snippet trigger(props)}
					<button
						{...props}
						type="button"
						class="flex h-6 shrink-0 items-center gap-2 rounded-md px-1.5 tabular hover:bg-hover hover:text-muted touch:h-9"
						aria-label={t('foot.details')}
					>
						<span>{money || t('foot.tokens', { n: tokens(totalTokens(usage), i18n.tag) })}</span>
						<span class="h-1 w-8 overflow-hidden rounded-full bg-line-strong" aria-hidden="true">
							<span
								class="block h-full rounded-full {full > 0.8 ? 'bg-warning' : 'bg-accent'}"
								style:width="{Math.max(6, full * 100)}%"
							></span>
						</span>
					</button>
				{/snippet}
				<dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-[0.8125rem]">
					<dt class="text-muted">{t('foot.details')}</dt>
					<dd class="text-right tabular">
						{t('foot.tokens', { n: tokens(totalTokens(usage), i18n.tag) })}
					</dd>
					<dt class="text-muted">{t('foot.cost')}</dt>
					<dd class="text-right tabular">{money || t('foot.costUnknown')}</dd>
					<dt class="text-muted">{t('foot.today')}</dt>
					<dd class="text-right tabular">
						{limit
							? t('foot.ofLimit', { n: tokens(today, i18n.tag), limit: tokens(limit, i18n.tag) })
							: tokens(today, i18n.tag)}
					</dd>
					<dt class="text-muted">{t('foot.model')}</dt>
					<dd class="truncate text-right" title={chat.current?.provider.model}>
						{chat.current?.provider.model}
					</dd>
				</dl>
				<p class="mt-3 text-xs text-pretty text-subtle">
					{t('foot.meter', { percent: Math.round(full * 100) })}. {t('foot.tokensHint')}
					{usage.approx ? t('foot.approx') : ''}
				</p>
			</Popover>
		{/if}
	</div>
</form>
