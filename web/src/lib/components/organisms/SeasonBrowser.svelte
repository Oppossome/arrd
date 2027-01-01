<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { useIsRequester } from '#lib/api/user.js';
	import { Badge, Button, Heading, ProgressBar, Spinner, Text, ToggleChip } from '#lib/components/atoms/index.js';
	import { EmptyState, EpisodeCard, ErrorMessage, MonitorToggle, SeasonPicker } from '#lib/components/molecules/index.js';
	import { stillURL } from '#lib/api/client.js';
	import { episodeCode, formatBytes, formatDate } from '#lib/utils/format.js';
	import { compareSeasons, seasonName } from '#lib/domain/requests.js';
	import { DOWNLOADS, matchHref } from '#lib/nav/links.js';
	import { activeDownloads, activityTone, downloadPercent, activity, unmatchedDownloads } from '#lib/domain/downloads.js';
	import { queries, useMutation } from '#lib/api/query.js';
	import type { SourcesRequest } from '#lib/domain/releases.js';
	import type { Tone } from '#lib/domain/status.js';
	import { toasts } from '#lib/stores/toast.svelte.js';
	import type { AutoSearchResult, Download, Episode, LookupEpisode } from '#lib/api/types.js';

	interface Props {
		/** The TMDB series to show... */
		tmdbId?: number;
		/** ...or a library series. A TMDB series that is in the library is shown as one too. */
		seriesId?: number;
		/** Show the sources to download a season or an episode from. */
		ondownload: (request: SourcesRequest) => void;
	}
	let { tmdbId, seriesId, ondownload }: Props = $props();

	const libSeries = createQuery(() => ({ ...queries.series(seriesId ?? 0), enabled: seriesId !== undefined }));
	const resolvedTMDBId = $derived(tmdbId ?? libSeries.data?.tmdb_id);
	const show = createQuery(() => ({ ...queries.discoverShow(resolvedTMDBId ?? 0), enabled: !!resolvedTMDBId }));
	/** The library series, if the show is in the library. */
	const librarySeriesId = $derived(seriesId ?? show.data?.library_id);
	const series = createQuery(() => ({
		...queries.series(librarySeriesId ?? 0),
		enabled: librarySeriesId !== undefined
	}));
	const libraryEpisodes = createQuery(() => ({
		...queries.episodes(librarySeriesId ?? 0),
		enabled: librarySeriesId !== undefined
	}));
	const requester = useIsRequester();
	const queue = createQuery(() => ({
		...queries.queue({ seriesId: librarySeriesId }),
		enabled: librarySeriesId !== undefined && !requester
	}));
	const byEpisode = (downloads: Download[]) =>
		new Map(downloads.flatMap((d) => (d.episodes ?? []).map((e): [string, Download] => [e, d])));
	/** Running downloads by the episode codes they hold. */
	const running = $derived(byEpisode(activeDownloads(queue.data ?? [])));
	/** Downloads whose files the user must match, by the episodes they may hold. */
	const unmatched = $derived(byEpisode(unmatchedDownloads(queue.data ?? [])));
	const toMatch = (row: Row) => (row.library?.file_path ? undefined : unmatched.get(episodeCode(season ?? 0, row.number)));
	const title = $derived(show.data?.title ?? series.data?.title ?? '');

	interface SeasonTab {
		number: number;
		episodes: number;
		name?: string;
		airDate?: string;
	}
	// Seasons in order, specials last. TMDB lists them; the library is the fallback.
	const seasons = $derived.by((): SeasonTab[] => {
		const fromTMDB = (show.data?.seasons ?? []).map((s) => ({
			number: s.season_number,
			episodes: s.episode_count,
			name: s.name,
			airDate: s.air_date
		}));
		const list = fromTMDB.length
			? fromTMDB
			: (series.data?.seasons ?? []).map((s) => ({ number: s.season, episodes: s.episodes }));
		return list
			.filter((s) => s.episodes > 0)
			.toSorted((a, b) => compareSeasons(a.number, b.number));
	});

	let picked = $state<number | undefined>();
	// The latest regular season until the user picks one.
	const season = $derived(
		picked !== undefined && seasons.some((s) => s.number === picked)
			? picked
			: (seasons.findLast((s) => s.number !== 0) ?? seasons[0])?.number
	);
	const current = $derived(seasons.find((s) => s.number === season));

	const details = createQuery(() => ({
		...queries.discoverSeason(resolvedTMDBId ?? 0, season ?? 0),
		enabled: !!resolvedTMDBId && season !== undefined
	}));
	const seasonStatus = $derived(series.data?.seasons.find((s) => s.season === season));

	interface Row {
		number: number;
		meta?: LookupEpisode;
		library?: Episode;
	}
	// TMDB's episodes (with stills and synopses), matched to library episodes by number.
	const rows = $derived.by((): Row[] => {
		const lib = new Map((libraryEpisodes.data ?? []).filter((e) => e.season === season).map((e) => [e.episode, e]));
		const meta = details.data?.episodes ?? [];
		const numbers = new Set([...meta.map((e) => e.episode), ...lib.keys()]);
		const byNumber = new Map(meta.map((e) => [e.episode, e]));
		return [...numbers].sort((a, b) => a - b).map((n) => ({ number: n, meta: byNumber.get(n), library: lib.get(n) }));
	});
	// Hides the episodes in the library, to see what is left.
	let onlyMissing = $state(false);
	const shownRows = $derived(onlyMissing ? rows.filter((r) => !r.library?.file_path) : rows);
	const loadingEpisodes = $derived(
		(details.isPending && details.fetchStatus !== 'idle') || (librarySeriesId !== undefined && libraryEpisodes.isPending)
	);

	const today = new Date().toISOString().slice(0, 10);
	const airDate = (row: Row) => row.meta?.air_date ?? row.library?.air_date;
	const upcoming = (row: Row) => (airDate(row) ?? '') > today;
	const isMissing = (row: Row) =>
		!!row.library && !row.library.file_path && !row.library.downloading && row.library.monitored && !!airDate(row) && !upcoming(row);
	/** What needs saying about an episode; one that is in the library or under way speaks for itself. */
	function episodeNote(row: Row): { label: string; tone: Tone } | undefined {
		if (toMatch(row)) return { label: 'Needs matching', tone: 'warning' };
		if (row.library?.file_path || row.library?.downloading) return undefined;
		if (upcoming(row)) return { label: `Airs ${formatDate(airDate(row))}`, tone: 'neutral' };
		if (!row.library) return undefined;
		if (isMissing(row)) return { label: 'Missing', tone: 'warning' };
		return { label: airDate(row) ? 'Not monitored' : 'Not aired', tone: 'neutral' };
	}
	const missing = $derived(rows.filter(isMissing).length);

	// Targets are by TMDB id: a show in the library is searched as such.
	function downloadSeason(n: number) {
		ondownload({ title: `${title} · ${seasonName(n)}`, target: { kind: 'season', tmdb_id: resolvedTMDBId!, season: n } });
	}
	function downloadEpisode(n: number, row: Row) {
		const name = row.meta?.title || row.library?.title;
		ondownload({
			title: `${title} · ${episodeCode(n, row.number)}${name ? ` ${name}` : ''}`,
			target: { kind: 'episode', tmdb_id: resolvedTMDBId!, season: n, episode: row.number }
		});
	}

	// Library-only controls: monitoring and automatic search.
	const setSeasonMonitored = useMutation('setSeasonMonitored');
	const autoSearch = useMutation('autoSearch');
	const setEpisodeMonitored = useMutation('setEpisodeMonitored');
	let searching = $state<string | null>(null);

	function reportGrabs(r: AutoSearchResult) {
		const n = r.grabbed.length;
		if (n === 0) toasts.push('info', 'No acceptable release found');
		else toasts.push('success', n === 1 ? `Downloading ${r.grabbed[0].release_title}` : `Started ${n} downloads`);
	}
	function autoSearchSeason(n: number) {
		searching = `s${n}`;
		autoSearch.mutate(
			{ kind: 'season', tmdb_id: resolvedTMDBId!, season: n },
			{ onSuccess: reportGrabs, onSettled: () => (searching = null) }
		);
	}
	function autoSearchEpisode(e: Episode) {
		searching = `e${e.id}`;
		autoSearch.mutate(
			{ kind: 'episode', tmdb_id: resolvedTMDBId!, season: e.season, episode: e.episode },
			{ onSuccess: reportGrabs, onSettled: () => (searching = null) }
		);
	}
