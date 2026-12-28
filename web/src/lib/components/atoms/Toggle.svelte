<script lang="ts">
	interface Props {
		checked: boolean;
		label: string;
		disabled?: boolean;
		onchange?: (checked: boolean) => void;
	}
	let { checked, label, disabled = false, onchange }: Props = $props();
</script>

<button
	type="button"
	role="switch"
	class="toggle"
	class:on={checked}
	aria-checked={checked}
	aria-label={label}
	title={label}
	{disabled}
	onclick={() => onchange?.(!checked)}
>
	<span class="knob"></span>
</button>

<style>
	.toggle {
		position: relative;
		flex-shrink: 0;
		width: 2.25rem;
		height: 1.25rem;
		padding: 0;
		border: 2px solid var(--color-control-border);
		border-radius: var(--radius-pill);
		background: transparent;
		cursor: pointer;
		transition: background var(--transition-fast);
	}
	.on {
		background: var(--color-accent-strong);
		border-color: var(--color-accent-strong);
	}
	.knob {
		position: absolute;
		top: 2px;
		left: 2px;
		width: 0.75rem;
		height: 0.75rem;
		border-radius: var(--radius-pill);
		background: var(--color-text-muted);
		transition: transform var(--transition-fast);
	}
	.on .knob {
		background: var(--color-on-accent);
		transform: translateX(1rem);
	}
	.toggle:disabled {
		opacity: 0.5;
		cursor: not-allowed;
	}
</style>
