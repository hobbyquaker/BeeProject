<script lang="ts">
	import { ArrowRight, CircleAlert, FlaskConical } from '@lucide/svelte';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { auth, type AuthConfig } from '$lib/api';
	import { Button, Input, Logo, Spinner } from '$lib/components/ui';
	import { t } from '$lib/i18n/index.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { errorMessage } from '$lib/utils/errors';

	let config = $state<AuthConfig | null>(null);
	let unreachable = $state(false);
	let name = $state('');
	let email = $state('');
	let submitting = $state(false);
	let error = $state<string | null>(null);

	/** Only same-origin paths, never another site. */
	const returnTo = $derived.by(() => {
		const r = page.url.searchParams.get('return_to') ?? '/';
		return r.startsWith('/') && !r.startsWith('//') && !r.startsWith('/login') ? r : '/';
	});

	const LOGIN_ERRORS = [
		'oidc_disabled',
		'oidc_unavailable',
		'oidc_state',
		'oidc_denied',
		'oidc_signing_key',
		'oidc_failed',
		'internal'
	] as const;
	/** The server sends a failed sign-in back here with `?error=<code>`. */
	const loginError = $derived.by(() => {
		const code = page.url.searchParams.get('error');
		if (!code) return null;
		const known = LOGIN_ERRORS.find((c) => c === code);
		return known ? t(`login.error.${known}`) : t('login.failed');
	});

	async function init() {
		unreachable = false;
		if (await session.load(true)) {
			await goto(returnTo, { replace: true });
			return;
		}
		try {
			config = await auth.config();
		} catch {
			unreachable = true;
		}
	}
	onMount(init);

	async function devLogin(email: string, name: string) {
		if (submitting) return;
		submitting = true;
		error = null;
		try {
			await auth.devLogin(email, name);
			if (await session.load(true)) await goto(returnTo, { replace: true });
			else error = t('login.failed');
		} catch (err) {
			error = errorMessage(err) || t('login.failed');
		} finally {
			submitting = false;
		}
	}
</script>

<svelte:head><title>{t('login.oidc')} · BeeProject</title></svelte:head>

<main
	class="honeycomb relative flex min-h-dvh flex-col items-center justify-center px-4 py-10 pt-safe pb-safe"
>
	<div class="flex w-full max-w-sm animate-dialog-in flex-col items-center">
		<Logo size={112} class="drop-shadow-md" />
		<h1 class="mt-5 text-center text-2xl font-bold tracking-tight text-fg">{t('login.title')}</h1>
		<p class="mt-1.5 text-center text-[0.9375rem] text-pretty text-muted">{t('login.subtitle')}</p>

		<div class="mt-8 w-full rounded-2xl border border-line bg-surface p-6 shadow-md">
			{#if unreachable}
				<h2 class="text-sm font-semibold text-fg">{t('login.unreachable')}</h2>
				<p class="mt-1 text-sm text-muted">{t('login.unreachableHint')}</p>
				<Button class="mt-4" block onclick={init}>{t('common.retry')}</Button>
			{:else if !config}
				<div class="flex h-24 items-center justify-center text-subtle"><Spinner size={20} /></div>
			{:else}
				{#if loginError}
					<div
						class="mb-4 flex items-start gap-2.5 rounded-lg bg-danger-soft px-3 py-2.5 text-sm text-danger-text"
						role="alert"
					>
						<CircleAlert size={16} class="mt-0.5 shrink-0" aria-hidden="true" />
						<span>{loginError}</span>
					</div>
				{/if}
				{#if config.oidc}
					<Button
						variant="primary"
						size="lg"
						block
						href={auth.loginUrl(returnTo)}
						iconRight={ArrowRight}
						data-sveltekit-reload
					>
						{t('login.oidc')}
					</Button>
					<p class="mt-3 text-center text-xs text-pretty text-subtle">{t('login.oidcHint')}</p>
				{:else if !config.dev_auth}
					<h2 class="text-sm font-semibold text-fg">{t('login.unavailable')}</h2>
					<p class="mt-1 text-sm text-pretty text-muted">{t('login.unavailableHint')}</p>
				{/if}

				{#if config.dev_auth}
					{#if config.oidc}<div class="my-5 border-t border-line"></div>{/if}
					<form
						class="flex flex-col gap-3.5"
						onsubmit={(e) => {
							e.preventDefault();
							void devLogin(email.trim(), name.trim());
						}}
					>
						<div>
							<h2 class="flex items-center gap-2 text-sm font-semibold text-fg">
								<FlaskConical size={15} class="text-warning-text" aria-hidden="true" />
								{t('login.dev.title')}
							</h2>
							<p class="mt-0.5 text-xs text-muted">{t('login.dev.hint')}</p>
						</div>
						{#if config.demo_users?.length}
							<div class="flex flex-wrap gap-2" role="group" aria-label={t('login.dev.demo')}>
								{#each config.demo_users as person (person.email)}
									<Button
										class="flex-1"
										title={person.email}
										disabled={submitting}
										onclick={() => devLogin(person.email, '')}
									>
										{person.name}
									</Button>
								{/each}
							</div>
						{/if}
						<Input
							label={t('login.dev.name')}
							bind:value={name}
							autocomplete="name"
							placeholder="Maja Honig"
						/>
						<Input
							label={t('login.dev.email')}
							type="email"
							bind:value={email}
							required
							autocomplete="email"
							placeholder="maja@example.org"
							{error}
						/>
						<Button
							type="submit"
							variant={config.oidc ? 'secondary' : 'primary'}
							block
							loading={submitting}
						>
							{t('login.dev.submit')}
						</Button>
					</form>
				{/if}
			{/if}
		</div>
	</div>
</main>

<style>
	/* A faint honeycomb that fades out towards the edges. */
	.honeycomb::before {
		content: '';
		position: absolute;
		inset: 0;
		pointer-events: none;
		background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='56' height='97' viewBox='0 0 56 97'%3E%3Cpath d='M28 1 55 16.5v31L28 63 1 47.5v-31zM28 65v31M1 47.5-26 63M55 47.5 82 63' fill='none' stroke='%23e59400' stroke-width='1.2'/%3E%3C/svg%3E");
		background-position: center;
		opacity: 0.16;
		mask-image: radial-gradient(ellipse 70% 60% at 50% 45%, black 20%, transparent 75%);
	}
	.honeycomb > :global(*) {
		position: relative;
	}
</style>
