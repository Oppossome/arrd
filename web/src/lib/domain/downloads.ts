// What each library item's downloads add up to, for poster overlays and
// filters. Derived from the queue, so it needs no extra request.

import { formatBytes, formatETA, formatRate, percent } from '../utils/format';
import type { Download, ReleaseTarget } from '../api/types';

/** An item's download state: running downloads, files waiting to be matched, or a failure. */
export type ItemDownload = {
	/** How many episodes are in finished downloads whose files the user must match; absent if there are none. */
	unmatched?: number;
} & (
	| {
			kind: 'active';
			/** 0–100 over all the item's running downloads. */
			percent: number;
			/** Every running download is paused. */
			paused: boolean;
			/** Every running download is finished and waiting to be imported. */
			importing: boolean;
			/** How many episodes the running downloads hold; 0 for movies. */
			episodes: number;
	  }
	| { kind: 'unmatched' }
	| { kind: 'failed' }
);

export const isActive = (d: Download) => d.status === 'downloading' || d.status === 'completed';

/**
 * Groups downloads by the movie or series they are for. Running downloads
 * win, then ones to match; otherwise an item counts as failed while one of its failures needs
 * attention (a later download of the same thing clears it).
 */
export function itemDownloads(rows: Download[]): {
	movies: Map<number, ItemDownload>;
	series: Map<number, ItemDownload>;
} {
	const byItem = { movies: new Map<number, Download[]>(), series: new Map<number, Download[]>() };
	for (const d of rows) {
		const [map, id] = d.movie_id ? [byItem.movies, d.movie_id] : d.series_id ? [byItem.series, d.series_id] : [];
		if (!map || id === undefined) continue;
		map.set(id, [...(map.get(id) ?? []), d]);
	}
	const summarize = (m: Map<number, Download[]>) => {
		const out = new Map<number, ItemDownload>();
		for (const [id, ds] of m) {
			const state = summarizeItem(ds);
			if (state) out.set(id, state);
		}
		return out;
	};
	return { movies: summarize(byItem.movies), series: summarize(byItem.series) };
}

function summarizeItem(ds: Download[]): ItemDownload | undefined {
	const active = ds.filter(isActive);
	const waiting = unmatchedDownloads(ds);
	const unmatched = waiting.length > 0 ? { unmatched: countEpisodes(waiting) } : {};
	if (active.length > 0) {
		let done = 0;
		let total = 0;
		for (const d of active) {
			// Finished-but-unimported data counts as complete even without
			// live progress (e.g. after a restart).
			const t = d.progress?.bytes_total || d.size;
			total += t;
			done += d.status === 'completed' ? t : (d.progress?.bytes_completed ?? 0);
		}
		return {
			kind: 'active',
			percent: percent(done, total),
			paused: active.every((d) => d.paused),
			importing: active.every((d) => d.status === 'completed'),
			episodes: countEpisodes(active),
			...unmatched
		};
	}
	if (waiting.length > 0) return { kind: 'unmatched', ...unmatched };
	return needsAttention(ds).length > 0 ? { kind: 'failed' } : undefined;
}

const countEpisodes = (ds: Download[]) => new Set(ds.flatMap((d) => d.episodes ?? [])).size;

/** Whether two downloads are for the same movie or share an episode. */
function overlaps(a: Download, b: Download): boolean {
	if (a.movie_id || b.movie_id) return a.movie_id === b.movie_id;
	if (!a.series_id || a.series_id !== b.series_id) return false;
	// Without episode details, assume they do.
	if (!a.episodes?.length || !b.episodes?.length) return true;
	return a.episodes.some((e) => b.episodes?.includes(e));
}

const newestFirst = (a: Download, b: Download) => b.added_at.localeCompare(a.added_at) || b.id - a.id;

/**
 * Failed downloads the user may want to act on, newest first: those for a
 * title in the library that nothing newer was downloaded for.
 */
export function needsAttention(rows: Download[]): Download[] {
	const sorted = [...rows].sort(newestFirst);
	return sorted.filter(
		(d, i) => d.status === 'failed' && (d.movie_id || d.series_id) && !sorted.slice(0, i).some((newer) => overlaps(newer, d))
	);
}

