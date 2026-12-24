<script lang="ts">
	/** Phone (tap to call), e-mail and website of a service provider, as quiet links. */
	import { Globe, Mail, Phone } from '@lucide/svelte';
	import type { Contractor } from '$lib/api';
	import { mailHref, siteName, telHref } from './logic';
	import { t } from './messages';

	interface Props {
		contractor: Contractor;
		/** Only what one needs to get in touch: the phone, else the e-mail. */
		short?: boolean;
		class?: string;
	}
	let { contractor: c, short = false, class: className = '' }: Props = $props();

	const tel = $derived(c.phone ? telHref(c.phone) : null);
	const mail = $derived(c.email ? mailHref(c.email) : null);
	const link =
		'relative inline-flex min-w-0 items-center gap-1.5 rounded-xs text-muted transition-colors hover:text-accent-text before:absolute before:-inset-x-1 before:-inset-y-1.5 touch:before:-inset-y-3';
</script>

{#if c.phone || c.email || (c.website && !short)}
	<div
		class="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1.5 text-[0.8125rem] touch:gap-y-4 {className}"
	>
		{#if c.phone}
			{#if tel}
				<a href={tel} class={link} aria-label={t('contact.call', { name: c.name, phone: c.phone })}>
					<Phone size={13} class="shrink-0" aria-hidden="true" />
					<span class="truncate tabular">{c.phone}</span>
				</a>
			{:else}
				<span class="text-muted">{c.phone}</span>
			{/if}
		{/if}
		{#if c.email && (!short || !c.phone)}
			{#if mail}
				<a
					href={mail}
					class={link}
					aria-label={t('contact.mail', { name: c.name, email: c.email })}
				>
					<Mail size={13} class="shrink-0" aria-hidden="true" />
					<span class="truncate">{c.email}</span>
				</a>
			{:else}
				<span class="text-muted">{c.email}</span>
			{/if}
		{/if}
		{#if c.website && !short}
			<a
				href={c.website}
				target="_blank"
				rel="noopener noreferrer"
				class={link}
				aria-label={t('contact.site', { name: c.name })}
			>
				<Globe size={13} class="shrink-0" aria-hidden="true" />
				<span class="truncate">{siteName(c.website)}</span>
			</a>
		{/if}
	</div>
{/if}
