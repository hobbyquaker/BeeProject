<script lang="ts">
	/** Renders the toasts of `toast` (lib/stores). Mounted once in the root layout. */
	import { CircleAlert, CircleCheck, Info, X } from '@lucide/svelte';
	import { flip } from 'svelte/animate';
	import { fade, fly } from 'svelte/transition';
	import { t } from '$lib/i18n/index.svelte';
	import { ui } from '$lib/stores/ui.svelte';
	import { toast } from '$lib/stores/toasts.svelte';
	import { aboveDialogs } from '$lib/utils/above';

	const icons = { info: Info, success: CircleCheck, error: CircleAlert };
	const colors = { info: 'text-info', success: 'text-success', error: 'text-danger' };
</script>

<div
	class="pointer-events-none fixed inset-x-0 bottom-0 z-[90] flex flex-col items-center gap-2 px-4 pb-[calc(1rem+var(--toast-offset,0px)+var(--safe-bottom)+var(--keyboard,0px))] sm:inset-x-auto sm:right-[var(--beside,0px)] sm:items-end sm:pr-[calc(1.25rem+var(--safe-right))] sm:pb-[calc(1.25rem+var(--toast-offset,0px)+var(--safe-bottom)+var(--keyboard,0px))] sm:pl-5"
	role="region"
	data-toaster
	style="--beside:{ui.sidePanel ?? 0}px"
	aria-label={t('toast.region')}
>
	{#each toast.items as item (item.id)}
		{const Icon = $derived(icons[item.kind])}
		<div
			{@attach aboveDialogs}
			class="pointer-events-auto flex w-full max-w-sm items-start gap-3 rounded-xl border border-line bg-raised py-3 pr-2 pl-3.5 shadow-lg"
			role={item.kind === 'error' ? 'alert' : 'status'}
			animate:flip={{ duration: 180 }}
			in:fly={{ y: 16, duration: 220 }}
			out:fade={{ duration: 120 }}
		>
			<Icon size={18} class="mt-px shrink-0 {colors[item.kind]}" aria-hidden="true" />
			<div class="min-w-0 flex-1">
				<p class="text-sm leading-5 font-medium break-words text-fg">{item.message}</p>
				{#if item.description}
					<p class="mt-0.5 text-[0.8125rem] break-words text-muted">{item.description}</p>
				{/if}
			</div>
			{#if item.action}
				<button
					type="button"
					class="-my-1 h-7 shrink-0 rounded-md px-2 text-[0.8125rem] font-semibold text-accent-text hover:bg-hover touch:-my-1.5 touch:h-11"
					onclick={() => {
						item.action?.run();
						toast.dismiss(item.id);
					}}
				>
					{item.action.label}
				</button>
			{/if}
			<button
				type="button"
				class="-my-1 inline-flex size-7 shrink-0 items-center justify-center rounded-md text-subtle hover:bg-hover hover:text-fg touch:-my-1.5 touch:size-11"
				aria-label={t('common.dismiss')}
				onclick={() => toast.dismiss(item.id)}
			>
				<X size={15} aria-hidden="true" />
			</button>
		</div>
	{/each}
</div>
