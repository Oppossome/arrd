<script lang="ts" generics="K extends string">
	import type { Snippet } from 'svelte';
	import { Heading, Icon } from '#lib/components/atoms/index.js';

	interface Props {
		sections: { key: K; label: string; description: string }[];
		/** The section shown. */
		active: K;
		/**
		 * The user picked the section. Phones show either the list or a
		 * section, so without a pick they start at the list.
		 */
		picked: boolean;
		href: (key?: K) => string;
		children: Snippet;
	}
	let { sections, active, picked, href, children }: Props = $props();
</script>

<div class="settings" class:picked>
	<Heading level={1}>Settings</Heading>
	<div class="columns">
		<nav aria-label="Settings sections">
			{#each sections as s (s.key)}
				<a href={href(s.key)} aria-current={s.key === active ? 'page' : undefined}>
					<span class="text"><span>{s.label}</span><span class="description">{s.description}</span></span>
					<span class="chevron"><Icon name="chevron" /></span>
				</a>
			{/each}
		</nav>
		<div class="panel">
			<a class="back" href={href()}><Icon name="chevron-left" />All settings</a>
			{@render children()}
		</div>
	</div>
</div>

<style>
	.settings {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: var(--space-6);
	}
	.columns {
		display: grid;
		grid-template-columns: 15rem minmax(0, 40rem);
		align-items: start;
		gap: var(--space-6);
	}
	nav {
		position: sticky;
		top: var(--space-6);
		display: grid;
		gap: 2px;
	}
	nav a {
		display: flex;
		align-items: center;
		justify-content: space-between;
		padding: var(--space-2) var(--space-3);
		border-radius: var(--radius-md);
		color: inherit;
		font-size: var(--text-sm);
		text-decoration: none;
		transition: background var(--transition-fast);
	}
	nav a:hover {
		background: var(--color-surface);
	}
	nav a[aria-current] {
		background: var(--color-surface-raised);
		font-weight: var(--weight-bold);
	}
	.text {
		display: grid;
	}
	.description {
		color: var(--color-text-muted);
		font-size: var(--text-xs);
		font-weight: var(--weight-normal);
	}
	.chevron,
	.back {
		display: none;
	}
	.panel {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: var(--space-6);
	}
	/* Narrow: the list and a section are separate screens. */
	@media (max-width: 60rem) {
		.columns {
			grid-template-columns: minmax(0, 1fr);
		}
		.settings:not(.picked) .panel,
		.picked nav {
			display: none;
		}
		nav {
			position: static;
		}
		nav a {
			min-height: 3.5rem;
			padding-inline: var(--space-2);
			border-bottom: 1px solid var(--color-border);
			border-radius: 0;
			font-size: var(--text-md);
		}
		nav a[aria-current] {
			background: none;
			font-weight: inherit;
		}
		.chevron {
			display: inline-flex;
			color: var(--color-text-muted);
		}
		.back {
			display: inline-flex;
			align-items: center;
			justify-self: start;
			gap: var(--space-1);
			min-height: var(--control-height);
			color: var(--color-accent);
			font-size: var(--text-sm);
			text-decoration: none;
		}
	}
</style>
