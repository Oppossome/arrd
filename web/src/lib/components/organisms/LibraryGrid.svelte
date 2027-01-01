<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { useIsRequester } from '#lib/api/user.js';
	import { Button, Select, Skeleton, ToggleChip } from '#lib/components/atoms/index.js';
	import { EmptyState, ErrorMessage, PosterCard, PosterWall, SearchBox, SegmentedControl } from '#lib/components/molecules/index.js';
	import { posterURL } from '#lib/api/client.js';
	import { queries, useMutation } from '#lib/api/query.js';
	import { itemDownloads } from '#lib/domain/downloads.js';
	import {
		applyView,
		hasStatus,
		librarySorts,
		movieItem,
		seriesItem,
		statusFilters,
		type LibraryItem,
		type LibraryView
	} from '#lib/domain/library.js';
	import { browseHref, importHref, libraryHref, type MediaKind } from '#lib/nav/links.js';
	import { toasts } from '#lib/stores/toast.svelte.js';

	interface Props {
		view: LibraryView;
		/** The user narrowed or reordered the library. */
		onchange: (next: LibraryView) => void;
	}
	let { view, onchange }: Props = $props();

	const movies = createQuery(() => queries.movies());
	const series = createQuery(() => queries.seriesList());
	const requester = useIsRequester();
	const queue = createQuery(() => ({ ...queries.queue(), enabled: !requester }));

	const items = $derived.by((): LibraryItem[] => {
		const downloads = itemDownloads(queue.data ?? []);
		return [
			...(movies.data ?? []).map((m) => movieItem(m, downloads.movies.get(m.id))),
			...(series.data ?? []).map((s) => seriesItem(s, downloads.series.get(s.id)))
		];
	});
	const pending = $derived(movies.isPending || series.isPending);
	const error = $derived(movies.error ?? series.error);
	const shown = $derived(applyView(items, view));

	const countOf = (kind?: MediaKind) => items.filter((i) => !kind || i.kind === kind).length;
	const kinds = $derived([
		{ value: 'all' as const, label: `All ${countOf()}` },
		{ value: 'movies' as const, label: `Movies ${countOf('movies')}` },
		{ value: 'series' as const, label: `Shows ${countOf('series')}` }
	]);
	// A filter that matches nothing is left out, unless it is on.
	const statuses = $derived(
		statusFilters
			.map((s) => ({ ...s, count: items.filter((i) => (!view.kind || i.kind === view.kind) && hasStatus(i, s.value)).length }))
			.filter((s) => s.count > 0 || view.status === s.value)
	);

	const missing = $derived(shown.reduce((n, i) => n + i.missing, 0));
	const autoSearch = useMutation('autoSearch');
	let searching = $state(false);

	/** Searches for every shown title's missing items, one title at a time to go easy on the indexers. */
	async function getMissing() {
		const wanted = shown.filter((i) => i.missing > 0);
		let started = 0;
		searching = true;
		try {
			for (const i of wanted) {
				const result = await autoSearch.mutateAsync({ kind: i.kind === 'movies' ? 'movie' : 'series', tmdb_id: i.tmdbId });
				started += result.grabbed.length;
			}
			toasts.push(started > 0 ? 'success' : 'info', started > 0 ? `Started ${started} download${started === 1 ? '' : 's'}` : 'No acceptable release found');
		} catch {
			// The query client already reported it.
		} finally {
			searching = false;
		}
	}

	const clear = () => onchange({ sort: view.sort, text: '' });
	const text = $derived(view.text.trim());
</script>

