<script lang="ts">
	import { Badge, IconButton } from '#lib/components/atoms/index.js';
	import { downloadName } from '#lib/domain/downloads.js';
	import { formatBytes, timeAgo } from '#lib/utils/format.js';
	import type { Download } from '#lib/api/types.js';

	interface Props {
		download: Download;
		/** The title's library page; left out on that page itself. */
		href?: string;
		onremove: () => void;
	}
	let { download: d, href, onremove }: Props = $props();
	const name = $derived(downloadName(d));
</script>

<li>
	{#if href}<a {href}>{name}</a>{:else}<span class="name">{name}</span>{/if}
	<span class="release" title={d.release_title}>{d.release_title}</span>
	<span class="muted size">{formatBytes(d.size)}</span>
	<span class="muted when">
		{#if d.status === 'failed'}<Badge tone="danger">Failed</Badge> {timeAgo(d.added_at)}{:else}Imported {timeAgo(d.imported_at ?? d.added_at)}{/if}
	</span>
	<IconButton icon="trash" tone="danger" label="Remove {d.release_title}" onclick={onremove} />
</li>

<style>
	li {
		display: grid;
		grid-template-columns: minmax(0, 13rem) minmax(0, 1fr) 5rem 11rem auto;
		align-items: center;
		gap: var(--space-4);
		padding: var(--space-1) 0;
		border-bottom: 1px solid var(--color-border);
		font-size: var(--text-sm);
	}
	li:last-child {
		border-bottom: 0;
	}
	a,
	.name {
		color: inherit;
		font-weight: var(--weight-medium);
		text-decoration: none;
	}
	a:hover {
		text-decoration: underline;
	}
	.release {
		overflow: hidden;
		color: var(--color-text-muted);
		font-family: var(--font-mono);
		font-size: var(--text-xs);
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.muted {
		color: var(--color-text-muted);
		font-variant-numeric: tabular-nums;
	}
	@media (max-width: 72rem) {
		li {
			grid-template-columns: minmax(0, 1fr) auto auto;
		}
		.release,
		.size {
			display: none;
		}
	}
	@media (max-width: 48rem) {
		li {
			grid-template-columns: minmax(0, 1fr) auto;
			gap: 0 var(--space-3);
			padding-block: var(--space-2);
		}
		.when {
			grid-row: 2;
		}
		li > :global(button) {
			grid-row: 1 / 3;
			grid-column: 2;
		}
	}
</style>
