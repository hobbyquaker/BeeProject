<script lang="ts">
	/** What the shapes in the timeline mean. Drawn with the same shapes, in miniature. */
	import { tt } from './messages';

	let { target = false, class: className = '' }: { target?: boolean; class?: string } = $props();
</script>

<ul class="tl-legend {className}" aria-label={tt('tl.legend')}>
	<li><span class="k-bar k-planned"></span>{tt('tl.legend.planned')}</li>
	<li><span class="k-bar k-running"></span>{tt('tl.legend.running')}</li>
	<li><span class="k-bar k-done"></span>{tt('tl.legend.done')}</li>
	<li><span class="k-diamond"></span>{tt('tl.legend.due')}</li>
	<li>
		<span class="k-plan">
			<span class="k-plan-marker"></span><span class="k-plan-link"></span>
		</span>{tt('tl.legend.plannedStart')}
	</li>
	<li><span class="k-overrun"></span>{tt('tl.legend.overdue')}</li>
	<li>
		<svg width="22" height="10" viewBox="0 0 22 10" aria-hidden="true" class="text-muted">
			<path d="M1 5H17" stroke="currentColor" stroke-width="1.5" fill="none" />
			<path d="M15 1.5L20 5L15 8.5Z" fill="currentColor" />
		</svg>{tt('tl.legend.dependency')}
	</li>
	<li>
		<svg width="22" height="10" viewBox="0 0 22 10" aria-hidden="true" class="text-danger">
			<path
				d="M1 5H17"
				stroke="currentColor"
				stroke-width="1.5"
				stroke-dasharray="3 2.5"
				fill="none"
			/>
			<path d="M15 1.5L20 5L15 8.5Z" fill="currentColor" />
		</svg>{tt('tl.legend.conflict')}
	</li>
	{#if target}
		<li><span class="k-bar k-after"></span>{tt('tl.legend.afterTarget')}</li>
	{/if}
</ul>

<style>
	.tl-legend {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.375rem 1.125rem;
		margin: 0;
		padding: 0;
		color: var(--muted);
		font-size: 0.75rem;
		list-style: none;
	}
	li {
		display: inline-flex;
		align-items: center;
		gap: 0.4375rem;
		white-space: nowrap;
	}
	.k-bar {
		display: inline-block;
		width: 22px;
		height: 10px;
		border-radius: 3.5px;
	}
	.k-planned {
		border: 1.5px dashed color-mix(in srgb, var(--cat-ready) 80%, var(--fg));
		background: color-mix(in srgb, var(--cat-ready) 15%, var(--surface));
	}
	.k-running {
		background: var(--cat-active);
	}
	.k-done {
		background: color-mix(in srgb, var(--cat-done) 78%, var(--surface));
	}
	.k-after {
		margin-inline: 3px;
		background: color-mix(in srgb, var(--cat-backlog) 30%, var(--surface));
		box-shadow:
			0 0 0 1.5px var(--surface),
			0 0 0 3px var(--danger);
	}
	.k-diamond {
		width: 8px;
		height: 8px;
		margin-inline: 2px;
		border-radius: 2px;
		background: var(--cat-backlog);
		transform: rotate(45deg);
	}
	.k-plan {
		position: relative;
		display: inline-flex;
		width: 22px;
		height: 10px;
		align-items: center;
	}
	.k-plan-marker {
		position: relative;
		z-index: 1;
		width: 7px;
		height: 7px;
		margin-left: 1.5px;
		border: 1.5px solid color-mix(in srgb, var(--fg) 42%, var(--surface));
		border-radius: 2px;
		background: var(--surface);
		transform: rotate(45deg);
	}
	.k-plan-link {
		flex: 1;
		border-top: 1.5px dotted color-mix(in srgb, var(--fg) 38%, var(--surface));
	}
	.k-overrun {
		width: 22px;
		height: 8px;
		border-radius: 0 4px 4px 0;
		background: repeating-linear-gradient(
			-45deg,
			var(--danger) 0 3px,
			color-mix(in srgb, var(--danger) 30%, var(--surface)) 3px 6px
		);
	}
</style>
