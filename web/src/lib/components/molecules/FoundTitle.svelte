<script lang="ts">
	import type { Snippet } from 'svelte';
	import { Icon, Poster, Text } from '#lib/components/atoms/index.js';
	import { plural } from '#lib/domain/diskImport.js';
	import { formatBytes } from '#lib/utils/format.js';
	import type { DiskImportItem } from '#lib/api/types.js';

	interface Props {
		item: DiskImportItem;
		title: string;
		note?: string;
		/** The matched title's poster; an icon stands in without a match. */
		posterSrc?: string;
		actions: Snippet;
	}
	let { item, title, note, posterSrc, actions }: Props = $props();
	const facts = $derived(
		[item.quality, item.episodes && plural(item.episodes, 'episode'), formatBytes(item.size)].filter(Boolean).join(' · ')
	);
</script>

<li>
	<div class="thumb">
		{#if item.match}
			<Poster src={posterSrc} alt={item.match.title} />
		{:else}
			<Icon name={item.media_type === 'movie' ? 'film' : 'tv'} />
		{/if}
	</div>
	<div class="info">
		<span class="title">{title}</span>
		{#if note}<Text size="sm" as="span">{note}</Text>{/if}
		<Text size="xs" tone="muted" mono as="span">{item.path}</Text>
		<Text size="sm" tone="muted" as="span">{facts}</Text>
	</div>
	<div class="actions">{@render actions()}</div>
</li>

<style>
	li {
		display: grid;
		grid-template-columns: 3rem minmax(0, 1fr) auto;
		align-items: center;
		gap: var(--space-4);
		padding: var(--space-3) 0;
		border-bottom: 1px solid var(--color-border);
	}
	li:last-child {
		border-bottom: 0;
	}
	.thumb {
		display: grid;
		justify-items: center;
		color: var(--color-text-muted);
	}
	.thumb > :global(.poster) {
		width: 100%;
	}
	.info {
		display: grid;
		gap: var(--space-1);
	}
	.title {
		font-weight: var(--weight-medium);
		overflow-wrap: anywhere;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: var(--space-2);
	}
	@media (max-width: 48rem) {
		li {
			align-items: start;
			gap: var(--space-2) var(--space-3);
		}
		.actions {
			grid-column: 1 / -1;
			justify-content: flex-start;
		}
	}
</style>