/** Finished downloads whose files the user must match to episodes, newest first. */
export function unmatchedDownloads(rows: Download[]): Download[] {
	return rows.filter((d) => d.status === 'unmatched').sort(newestFirst);
}

/** Imported downloads that still upload to others, newest first. */
export function seedingDownloads(rows: Download[]): Download[] {
	return rows.filter((d) => d.seeding).sort(newestFirst);
}

/** Downloads that are over and need nothing from the user, newest first. */
export function pastDownloads(rows: Download[]): Download[] {
	const attention = new Set(needsAttention(rows).map((d) => d.id));
	return rows.filter((d) => !isActive(d) && !d.seeding && d.status !== 'unmatched' && !attention.has(d.id)).sort(newestFirst);
}

/** Running downloads, newest first. */
export function activeDownloads(rows: Download[]): Download[] {
	return rows.filter(isActive).sort(newestFirst);
}

/**
 * What a download holds beyond its title: "3 movies" for a multi-movie
 * pack, its episode codes ("S01E01, S01E02" or "S01E01 … S01E08" when
 * there are many) for TV, else "".
 */
export function downloadContents(d: Download): string {
	if (d.movies?.length) return d.movies.length === 1 ? '1 movie' : `${d.movies.length} movies`;
	const eps = d.episodes ?? [];
	return eps.length > 3 ? `${eps[0]} … ${eps[eps.length - 1]}` : eps.join(', ');
}

/** A download's title and what it holds of it, e.g. "Harbor Watch S01E02". */
export const downloadName = (d: Download) => [d.title || d.release_title, d.title && downloadContents(d)].filter(Boolean).join(' ');

/** 0–100. Finished data counts as complete even without live progress. */
export function downloadPercent(d: Download): number {
	if (d.status === 'completed') return 100;
	return d.progress ? percent(d.progress.bytes_completed, d.progress.bytes_total) : 0;
}

/** What a running or seeding download is doing, in the same words everywhere. */
export function activity(d: Download): string {
	if (d.status === 'completed') return 'Importing';
	if (d.paused) return 'Paused';
	if (!d.progress) return 'Not running';
	if (d.seeding) return d.progress.upload_rate > 0 ? `↑ ${formatRate(d.progress.upload_rate)}` : 'Idle';
	if (!d.progress.have_info) return 'Fetching metadata…';
	return `${formatRate(d.progress.download_rate)} · ${formatETA(d.progress.eta_seconds)} left`;
}

/** What a seeding download has uploaded, and that as a multiple of its size. */
export function uploadedSummary(d: Download): string {
	const uploaded = d.seeding?.uploaded_bytes ?? 0;
	const size = d.progress?.bytes_total || d.size;
	const summary = `${formatBytes(uploaded)} uploaded`;
	return size > 0 ? `${summary} · ratio ${(uploaded / size).toFixed(1)}` : summary;
}

/** The progress bar's colour: green while importing, grey while standing still. */
export function activityTone(d: Download): 'success' | 'info' | 'neutral' {
	if (d.status === 'completed') return 'success';
	return d.paused || !d.progress ? 'neutral' : 'info';
}

/**
 * What to search for to replace a failed download, given its title's TMDB
 * id: the movie, the episode, or the season when it held several episodes.
 * Undefined when no single search covers it (a movie pack, unknown episodes).
 */
export function retryTarget(d: Download, tmdbId: number): ReleaseTarget | undefined {
	if (d.movie_id) return (d.movies?.length ?? 0) > 1 ? undefined : { kind: 'movie', tmdb_id: tmdbId };
	const codes = (d.episodes ?? []).map((e) => /^S(\d+)E(\d+)$/.exec(e)).filter((m) => m !== null);
	if (codes.length === 0) return undefined;
	const season = Number(codes[0][1]);
	if (codes.length === 1) return { kind: 'episode', tmdb_id: tmdbId, season, episode: Number(codes[0][2]) };
	return codes.every((m) => Number(m[1]) === season) ? { kind: 'season', tmdb_id: tmdbId, season } : undefined;
}
