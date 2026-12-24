<script lang="ts">
	/** The overview of someone without projects: an invitation with three ways to start. */
	import { ArrowRight, PaintRoller, PartyPopper, Plus, Sprout } from '@lucide/svelte';
	import { Button, Card } from '$lib/components/ui';
	import type { IconComponent } from '$lib/components/ui';
	import { session } from '$lib/stores/session.svelte';
	import { firstName } from './logic';
	import { t } from './messages';
	import { newProject } from './new-project.svelte';

	type World = { id: 'home' | 'hobby' | 'party'; icon: IconComponent; tile: string };
	const worlds: World[] = [
		{ id: 'home', icon: PaintRoller, tile: 'bg-info-soft text-info-text' },
		{ id: 'hobby', icon: Sprout, tile: 'bg-success-soft text-success-text' },
		{ id: 'party', icon: PartyPopper, tile: 'bg-danger-soft text-danger-text' }
	];
</script>

<div
	class="mx-auto flex w-full max-w-4xl animate-fade-in flex-col items-center px-4 pt-8 pb-14 text-center sm:px-6 sm:pt-14"
>
	<img
		src="/brand/logo.svg"
		alt=""
		class="size-24 drop-shadow-sm select-none sm:size-32"
		draggable="false"
	/>
	<h1 class="mt-5 text-2xl font-semibold tracking-tight text-fg sm:text-3xl">
		{t('welcome.title', { name: firstName(session.user?.name ?? '') })}
	</h1>
	<p class="mt-2.5 max-w-xl text-[0.9375rem] leading-relaxed text-pretty text-muted">
		{t('welcome.body')}
	</p>

	<ul class="mt-9 grid w-full gap-3 text-left sm:grid-cols-3 sm:gap-4">
		{#each worlds as world (world.id)}
			<li>
				<Card interactive class="group relative h-full">
					<div class="flex h-full gap-4 sm:flex-col">
						<span
							class="flex size-11 shrink-0 items-center justify-center rounded-xl {world.tile}"
							aria-hidden="true"
						>
							<world.icon size={22} strokeWidth={1.8} />
						</span>
						<div class="min-w-0 flex-1">
							<button
								type="button"
								class="flex items-center gap-1.5 text-left text-[0.9375rem] font-semibold text-fg outline-none after:absolute after:inset-0 after:rounded-xl focus-visible:after:outline-2 focus-visible:after:outline-offset-2 focus-visible:after:outline-ring"
								onclick={() => newProject.open(t(`welcome.${world.id}Name`))}
							>
								{t(`welcome.${world.id}`)}
								<ArrowRight
									size={15}
									class="text-subtle transition-transform duration-200 group-hover:translate-x-0.5"
									aria-hidden="true"
								/>
							</button>
							<p class="mt-1 text-[0.8125rem] leading-5 text-pretty text-muted">
								{t(`welcome.${world.id}Hint`)}
							</p>
						</div>
					</div>
				</Card>
			</li>
		{/each}
	</ul>

	<Button variant="primary" size="lg" icon={Plus} class="mt-7" onclick={() => newProject.open()}>
		{t('welcome.other')}
	</Button>
	<p class="mt-6 text-[0.8125rem] text-pretty text-subtle">{t('welcome.shared')}</p>
</div>
