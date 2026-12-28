<script lang="ts">
	import { Icon, Input } from '#lib/components/atoms/index.js';

	interface Props {
		value: string;
		label: string;
		placeholder?: string;
	}
	let { value = $bindable(''), label, placeholder }: Props = $props();
</script>

<div class="search">
	<Icon name="search" size={16} />
	<Input type="search" bind:value aria-label={label} {placeholder} />
</div>

<style>
	.search {
		position: relative;
		min-width: 0;
		color: var(--color-text-muted);
	}
	.search > :global(svg) {
		position: absolute;
		top: 50%;
		left: var(--space-3);
		transform: translateY(-50%);
		pointer-events: none;
	}
	.search > :global(input) {
		padding-left: 2.5rem;
	}
</style>
