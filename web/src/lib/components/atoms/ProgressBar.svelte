<script lang="ts">
	interface Props {
		/** 0–100 */
		value: number;
		label: string;
		tone?: 'info' | 'success' | 'warning' | 'danger' | 'neutral';
	}
	let { value, label, tone = 'info' }: Props = $props();
	const clamped = $derived(Math.max(0, Math.min(100, value)));
</script>

<div class="track" role="progressbar" aria-label={label} aria-valuemin={0} aria-valuemax={100} aria-valuenow={clamped}>
	<div class="fill {tone}" style:width="{clamped}%"></div>
</div>

<style>
	.track {
		height: 3px;
		border-radius: var(--radius-pill);
		background: var(--color-track);
		overflow: hidden;
	}
	.fill {
		height: 100%;
		border-radius: inherit;
		transition: width var(--transition-fast);
	}
	.info {
		background: var(--color-info);
	}
	.success {
		background: var(--color-success);
	}
	.warning {
		background: var(--color-warning);
	}
	.neutral {
		background: var(--color-text-muted);
	}
	.danger {
		background: var(--color-danger);
	}
</style>
