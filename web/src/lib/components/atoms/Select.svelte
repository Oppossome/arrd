<script lang="ts" generics="V extends string | number">
	import type { HTMLSelectAttributes } from 'svelte/elements';

	interface Props extends Omit<HTMLSelectAttributes, 'value'> {
		value: V;
		options: { value: V; label: string }[];
		/** More options, under headings. */
		groups?: { label: string; options: { value: V; label: string }[] }[];
	}
	let { value = $bindable(), options, groups = [], ...rest }: Props = $props();
</script>

<select bind:value {...rest}>
	{#each options as opt (opt.value)}
		<option value={opt.value}>{opt.label}</option>
	{/each}
	{#each groups as group (group.label)}
		<optgroup label={group.label}>
			{#each group.options as opt (opt.value)}
				<option value={opt.value}>{opt.label}</option>
			{/each}
		</optgroup>
	{/each}
</select>

<style>
	/* The arrow is --color-text-muted; an inline image can't read tokens. */
	select {
		width: 100%;
		min-height: var(--control-height);
		padding: 0 2.125rem 0 var(--space-3);
		border: 1px solid transparent;
		border-radius: var(--radius-md);
		background: var(--color-surface-raised)
			url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='16' height='16' fill='none' stroke='%23a5a099' stroke-width='1.6' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='m4.5 6.5 3.5 3.5 3.5-3.5'/%3E%3C/svg%3E")
			no-repeat right 0.625rem center;
		appearance: none;
		color: var(--color-text);
		font: inherit;
		font-size: var(--text-sm);
		text-overflow: ellipsis;
		cursor: pointer;
		transition: background-color var(--transition-fast);
	}
	select:hover {
		background-color: var(--color-surface-hover);
	}
</style>
