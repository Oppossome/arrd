<script lang="ts">
	import { Toast } from '#lib/components/molecules/index.js';
	import { toasts } from '#lib/stores/toast.svelte.js';
</script>

<div class="toasts" aria-live="polite">
	{#each toasts.items as t (t.id)}
		<Toast kind={t.kind} text={t.text} ondismiss={() => toasts.dismiss(t.id)} />
	{/each}
</div>

<style>
	/* Bottom left of the page: row actions sit on the right. */
	.toasts {
		position: fixed;
		bottom: calc(var(--tab-bar) + var(--space-5));
		left: calc(var(--sidebar-width) + var(--space-5));
		z-index: 10;
		display: grid;
		gap: var(--space-2);
		width: min(26rem, calc(100vw - 2 * var(--space-4)));
	}
	@media (max-width: 48rem) {
		.toasts {
			bottom: calc(var(--tab-bar) + var(--space-2));
			left: var(--space-4);
		}
	}
</style>
