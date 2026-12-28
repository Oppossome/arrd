<script lang="ts" generics="K extends string">
	interface Props {
		options: { value: K; label: string }[];
		value: K;
		/** Names the group for assistive technology. */
		label: string;
		onselect: (value: K) => void;
	}
	let { options, value, label, onselect }: Props = $props();
</script>

<div class="segmented" role="group" aria-label={label}>
	{#each options as o (o.value)}
		<button type="button" aria-pressed={o.value === value} onclick={() => onselect(o.value)}>{o.label}</button>
	{/each}
</div>

<style>
	.segmented {
		display: inline-flex;
		flex-shrink: 0;
		border-radius: var(--radius-md);
		background: var(--color-surface);
	}
	button {
		min-height: var(--control-height);
		padding: 0 var(--space-3);
		border: 1px solid transparent;
		border-radius: var(--radius-md);
		background: none;
		color: var(--color-text-muted);
		font: inherit;
		font-size: var(--text-sm);
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
		cursor: pointer;
		transition:
			background var(--transition-fast),
			color var(--transition-fast);
	}
	button:hover {
		background: var(--color-surface-raised);
		color: var(--color-text);
	}
	button[aria-pressed='true'] {
		border-color: var(--color-control-border);
		background: var(--color-accent-tint);
		color: var(--color-text);
	}
</style>
