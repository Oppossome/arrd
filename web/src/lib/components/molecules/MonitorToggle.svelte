<script lang="ts">
	import { Icon, IconButton } from '#lib/components/atoms/index.js';

	interface Props {
		monitored: boolean;
		what: string;
		disabled?: boolean;
		/** Render as a full button with a caption, for action rows. */
		showLabel?: boolean;
		onchange: (monitored: boolean) => void;
	}
	let { monitored, what, disabled = false, showLabel = false, onchange }: Props = $props();
</script>

{#if showLabel}
	<button
		type="button"
		class="button"
		aria-pressed={monitored}
		aria-label="Monitor {what}"
		{disabled}
		onclick={() => onchange(!monitored)}
	>
		<Icon name="bookmark" />{monitored ? 'Monitored' : 'Monitor'}
	</button>
{:else}
	<IconButton
		icon="bookmark"
		label="Monitor {what}"
		title={monitored ? `Monitoring ${what}` : `Not monitoring ${what}`}
		aria-pressed={monitored}
		{disabled}
		onclick={() => onchange(!monitored)}
	/>
{/if}

<style>
	.button {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
		min-height: var(--control-height);
		padding: 0 var(--space-4);
		border: 0;
		border-radius: var(--radius-md);
		background: var(--color-surface-raised);
		color: var(--color-text);
		font: inherit;
		font-size: var(--text-sm);
		font-weight: var(--weight-medium);
		cursor: pointer;
		transition: background var(--transition-fast);
	}
	.button:hover:not(:disabled) {
		background: var(--color-surface-hover);
	}
	.button[aria-pressed='true'] > :global(svg) {
		fill: currentColor;
	}
	.button:disabled {
		color: var(--color-text-muted);
		cursor: not-allowed;
	}
</style>
