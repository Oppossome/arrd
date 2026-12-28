<script lang="ts">
	import type { Snippet } from 'svelte';

	/** Poster cards (or their skeletons) in a wrapping grid. */
	let { children }: { children: Snippet } = $props();
</script>

<div class="wall">{@render children()}</div>

<style>
	.wall {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(var(--poster-min), 1fr));
		gap: var(--space-5) var(--space-4);
	}
	@media (max-width: 48rem) {
		.wall {
			gap: var(--space-4) var(--space-3);
		}
	}
</style>
