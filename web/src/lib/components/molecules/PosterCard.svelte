<script lang="ts">
	import { Icon, Poster, ProgressBar } from '#lib/components/atoms/index.js';
	import type { ItemDownload } from '#lib/domain/downloads.js';

	interface Props {
		href: string;
		title: string;
		year?: number;
		posterSrc?: string;
		subtitle?: string;
		/** How many movies or episodes are missing; shown unless a download needs the user. */
		missing?: number;
		/** Marks a title that is in the library, on pages that show others too. */
		inLibrary?: boolean;
		/** What is under way for it, waits for the user, or failed. */
		download?: ItemDownload;
	}
	let { href, title, year, posterSrc, subtitle, missing = 0, inLibrary = false, download }: Props = $props();

	const active = $derived(download?.kind === 'active' ? download : undefined);
	const underWay = $derived.by(() => {
		if (!active) return '';
		if (active.importing) return 'Importing';
		if (active.episodes > 0) return active.paused ? `${active.episodes} paused` : `${active.episodes} episode${active.episodes === 1 ? '' : 's'}`;
		const percent = `${Math.floor(active.percent)}%`;
		return active.paused ? `Paused at ${percent}` : percent;
	});
</script>

<!-- Posters only carry what needs attention or is under way; complete titles stay clean. -->
<a class="card" {href}>
	<div class="art">
		<Poster src={posterSrc} alt={title} />
		{#if download?.kind === 'failed'}
			<span class="corner failed">Failed</span>
		{:else if download?.unmatched !== undefined}
			<span class="corner missing">Match files</span>
		{:else if missing > 0}
			<span class="corner missing">{missing === 1 ? 'Missing' : `${missing} missing`}</span>
		{:else if inLibrary}
			<span class="corner owned"><Icon name="bookmark" size={14} /></span>
		{/if}
		{#if active}
			<div class="under-way">
				<span class="plate"><Icon name="download" size={12} />{underWay}</span>
				<ProgressBar
					value={active.percent}
					label="{title} download"
					tone={active.importing ? 'success' : active.paused ? 'neutral' : 'info'}
				/>
			</div>
		{/if}
	</div>
	<span class="name">{title}</span>
	<span class="sub">{[year || '—', subtitle].filter(Boolean).join(' · ')}</span>
</a>

<style>
	.card {
		display: grid;
		align-content: start;
		min-width: 0;
		border-radius: var(--radius-md);
		color: inherit;
		text-decoration: none;
	}
	.art {
		position: relative;
		margin-bottom: var(--space-2);
		border-radius: var(--radius-md);
		overflow: hidden;
	}
	.art::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: inherit;
		box-shadow: inset 0 0 0 2px transparent;
		pointer-events: none;
		transition: box-shadow var(--transition-fast);
	}
	.card:hover .art::after {
		box-shadow: inset 0 0 0 2px var(--color-text);
	}
	.name,
	.sub {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.name {
		font-size: var(--text-sm);
		font-weight: var(--weight-medium);
	}
	.sub {
		color: var(--color-text-muted);
		font-size: var(--text-xs);
		font-variant-numeric: tabular-nums;
	}
	.corner,
	.plate {
		padding: 1px 7px;
		border-radius: var(--radius-sm);
		background: var(--color-scrim);
		font-size: var(--text-xs);
		font-variant-numeric: tabular-nums;
		line-height: 1.7;
	}
	.corner {
		position: absolute;
		top: 6px;
		right: 6px;
		font-weight: var(--weight-bold);
	}
	.missing {
		color: var(--color-warning);
	}
	.failed {
		background: var(--color-danger);
		color: var(--color-bg);
	}
	.owned {
		display: grid;
		place-items: center;
		width: 1.5rem;
		height: 1.5rem;
		padding: 0;
	}
	.under-way {
		position: absolute;
		inset: auto 0 0;
	}
	.plate {
		display: inline-flex;
		align-items: center;
		gap: var(--space-1);
		margin: 0 6px 6px;
		font-weight: var(--weight-medium);
		white-space: nowrap;
	}
</style>
