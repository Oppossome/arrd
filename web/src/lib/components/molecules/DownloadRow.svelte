<script lang="ts">
	import { IconButton, ProgressBar, Text } from '#lib/components/atoms/index.js';
	import PeerSummary from './PeerSummary.svelte';
	import { backdropURL, posterURL } from '#lib/api/client.js';
	import { activity, activityTone, downloadName, downloadPercent, uploadedSummary } from '#lib/domain/downloads.js';
	import { formatBytes, formatDuration, formatRate } from '#lib/utils/format.js';
	import type { Download } from '#lib/api/types.js';

	interface Props {
		download: Download;
		/** The title's library page; left out on that page itself. */
		href?: string;
		busy?: boolean;
		/** Pausing is for downloads that are not finished. */
		onpause?: () => void;
		onresume?: () => void;
		onremove: () => void;
		onpeers: () => void;
	}
	let { download: d, href, busy = false, onpause, onresume, onremove, onpeers }: Props = $props();

	const name = $derived(downloadName(d));
	const art = $derived(backdropURL(d.backdrop_path) ?? posterURL(d.poster_path, 'w342'));
	const pct = $derived(downloadPercent(d));
	const p = $derived(d.progress);
</script>

<article class="row" aria-label={name}>
	<div class="thumb">{#if art}<img src={art} alt="" loading="lazy" />{/if}</div>
	<div class="info">
		<div class="title">
			{#if href}<a {href}>{name}</a>{:else}<span>{name}</span>{/if}
			{#if !d.seeding}<span class="percent">{d.status === 'completed' ? 'Importing' : `${Math.floor(pct)}%`}</span>{/if}
		</div>
		{#if !d.seeding}<ProgressBar value={pct} label="Download progress" tone={activityTone(d)} />{/if}
		<div class="facts">
			{#if d.seeding}
				<span class:live={(p?.upload_rate ?? 0) > 0}>{activity(d)}</span>
				<span>{uploadedSummary(d)}</span>
				<span>Seeded for {formatDuration(d.seeding.seeded_seconds)}</span>
			{:else if d.status === 'completed'}
				<span>Moving the files into your library</span>
			{:else}
				<span>{p?.have_info ? `${formatBytes(p.bytes_completed)} of ${formatBytes(p.bytes_total)}` : formatBytes(d.size)}</span>
				<span>{activity(d)}</span>
				{#if p && p.upload_rate > 0}<span>↑ {formatRate(p.upload_rate)}</span>{/if}
			{/if}
			{#if p}<PeerSummary countries={p.countries} onclick={onpeers} />{/if}
		</div>
		<Text size="xs" tone="muted" mono as="span">{d.release_title}</Text>
		{#if d.error}<Text size="xs" tone="danger" as="span">{d.error}</Text>{/if}
	</div>
	<div class="actions">
		{#if d.status === 'downloading'}
			{#if d.paused}
				<IconButton icon="play" label="Resume" disabled={busy} onclick={onresume} />
			{:else}
				<IconButton icon="pause" label="Pause" disabled={busy} onclick={onpause} />
			{/if}
		{/if}
		<IconButton icon="trash" label="Remove" tone="danger" disabled={busy} onclick={onremove} />
	</div>
</article>

<style>
	.row {
		display: grid;
		grid-template-columns: 7.5rem minmax(0, 1fr) auto;
		align-items: center;
		gap: var(--space-4);
		padding: var(--space-4) 0;
		border-bottom: 1px solid var(--color-border);
	}
	.row:last-child {
		border-bottom: 0;
	}
	.thumb {
		aspect-ratio: 16 / 9;
		border-radius: var(--radius-sm);
		overflow: hidden;
		background: var(--color-surface-raised);
	}
	img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
	.info {
		display: grid;
		gap: var(--space-1);
		min-width: 0;
	}
	.title {
		display: flex;
		justify-content: space-between;
		gap: var(--space-3);
		font-weight: var(--weight-medium);
		font-variant-numeric: tabular-nums;
	}
	a {
		min-width: 0;
		color: inherit;
		text-decoration: none;
	}
	a:hover {
		text-decoration: underline;
	}
	.percent {
		font-weight: var(--weight-normal);
		white-space: nowrap;
	}
	.facts {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-1) var(--space-3);
		color: var(--color-text-muted);
		font-size: var(--text-sm);
		font-variant-numeric: tabular-nums;
	}
	.live {
		color: var(--color-text);
	}
	.actions {
		display: flex;
		gap: var(--space-1);
	}
	@media (max-width: 48rem) {
		.row {
			grid-template-columns: minmax(0, 1fr) auto;
			gap: var(--space-3);
		}
		.thumb {
			display: none;
		}
	}
</style>
