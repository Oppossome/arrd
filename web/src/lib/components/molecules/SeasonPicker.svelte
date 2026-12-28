<script lang="ts">
	import { ProgressBar } from '#lib/components/atoms/index.js';

	interface SeasonCard {
		number: number;
		label: string;
		/** Episodes in the library and aired; left out for shows that aren't in it. */
		have?: number;
		aired?: number;
	}
	interface Props {
		seasons: SeasonCard[];
		active: number;
		onselect: (season: number) => void;
	}
	let { seasons, active, onselect }: Props = $props();

	let strip = $state<HTMLDivElement>();
	// Long shows start at their latest season, which may be out of sight.
	$effect(() => {
		const el = strip?.querySelector<HTMLElement>('[aria-selected="true"]');
		if (strip && el) strip.scrollLeft = el.offsetLeft - (strip.clientWidth - el.offsetWidth) / 2;
	});
</script>

<div class="seasons" role="tablist" aria-label="Seasons" bind:this={strip}>
	{#each seasons as s (s.number)}
		<button type="button" role="tab" aria-selected={s.number === active} onclick={() => onselect(s.number)}>
			<span class="line">
				<span>{s.label}</span>
				{#if s.have !== undefined}<span>{s.have}/{s.aired}</span>{/if}
			</span>
			{#if s.have !== undefined && s.aired !== undefined}
				<ProgressBar
					value={s.aired > 0 ? (s.have / s.aired) * 100 : 0}
					label="{s.label}: episodes you have"
					tone={s.have >= s.aired ? 'success' : 'warning'}
				/>
			{/if}
		</button>
	{/each}
</div>

<style>
	/* The padding keeps focus rings inside the scroll box. */
	.seasons {
		position: relative;
		display: flex;
		gap: var(--space-2);
		margin: -4px;
		padding: 4px;
		overflow-x: auto;
		scrollbar-width: thin;
		scrollbar-color: var(--color-surface-hover) transparent;
	}
	button {
		display: grid;
		align-content: center;
		gap: var(--space-2);
		flex: 0 0 9.5rem;
		min-height: var(--control-height);
		padding: var(--space-3);
		border: 1px solid transparent;
		border-radius: var(--radius-md);
		background: var(--color-surface);
		color: var(--color-text-muted);
		font: inherit;
		font-size: var(--text-sm);
		text-align: left;
		cursor: pointer;
		transition: background var(--transition-fast);
	}
	button:hover {
		background: var(--color-surface-raised);
	}
	button[aria-selected='true'] {
		border-color: var(--color-control-border);
		background: var(--color-accent-tint);
		color: var(--color-text);
	}
	.line {
		display: flex;
		justify-content: space-between;
		gap: var(--space-2);
		font-variant-numeric: tabular-nums;
	}
</style>
