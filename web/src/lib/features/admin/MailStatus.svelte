<script lang="ts">
	/** Whether the server can send e-mail, and how the queue is doing. */
	import { CircleCheck, Send, TriangleAlert } from '@lucide/svelte';
	import type { Instance } from '$lib/api';
	import SettingsSection from '$lib/components/settings/SettingsSection.svelte';
	import { Badge, Button, Card } from '$lib/components/ui';
	import { settings, settingsMessages } from '$lib/features/settings';
	import { sendTestMail, type TestMailResult } from '$lib/features/settings/test-mail';
	import { formatDateTime, formatRelative } from '$lib/i18n/index.svelte';
	import Fact from './Fact.svelte';
	import { t } from './messages';

	let { mail, onsent }: { mail: Instance['mail']; onsent?: () => void } = $props();

	const email = $derived(settings.value?.email ?? '');
	let sending = $state(false);
	let result = $state.raw<TestMailResult | null>(null);
	async function test() {
		sending = true;
		result = null;
		result = await sendTestMail(email);
		sending = false;
		onsent?.();
	}
</script>

<SettingsSection title={t('mail.title')} description={t('mail.hint')}>
	<Card padding="none">
		<dl class="divide-y divide-line">
			<Fact term={t('mail.state')}>
				<Badge tone={mail.available ? 'success' : 'neutral'}>
					{t(mail.available ? 'mail.on' : 'mail.off')}
				</Badge>
				{#if !mail.available}
					<p class="mt-1.5 text-[0.8125rem] leading-5 text-pretty text-muted">
						{t('mail.offText')}
					</p>
				{/if}
			</Fact>
			{#if mail.available}
				<Fact term={t('mail.server')}>{mail.server}</Fact>
				<Fact term={t('mail.from')}>{mail.from}</Fact>
				<Fact term={t('mail.last')} hint={t('mail.lastHint')}>
					{#if mail.last_sent_at}
						<time datetime={mail.last_sent_at} title={formatDateTime(mail.last_sent_at)}>
							{formatRelative(mail.last_sent_at)}
						</time>
					{:else}{t('mail.never')}{/if}
				</Fact>
				{#if mail.waiting > 0}<Fact term={t('mail.waiting')}>{mail.waiting}</Fact>{/if}
				{#if mail.failed > 0}
					<Fact term={t('mail.failed')} hint={t('mail.failedHint')}>{mail.failed}</Fact>
				{/if}
				{#if mail.last_error}
					<Fact term={t('mail.error')}>
						<span class="font-mono text-xs text-danger-text">{mail.last_error}</span>
					</Fact>
				{/if}
			{/if}
		</dl>
		{#if mail.available}
			<div class="border-t border-line px-4 py-4 sm:px-5">
				<Button size="sm" icon={Send} loading={sending} disabled={!email} onclick={test}>
					{settingsMessages('mail.test')}
				</Button>
				<div role="status">
					{#if result}
						{const Icon = $derived(result.ok ? CircleCheck : TriangleAlert)}
						<p
							class="mt-3 flex items-start gap-2 text-[0.8125rem] leading-5 {result.ok
								? 'text-success-text'
								: 'text-danger-text'}"
						>
							<Icon size={15} class="mt-0.5 shrink-0" aria-hidden="true" />
							{result.text}
						</p>
					{/if}
				</div>
			</div>
		{/if}
	</Card>
	<p class="px-1 text-[0.8125rem] text-pretty text-muted">
		{t('mail.who')}
		<a href="/settings#notifications" class="text-accent-text underline underline-offset-2">
			{t('mail.mine')}
		</a>
	</p>
</SettingsSection>
