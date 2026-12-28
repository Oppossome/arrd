<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLButtonAttributes } from 'svelte/elements';

	interface Props extends HTMLButtonAttributes {
		variant?: 'primary' | 'secondary' | 'danger' | 'ghost';
		size?: 'sm' | 'md';
		loading?: boolean;
		/** Goes to a page instead: draws a link that looks like a button. */
		href?: string;
		children: Snippet;
	}

	let { variant = 'secondary', size = 'md', loading = false, href, type = 'button', disabled, children, ...rest }: Props =
		$props();
</script>

{#if href !== undefined}
	<a {href} class="btn {variant} {size}" aria-label={rest['aria-label']}>{@render children()}</a>
{:else}
	<button {type} class="btn {variant} {size}" disabled={disabled || loading} aria-busy={loading} {...rest}>
		{#if loading}<span class="spin" aria-hidden="true"></span>{/if}
		{@render children()}
	</button>
{/if}

<style>
	.btn {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: var(--space-2);
		border: 1px solid transparent;
		border-radius: var(--radius-md);
		background: var(--color-surface-raised);
		color: var(--color-text);
		font: inherit;
		font-weight: var(--weight-medium);
		text-decoration: none;
		white-space: nowrap;
		cursor: pointer;
		transition:
			background var(--transition-fast),
			color var(--transition-fast);
	}
	.md {
		min-height: var(--control-height);
		padding: 0 var(--space-4);
		font-size: var(--text-sm);
	}
	.sm {
		min-height: var(--control-height-sm);
		padding: 0 var(--space-3);
		font-size: var(--text-xs);
	}
	.btn:hover:not(:disabled) {
		background: var(--color-surface-hover);
	}
	.btn:active:not(:disabled) {
		filter: brightness(0.9);
	}
	.primary {
		background: var(--color-accent-strong);
		color: var(--color-on-accent);
		font-weight: var(--weight-bold);
	}
	.primary:hover:not(:disabled) {
		background: var(--color-accent-hover);
	}
	.danger {
		background: var(--color-danger-tint);
		color: var(--color-danger);
	}
	.danger:hover:not(:disabled) {
		background: var(--color-danger-tint-hover);
	}
	.ghost {
		background: transparent;
		color: var(--color-text-muted);
	}
	.ghost:hover:not(:disabled) {
		background: var(--color-surface-raised);
		color: var(--color-text);
	}
	.btn:disabled {
		background: var(--color-surface);
		color: var(--color-text-muted);
		cursor: not-allowed;
	}
	.spin {
		width: 1em;
		height: 1em;
		border: 2px solid currentColor;
		border-right-color: transparent;
		border-radius: var(--radius-pill);
		animation: rot 0.8s linear infinite;
	}
	@keyframes rot {
		to {
			transform: rotate(360deg);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.spin {
			animation-duration: 4s;
		}
	}
</style>
