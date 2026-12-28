<script lang="ts">
	import { Badge, Button, Text } from '#lib/components/atoms/index.js';
	import { downloadName } from '#lib/domain/downloads.js';
	import { timeAgo } from '#lib/utils/format.js';
	import type { Download } from '#lib/api/types.js';

	interface Props {
		download: Download;
		/** The title's library page; left out on that page itself. */
		href?: string;
		/** A search for the next best release is under way. */
		searching?: boolean;
		/** Search for the next best release; left out when no search fits. */
		onretry?: () => void;
		/** Pick another release; left out when no search fits. */
		onchoose?: () => void;
		ondismiss: () => void;
	}
	let { download: d, href, searching = false, onretry, onchoose, ondismiss }: Props = $props();
	const name = $derived(downloadName(d));
</script>

<article class="failed" aria-label="{name}, failed">
	<div class="info">
		<div class="title">
			{#if href}<a {href}>{name}</a>{:else}<span>{name}</span>{/if}
			<Badge tone="danger">Failed</Badge>
			<Text size="sm" tone="muted" as="span">{timeAgo(d.added_at)}</Text>
		</div>
		<Text size="sm">{d.error ?? 'The download failed.'}</Text>
		<Text size="xs" tone="muted" mono as="span">{d.release_title}</Text>
	</div>
	<div class="actions">
		{#if onretry}<Button variant="primary" loading={searching} onclick={onretry}>{searching ? 'Searching…' : 'Get next best'}</Button>{/if}
		{#if onchoose}<Button onclick={onchoose}>Choose another…</Button>{/if}
		<Button variant="ghost" onclick={ondismiss} aria-label="Dismiss {name}">Dismiss</Button>
	</div>
</article>

<style>
	.failed {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-4);
		padding: var(--space-4) var(--space-5);
		border-radius: var(--radius-lg);
		background: var(--color-danger-surface);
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
