<script lang="ts">
	import { IconButton, Text } from '#lib/components/atoms/index.js';
	import type { ToastKind } from '#lib/stores/toast.svelte.js';

	interface Props {
		kind: ToastKind;
		text: string;
		ondismiss: () => void;
	}
	let { kind, text, ondismiss }: Props = $props();
</script>

<div class="toast {kind}" role={kind === 'error' ? 'alert' : 'status'}>
	<Text size="sm" as="span">{text}</Text>
	<IconButton icon="x" label="Dismiss" onclick={ondismiss} />
</div>

<style>
	.toast {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-3);
		padding: var(--space-2) var(--space-2) var(--space-2) var(--space-4);
		border: 1px solid var(--color-hairline);
		border-radius: var(--radius-md);
		background: var(--color-surface-raised);
		box-shadow: var(--shadow-raised);
	}
	.toast::before {
		content: '';
		flex-shrink: 0;
		width: 0.5rem;
		height: 0.5rem;
		border-radius: var(--radius-pill);
		background: var(--color-info);
	}
	.toast > :global(span) {
		flex: 1;
		overflow-wrap: anywhere;
	}
	.success::before {
		background: var(--color-success);
	}
	.error::before {
		background: var(--color-danger);
	}
</style>
