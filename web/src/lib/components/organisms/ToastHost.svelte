<script lang="ts">
	import { Toast } from '#lib/components/molecules/index.js';
	import { toasts } from '#lib/stores/toast.svelte.js';

	let host = $state<HTMLDivElement>();

	// A modal dialog covers everything outside it, whatever its z-index, and
	// keeps it from being clicked. So the toasts live in the innermost open
	// dialog, and go back where they were once it closes.
	$effect(() => {
		const el = host;
		const home = el?.parentElement;
		if (!el || !home) return;
		const place = () => {
			const parent = [...document.querySelectorAll('dialog[open]')].at(-1) ?? home;
			if (el.parentElement !== parent) parent.append(el);
		};
		place();
		const observer = new MutationObserver(place);
		observer.observe(document.body, { subtree: true, childList: true, attributeFilter: ['open'] });
		return () => {
			observer.disconnect();
			el.remove();
		};
	});
</script>

<div bind:this={host} class="toasts" aria-live="polite">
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
