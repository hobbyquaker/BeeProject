<script lang="ts">
	/**
	 * Where one writes. The line above the field always has its place, so nothing moves when the
	 * assistant starts to work; Stop stands exactly where Send was.
	 */
	import { ArrowUp, Eye, Square } from '@lucide/svelte';
	import { Button, IconButton, Popover, Spinner, Textarea } from '$lib/components/ui';
	import { session } from '$lib/stores/session.svelte';
	import { i18n } from '$lib/i18n/index.svelte';
	import { screenSize } from '$lib/stores/screen.svelte';
	import { viewport } from '$lib/stores/viewport.svelte';
	import { assistant } from './assistant.svelte';
	import AttachButton from './AttachButton.svelte';
	import { chat } from './chat.svelte';
	import { seen } from './context';
	import FileRow from './FileRow.svelte';
	import { files } from './files.svelte';
	import {
		actionLabel,
		actionsOf,
		cost,
		fullness,
		money as dollars,
		tokens,
		totalTokens,
		turnTokens,
		turnWeb,
		type Action
	} from './logic';
	import { t } from './messages';

	const MAX = 8000;
	/** A phone on its side: one line to begin with, or nothing is left of the conversation. */
	const lying = $derived(viewport.isPhone && screenSize.lying);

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
	const tooLong = $derived(chat.text.length > MAX);
	const canSend = $derived(
		(chat.text.trim() !== '' || files.ready.length > 0) && !tooLong && !files.uploading
	);
	const money = $derived(cost(usage, i18n.tag));
	const today = $derived(usage?.today ?? assistant.status?.usage.tokens ?? 0);
	const limit = $derived(usage?.limit ?? assistant.status?.usage.limit ?? 0);

	const line = $derived.by((): { text: string; bad?: boolean; busy?: boolean; action?: Action } => {
		if (chat.error)
			return {
				text: chat.error,
				bad: true,
				// One click that resolves it, where there is one.
				action: actionsOf(chat.errorCode, session.user?.admin ?? false)[0]
			};
		if (tooLong) return { text: t('input.tooLong'), bad: true };
		if (chat.lost) return { text: t('state.connecting') };
		if (chat.running)
			return {
				text: t(chat.shown.state === 'writing' ? 'state.writing' : 'state.working'),
				busy: true
			};
		return { text: t('empty.wrong') };
	});

	function onkeydown(e: KeyboardEvent) {
		// On a touch keyboard Enter is a new line; the button is right there.
		if (e.key !== 'Enter' || e.shiftKey || e.isComposing || viewport.isTouch) return;
		e.preventDefault();
		if (canSend) void chat.send();
	}
	/** A picture from the clipboard. Where there is text too (a table, a page), the text is meant. */
	function onpaste(e: ClipboardEvent) {
		const data = e.clipboardData;
		if (!files.possible || !data?.files.length || data.types.includes('text/plain')) return;
		e.preventDefault();
		files.add([...data.files]);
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
		{#if line.action}
			<Button
				size="sm"
				variant="ghost"
				class="-my-1 ml-auto h-6 shrink-0 px-2 text-xs"
				onclick={() => line.action && void chat.resolve(line.action)}
			>
				{actionLabel(line.action)}
			</Button>
		{/if}
	</p>
	{#if files.list.length}<FileRow />{/if}
	<div class="relative">
		<Textarea
			bind:ref={field}
			bind:value={chat.text}
			rows={lying ? 1 : 2}
			maxRows={lying ? 4 : 9}
			aria-label={t('input.label')}
			placeholder={viewport.isTouch
				? t('input.placeholder')
				: `${t('input.placeholder')} (${t('input.keys')})`}
			inputClass={files.possible ? 'pr-12 pl-12 touch:pl-14' : 'pr-12'}
			{onkeydown}
			{onpaste}
		/>
		{#if files.possible}
			<div class="absolute bottom-1.5 left-1.5 lying:bottom-1 lying:left-1 lying:[&_button]:h-9">
				<AttachButton onadd={() => viewport.isTouch || focus()} />
			</div>
		{/if}
		<div class="absolute right-1.5 bottom-1.5 lying:right-1 lying:bottom-1 lying:[&_button]:h-9">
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
	<div class="flex h-7 items-center gap-3 px-1 text-xs text-subtle lying:h-6">
		<span class="flex min-w-0 flex-1 items-center gap-1.5">
			{#if sees}
				{const what = $derived(sees.draft ? t('input.draft', { what: sees.what }) : sees.what)}
				<Eye size={13} class="shrink-0" aria-hidden="true" />
				<span class="truncate" title={t('input.sees', { what })}>{t('input.sees', { what })}</span>
			{/if}
		</span>
		{#if usage}
			<Popover align="end" side="top" label={t('foot.details')} class="w-80 p-3.5">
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
								class="block h-full rounded-full bg-accent"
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
					{#if turnTokens(usage)}
						{const detail = $derived(
							[dollars(usage.turn_cost, usage.approx ?? false, i18n.tag), turnWeb(usage)]
								.filter(Boolean)
								.join(' · ')
						)}
						<dt class="text-muted">{t('foot.turn')}</dt>
						<dd class="text-right tabular" data-usage="turn">
							{t('foot.tokens', { n: tokens(turnTokens(usage), i18n.tag) })}
						</dd>
						{#if detail}
							<dd class="col-span-2 -mt-1 text-right text-xs text-subtle tabular">{detail}</dd>
						{/if}
					{/if}
					<dt class="text-muted">{t('foot.context')}</dt>
					<dd class="text-right tabular">
						{t('foot.tokens', { n: tokens(usage.context, i18n.tag) })}
					</dd>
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
					{t('foot.long')}
					{t('foot.tokensHint')}
					{usage.approx ? t('foot.approx') : ''}
				</p>
			</Popover>
		{/if}
	</div>
</form>
