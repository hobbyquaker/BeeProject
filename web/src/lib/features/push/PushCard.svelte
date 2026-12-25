<script lang="ts">
	/**
	 * Notifications on this device: a switch, a test, and only once there is a device what they are
	 * about. Where they cannot work, one sentence says what to do instead.
	 */
	import { BellRing, CircleCheck, Smartphone, TriangleAlert, X } from '@lucide/svelte';
	import { onMount } from 'svelte';
	import { NOTIFICATION_KINDS, type UserSettings } from '$lib/api';
	import { Button, Card, ErrorState, IconButton, Switch, toast } from '$lib/components/ui';
	import { t as settingsText } from '$lib/features/settings/messages';
	import { settings } from '$lib/features/settings/settings.svelte';
	import { formatRelative } from '$lib/i18n/index.svelte';
	import { isAppleTouch } from './device';
	import { t } from './messages';
	import { push, surroundings } from './push.svelte';

	let { mine }: { mine: UserSettings } = $props();

	const apple = isAppleTouch(surroundings());
	/** While the browser asks and the server answers: what the switch was put to. */
	let wanted = $state<boolean | null>(null);
	let testing = $state(false);
	let note = $state.raw<{ ok: boolean; text: string } | null>(null);

	onMount(() => {
		void push.load();
		// Back from the settings of the device or browser, where it may have been allowed.
		const back = () => document.visibilityState === 'visible' && void push.load();
		document.addEventListener('visibilitychange', back);
		return () => document.removeEventListener('visibilitychange', back);
	});

	const cannot = $derived.by(() => {
		const why = push.obstacle;
		if (why === 'unsupported' && apple) return t('cannot.unsupportedApple');
		if (why) return t(`cannot.${why}`);
		return push.blocked ? t(apple ? 'blockedApple' : 'blocked') : null;
	});

	async function toggle(on: boolean) {
		wanted = on;
		note = null;
		try {
			if (!on) await push.turnOff();
			else {
				const how = await push.turnOn();
				if (how === 'dismissed' || how === 'failed') note = { ok: false, text: t(how) };
			}
		} catch (e) {
			toast.error(e);
		} finally {
			wanted = null;
		}
	}

	async function test() {
		testing = true;
		note = null;
		const how = await push.test();
		note = { ok: how === 'sent', text: t(`test.${how}`) };
		testing = false;
	}

	async function remove(id: number) {
		try {
			await push.remove(id);
		} catch (e) {
			toast.error(e);
		}
	}
</script>

<Card padding="none" class="divide-y divide-line">
	<div class="px-4 py-4 sm:px-5">
		{#if cannot}
			<p class="flex items-start gap-2.5 text-sm leading-5 text-pretty text-muted">
				<Smartphone size={16} class="mt-0.5 shrink-0" aria-hidden="true" />
				{cannot}
			</p>
		{:else if push.error && !push.loaded}
			<ErrorState error={push.error} size="sm" onretry={() => void push.load()} />
		{:else}
			<div class="flex flex-wrap items-center justify-between gap-3">
				<Switch
					bind:checked={() => wanted ?? push.on, (on) => void toggle(on)}
					disabled={!push.loaded || wanted !== null}
					label={t('on')}
					description={t('on.hint')}
				/>
				{#if push.on && wanted === null}
					<Button size="sm" icon={BellRing} loading={testing} onclick={test}>{t('test')}</Button>
				{/if}
			</div>
		{/if}
		<div role="status">
			{#if note}
				{const Icon = $derived(note.ok ? CircleCheck : TriangleAlert)}
				<p
					class="mt-3 flex items-start gap-2 text-[0.8125rem] leading-5 {note.ok
						? 'text-success-text'
						: 'text-danger-text'}"
				>
					<Icon size={15} class="mt-0.5 shrink-0" aria-hidden="true" />
					{note.text}
				</p>
			{/if}
		</div>
	</div>
	{#if push.others.length > 0}
		<div class="px-4 py-4 sm:px-5">
			<h3 class="text-sm leading-5 font-medium text-fg">{t('others')}</h3>
			<ul class="mt-1.5">
				{#each push.others as device (device.id)}
					<li class="flex min-h-11 items-center gap-3">
						<span class="min-w-0 flex-1">
							<span class="block truncate text-sm leading-5 text-fg">{device.name}</span>
							<span class="block text-xs leading-5 text-muted">
								{t('seen', { when: formatRelative(device.seen_at) })}
							</span>
						</span>
						<IconButton
							icon={X}
							size="sm"
							label={t('remove', { name: device.name })}
							onclick={() => void remove(device.id)}
						/>
					</li>
				{/each}
			</ul>
		</div>
	{/if}
	{#if push.any}
		<fieldset class="flex flex-col gap-4 px-4 py-4 sm:px-5">
			<legend class="contents">
				<span class="text-sm leading-5 font-medium text-fg">{t('kinds')}</span>
			</legend>
			{#each NOTIFICATION_KINDS as kind (kind)}
				<Switch
					checked={mine.push_kinds[kind]}
					label={settingsText(`kind.${kind}`)}
					onchange={(v) => void settings.update({ push_kinds: { ...mine.push_kinds, [kind]: v } })}
				/>
			{/each}
		</fieldset>
	{/if}
</Card>
