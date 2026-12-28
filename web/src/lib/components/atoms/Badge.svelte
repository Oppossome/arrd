<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { Tone } from '#lib/domain/status.js';

	interface Props {
		tone?: Tone;
		/** Coloured text without the mark, for facts such as a quality. */
		plain?: boolean;
		children: Snippet;
	}
	let { tone = 'neutral', plain = false, children }: Props = $props();
</script>

<span class="badge {tone}" class:plain>{@render children()}</span>

<style>
	/* A mark and a word. Hollow means there is nothing yet, solid means there is. */
	.badge {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
		font-size: var(--text-xs);
		font-weight: var(--weight-medium);
		white-space: nowrap;
	}
	.badge::before {
		content: '';
		flex-shrink: 0;
		width: 0.5rem;
		height: 0.5rem;
		border: 1.5px solid currentColor;
		border-radius: var(--radius-pill);
	}
	.success::before,
	.info::before {
		background: currentColor;
	}
	.danger::before {
		border-radius: 1px;
		background: currentColor;
		transform: rotate(45deg) scale(0.85);
	}
	.plain::before {
		content: none;
	}
	.neutral {
		color: var(--color-neutral);
	}
	.info {
		color: var(--color-info);
	}
	.success {
		color: var(--color-success);
	}
	.warning {
		color: var(--color-warning);
	}
	.danger {
		color: var(--color-danger);
	}
</style>