</script>

{#if show.isPending && libSeries.isPending && seasons.length === 0}
	<Spinner label="Loading seasons" />
{:else if seasons.length === 0}
	{#if show.isError && !series.data}
		<ErrorMessage error={show.error} />
	{:else}
		<EmptyState message="TMDB lists no episodes for this show yet." />
	{/if}
{:else if season !== undefined && current}
	<section class="browser" aria-label="Seasons">
		<SeasonPicker
			seasons={seasons.map((s) => {
				const status = series.data?.seasons.find((x) => x.season === s.number);
				return { number: s.number, label: seasonName(s.number), have: status?.downloaded, aired: status?.aired };
			})}
			active={season}
			onselect={(n) => (picked = n)}
		/>

		<div class="season-head">
			<Heading level={2}>{current.name || seasonName(season)}</Heading>
			{#if !requester && librarySeriesId !== undefined && seasonStatus}
				<MonitorToggle
					monitored={seasonStatus.monitored > 0}
					what={season === 0 ? 'specials' : `season ${season}`}
					onchange={(v) => setSeasonMonitored.mutate({ seriesId: librarySeriesId, season, monitored: v })}
				/>
			{/if}
			<Text size="sm" tone="muted" as="span">
				{current.episodes} episode{current.episodes === 1 ? '' : 's'}{current.airDate ? ` · ${current.airDate.slice(0, 4)}` : ''}
			</Text>
			{#if seasonStatus && seasonStatus.downloaded > 0 && !seasonStatus.complete}
				<ToggleChip pressed={onlyMissing} onclick={() => (onlyMissing = !onlyMissing)}>Hide what I have</ToggleChip>
			{/if}
			{#if !requester}
				<div class="season-actions">
					{#if librarySeriesId !== undefined && missing > 0}
						<Button loading={searching === `s${season}`} onclick={() => autoSearchSeason(season)}>Get {missing} missing</Button>
					{/if}
					<Button onclick={() => downloadSeason(season)}>
						{seasonStatus?.complete && seasonStatus.downloaded > 0 ? 'Replace season…' : 'Choose season pack…'}
					</Button>
				</div>
			{/if}
		</div>
		{#if details.data?.overview}<Text size="sm" tone="muted">{details.data.overview}</Text>{/if}
		{#if details.isError}<ErrorMessage error={details.error} />{/if}

		{#if loadingEpisodes}
			<Spinner label="Loading episodes" />
		{:else}
			<div class="episodes">
				{#each shownRows as row (row.number)}
					{@const lib = row.library}
					<EpisodeCard
						season={season}
						episode={row.number}
						title={row.meta?.title || lib?.title || ''}
						overview={row.meta?.overview}
						airDate={row.meta?.air_date ?? lib?.air_date}
						runtime={row.meta?.runtime}
						rating={row.meta?.vote_average}
						stillSrc={stillURL(row.meta?.still_path)}
					>
						{#snippet status()}
							{@const note = episodeNote(row)}
							{#if note}<Badge tone={note.tone}>{note.label}</Badge>{/if}
							{#if lib?.file_path}<Badge tone="success" plain>{lib.file_quality ?? 'Downloaded'}</Badge>{/if}
							{#if lib?.file_size}<Text size="xs" tone="muted" as="span">{formatBytes(lib.file_size)}</Text>{/if}
						{/snippet}
						{#snippet actions()}
							{@const code = episodeCode(season, row.number)}
							{@const d = running.get(code)}
							{@const waiting = toMatch(row)}
							{#if !requester}
								{#if librarySeriesId !== undefined && lib}
									<MonitorToggle
										monitored={lib.monitored}
										what={code}
										onchange={(v) => setEpisodeMonitored.mutate({ seriesId: librarySeriesId, episodeId: lib.id, monitored: v })}
									/>
								{/if}
								{#if d}
									<a class="under-way" href={DOWNLOADS} aria-label="{code}: {activity(d)}. View download">
										<span>{d.status === 'completed' || d.paused ? activity(d) : `Downloading, ${Math.floor(downloadPercent(d))}%`}</span>
										<ProgressBar value={downloadPercent(d)} label="{code} progress" tone={activityTone(d)} />
									</a>
								{:else if waiting}
									<Button size="sm" href={matchHref(waiting.id)} aria-label="Match files for {code}">Match…</Button>
								{:else if lib?.file_path}
									<Button size="sm" variant="ghost" aria-label="Replace {code}" onclick={() => downloadEpisode(season, row)}>Replace…</Button>
								{:else if !upcoming(row)}
									{#if librarySeriesId !== undefined && lib}
										<Button size="sm" aria-label="Get {code}" loading={searching === `e${lib.id}`} onclick={() => autoSearchEpisode(lib)}>Get</Button>
									{/if}
									<Button size="sm" variant="ghost" aria-label="Choose a release for {code}" onclick={() => downloadEpisode(season, row)}>
										Choose…
									</Button>
								{/if}
							{/if}
						{/snippet}
					</EpisodeCard>
				{:else}
					<EmptyState message="Nothing left to show in this season.">
						{#snippet action()}{#if onlyMissing}<Button onclick={() => (onlyMissing = false)}>Show all episodes</Button>{/if}{/snippet}
					</EmptyState>
				{/each}
			</div>
		{/if}
	</section>
{/if}

<style>
	.browser {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: var(--space-4);
	}
	.season-head,
	.season-actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-3);
	}
	.season-actions {
		margin-left: auto;
	}
	.under-way {
		display: grid;
		gap: var(--space-2);
		min-width: 9rem;
		color: inherit;
		font-size: var(--text-sm);
		text-decoration: none;
	}
	@media (max-width: 48rem) {
		.season-actions {
			flex-basis: 100%;
			margin: 0;
		}
		.under-way {
			flex: 1;
		}
	}
</style>
