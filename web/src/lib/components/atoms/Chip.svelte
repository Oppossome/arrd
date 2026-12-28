<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		href: string;
		/** Marks the chip as the current choice. */
		active?: boolean;
		children: Snippet;
	}
	let { href, active = false, children }: Props = $props();
</script>

<a class="chip" class:active {href} aria-current={active ? 'true' : undefined}>{@render children()}</a>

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
	.active {
		border-color: var(--color-control-border);
		background: var(--color-accent-tint);
		color: var(--color-text);
	}
</style>