{#if pending}
	<PosterWall>{#each Array(12) as _, i (i)}<Skeleton height="16rem" />{/each}</PosterWall>
{:else if error}
	<ErrorMessage {error} />
{:else if items.length === 0}
	<EmptyState message="Your library is empty. Add a movie or show and arrd finds, downloads and files it for you, or start with the files you already have.">
		{#snippet action()}
			<div class="actions">
				<Button variant="primary" href={browseHref('movies')}>Browse movies</Button>
				<Button variant="primary" href={browseHref('series')}>Browse shows</Button>
				{#if !requester}<Button href={importHref()}>Import existing files…</Button>{/if}
			</div>
		{/snippet}
	</EmptyState>
{:else}
	<section class="library" aria-label="Titles">
		<div class="tools">
			<div class="find">
				<SearchBox
					bind:value={() => view.text, (v) => onchange({ ...view, text: v })}
					label="Find in library"
					placeholder="Find in library"
				/>
				<div class="sort">
					<Select
						aria-label="Sort library"
						value={view.sort}
						options={librarySorts}
						onchange={(e) => onchange({ ...view, sort: e.currentTarget.value as LibraryView['sort'] })}
					/>
				</div>
			</div>
			<div class="filters">
				<SegmentedControl
					label="Type"
					options={kinds}
					value={view.kind ?? 'all'}
					onselect={(k) => onchange({ ...view, kind: k === 'all' ? undefined : k })}
				/>
				{#each statuses as s (s.value)}
					<ToggleChip
						pressed={view.status === s.value}
						count={s.count}
						danger={s.value === 'failed'}
						onclick={() => onchange({ ...view, status: view.status === s.value ? undefined : s.value })}
					>
						{s.label}
					</ToggleChip>
				{/each}
			</div>
		</div>

		{#if view.kind || view.status || text}
			<div class="summary">
				<span role="status">
					{shown.length} title{shown.length === 1 ? '' : 's'}{#if view.status === 'missing' && missing > 0}, {missing} missing{/if}
				</span>
				{#if !requester && view.status === 'missing' && missing > 0}
					<Button variant="primary" loading={searching} onclick={getMissing}>{searching ? 'Searching…' : `Get all ${missing}`}</Button>
				{/if}
			</div>
		{/if}

		{#if shown.length === 0}
			<EmptyState message={text ? `Nothing in your library matches “${text}”.` : 'Nothing matches these filters.'}>
				{#snippet action()}
					<div class="actions">
						<Button onclick={clear}>Clear filters</Button>
						{#if text}
							<Button href={browseHref('movies', { title: text })}>Search all movies</Button>
							<Button href={browseHref('series', { title: text })}>Search all shows</Button>
						{/if}
					</div>
				{/snippet}
			</EmptyState>
		{:else}
			<PosterWall>
				{#each shown as item (`${item.kind}-${item.id}`)}
					<PosterCard
						href={libraryHref(item.kind, item.id)}
						title={item.title}
						year={item.year}
						posterSrc={posterURL(item.poster, 'w342')}
						subtitle={[item.have, !item.monitored && 'Not monitored'].filter(Boolean).join(' · ')}
						missing={item.missing}
						download={item.download}
					/>
				{/each}
			</PosterWall>
		{/if}
	</section>
{/if}

<style>
	.library {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: var(--space-4);
	}
	/* Filters left, search right; the search comes first for the keyboard. */
	.tools {
		display: flex;
		flex-flow: row-reverse wrap;
		justify-content: space-between;
		gap: var(--space-3);
	}
	.find {
		display: flex;
		flex: 1 1 20rem;
		max-width: 25rem;
		gap: var(--space-3);
	}
	.find > :global(:first-child) {
		flex: 1;
	}
	.sort {
		flex: 0 0 10rem;
	}
	.filters {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		margin-right: auto;
	}
	.filters > :global(*) {
		flex-shrink: 0;
	}
	.summary,
	.actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-3);
	}
	.summary {
		justify-content: space-between;
		color: var(--color-text-muted);
		font-size: var(--text-sm);
	}
	.actions {
		justify-content: center;
	}
	@media (max-width: 72rem) {
		.tools {
			flex-flow: column nowrap;
		}
		.find {
			flex: none;
			max-width: none;
		}
	}
	@media (max-width: 48rem) {
		.tools {
			flex-direction: column-reverse;
			gap: var(--space-2);
		}
		.sort {
			flex-basis: 8rem;
		}
		/* One line that scrolls to the screen's edges; the padding keeps focus rings inside. */
		.filters {
			margin: -4px calc(-1 * var(--gutter));
			padding: 4px var(--gutter);
			overflow-x: auto;
			scrollbar-width: none;
		}
	}
</style>
