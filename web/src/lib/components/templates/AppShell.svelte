<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		sidebar: Snippet;
		banner?: Snippet;
		children: Snippet;
	}
	let { sidebar, banner, children }: Props = $props();
</script>

<div class="shell">
	<a class="skip" href="#content">Skip to content</a>
	<aside class="sidebar">{@render sidebar()}</aside>
	<div class="main">
		{@render banner?.()}
		<main class="content" id="content" tabindex="-1">{@render children()}</main>
	</div>
</div>

<style>
	.shell {
		display: grid;
		/* minmax(0, …) stops wide children from stretching the page past the viewport. */
		grid-template-columns: var(--sidebar-width) minmax(0, 1fr);
		min-height: 100vh;
	}
	.skip {
		position: absolute;
		top: -4rem;
		left: var(--space-2);
		z-index: 9;
		padding: var(--space-2) var(--space-4);
		border-radius: var(--radius-md);
		background: var(--color-accent-strong);
		color: var(--color-on-accent);
	}
	.skip:focus {
		top: var(--space-2);
	}
	.main {
		display: grid;
		grid-template-rows: auto 1fr;
		/* An explicit row keeps the content in place when there is no banner. */
		grid-template-columns: minmax(0, 1fr);
		min-width: 0;
	}
	.content {
		grid-row: 2;
		min-width: 0;
		padding: var(--space-6) var(--gutter) var(--space-7);
		overflow-x: clip;
	}
	.content:focus {
		outline: none;
	}
	/* Phones and small tablets: the sidebar becomes a tab bar at the bottom. */
	@media (max-width: 48rem) {
		.shell {
			grid-template-columns: minmax(0, 1fr);
		}
		.sidebar {
			position: fixed;
			inset: auto 0 0;
			z-index: 4;
			border-top: 1px solid var(--color-hairline);
			background: var(--color-surface);
		}
		.content {
			padding-block: var(--space-4) calc(var(--tab-bar) + var(--space-6));
		}
	}
</style>
