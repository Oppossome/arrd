<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		/** Whether the chip's filter is on. */
		pressed: boolean;
		/** How many results the chip stands for, shown after its label. */
		count?: number;
		/** Something went wrong with what the chip shows. */
		danger?: boolean;
		onclick: () => void;
		children: Snippet;
	}
	let { pressed, count, danger = false, onclick, children }: Props = $props();
</script>

<button type="button" class="chip" class:pressed class:danger aria-pressed={pressed} {onclick}>
	{@render children()}
	{#if count !== undefined}<span class="count">{count}</span>{/if}
</button>

<style>
	.chip {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
		min-height: var(--control-height);
		padding: 0 var(--space-3);
		border: 1px solid transparent;
		border-radius: var(--radius-md);
		background: var(--color-surface);
		color: var(--color-text-muted);
		font: inherit;
		font-size: var(--text-sm);
		text-decoration: none;
		white-space: nowrap;
		cursor: pointer;
		transition:
			background var(--transition-fast),
			color var(--transition-fast),
			border-color var(--transition-fast);
	}
	.chip:hover {
		background: var(--color-surface-raised);
		color: var(--color-text);
	}
	.pressed {
		border-color: var(--color-control-border);
		background: var(--color-accent-tint);
		color: var(--color-text);
	}
	.count {
		color: var(--color-text);
		font-weight: var(--weight-medium);
		font-variant-numeric: tabular-nums;
	}
	.danger,
	.danger .count {
		color: var(--color-danger);
	}
</style>
