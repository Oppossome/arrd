<script lang="ts">
	import { Badge, Button, Text } from '#lib/components/atoms/index.js';
	import { downloadName } from '#lib/domain/downloads.js';
	import { matchHref } from '#lib/nav/links.js';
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

<article aria-label="{name}, needs matching">
	<div class="info">
		<div class="title">
			{#if href}<a {href}>{name}</a>{:else}<span>{name}</span>{/if}
			<Badge tone="warning">Needs matching</Badge>
		</div>
		<Text size="sm">{d.error ?? 'arrd can’t tell which episodes its files are.'}</Text>
		<Text size="xs" tone="muted" mono as="span">{d.release_title}</Text>
	</div>
	<div class="actions">
		<Button variant="primary" href={matchHref(d.id)} aria-label="Match files of {name}">Match files…</Button>
		<Button variant="ghost" onclick={onremove} aria-label="Remove {name}">Remove…</Button>
	</div>
</article>

<style>
	article {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-4);
		padding: var(--space-4) var(--space-5);
		border-radius: var(--radius-lg);
		background: var(--color-surface);
	}
	.info {
		display: grid;
		flex: 1 1 20rem;
		gap: var(--space-1);
		min-width: 0;
	}
	.title,
	.actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-1) var(--space-3);
	}
	.title {
		font-weight: var(--weight-medium);
	}
	a {
		color: inherit;
		text-decoration: none;
	}
	a:hover {
		text-decoration: underline;
	}
</style>
