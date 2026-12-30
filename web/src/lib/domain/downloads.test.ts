import { describe, expect, it } from 'vitest';
import {
	activeDownloads,
	activity,
	downloadContents,
	downloadName,
	itemDownloads,
	needsAttention,
	pastDownloads,
	retryTarget,
	seedingDownloads,
	uploadedSummary
} from './downloads';
import type { Download, Progress } from '../api/types';

let nextId = 1;
function dl(over: Partial<Download>): Download {
	return {
		id: nextId++,
		info_hash: 'a'.repeat(40),
		release_title: 'Some.Release.1080p-GRP',
		quality: 'WEBDL-1080p',
		size: 1000,
		status: 'downloading',
		paused: false,
		added_at: '2026-11-20T10:00:00Z',
		...over
	};
}

function progress(done: number, total: number): Progress {
	return {
		info_hash: 'a'.repeat(40),
		name: 'x',
		have_info: true,
		bytes_completed: done,
		bytes_total: total,
		active_peers: 1,
		total_peers: 1,
		seeders: 1,
		complete: done === total,
		download_rate: 0,
		upload_rate: 0,
		eta_seconds: 0,
		countries: []
	};
}

describe('itemDownloads', () => {
	it('sums running downloads per item', () => {
		const { series } = itemDownloads([
			dl({ series_id: 7, progress: progress(250, 1000) }),
			dl({ series_id: 7, status: 'completed', size: 1000 }),
			dl({ series_id: 7, status: 'imported', progress: progress(500, 500) })
		]);
		expect(series.get(7)).toEqual({ kind: 'active', percent: 62.5, paused: false, importing: false, episodes: 0 });
	});

	it('is paused only when every running download is', () => {
		const { movies } = itemDownloads([
			dl({ movie_id: 1, paused: true, progress: progress(1, 10) }),
			dl({ movie_id: 2, paused: true }),
			dl({ movie_id: 2, paused: false })
		]);
		expect(movies.get(1)).toMatchObject({ kind: 'active', paused: true, percent: 10 });
		expect(movies.get(2)).toMatchObject({ paused: false });
	});

	it('marks an item failed only when its newest download failed', () => {
		const { movies } = itemDownloads([
			dl({ movie_id: 1, status: 'failed', added_at: '2026-11-21T00:00:00Z' }),
			dl({ movie_id: 1, status: 'imported', added_at: '2026-11-20T00:00:00Z' }),
			dl({ movie_id: 2, status: 'failed', added_at: '2026-11-19T00:00:00Z' }),
			dl({ movie_id: 2, status: 'imported', added_at: '2026-11-20T00:00:00Z' }),
			dl({ movie_id: 3, status: 'imported' })
		]);
		expect(movies.get(1)).toEqual({ kind: 'failed' });
		expect(movies.has(2)).toBe(false);
		expect(movies.has(3)).toBe(false);
	});

	it('counts the episodes in downloads whose files the user must match', () => {
		const waiting = dl({ series_id: 7, status: 'unmatched', episodes: ['S01E01', 'S01E02'] });
		expect(itemDownloads([waiting]).series.get(7)).toEqual({ kind: 'unmatched', unmatched: 2 });
		expect(itemDownloads([waiting, dl({ series_id: 7, episodes: ['S02E01'] })]).series.get(7)).toMatchObject({
			kind: 'active',
			episodes: 1,
			unmatched: 2
		});
		expect(pastDownloads([waiting])).toEqual([]);
		expect(needsAttention([waiting])).toEqual([]);
	});

	it('prefers a running download over an older failure', () => {
		const { movies } = itemDownloads([
			dl({ movie_id: 1, status: 'failed', added_at: '2026-11-22T00:00:00Z' }),
			dl({ movie_id: 1, status: 'completed', added_at: '2026-11-21T00:00:00Z' })
		]);
		expect(movies.get(1)).toEqual({ kind: 'active', percent: 100, paused: false, importing: true, episodes: 0 });
	});
});

describe('needsAttention', () => {
	it('keeps failures nothing newer was downloaded for, per episode', () => {
		const replaced = dl({ series_id: 7, episodes: ['S01E01'], status: 'failed', added_at: '2026-11-19T00:00:00Z' });
		const newer = dl({ series_id: 7, episodes: ['S01E01', 'S01E02'], status: 'imported' });
		const open = dl({ series_id: 7, episodes: ['S01E03'], status: 'failed', added_at: '2026-11-18T00:00:00Z' });
		const otherShow = dl({ series_id: 8, episodes: ['S01E01'], status: 'failed', added_at: '2026-11-17T00:00:00Z' });
		const unmatched = dl({ status: 'failed' });
		const rows = [replaced, newer, open, otherShow, unmatched];

		expect(needsAttention(rows)).toEqual([open, otherShow]);
		// Everything else that is over is history.
		expect(new Set(pastDownloads(rows))).toEqual(new Set([replaced, newer, unmatched]));
	});
});

describe('seeding', () => {
	const seeding = { uploaded_bytes: 1536, seeded_seconds: 60 };

	it('keeps a download out of the history until it stops', () => {
		const running = dl({ status: 'imported', seeding });
		const over = dl({ status: 'imported' });
		expect(seedingDownloads([running, over])).toEqual([running]);
		expect(pastDownloads([running, over])).toEqual([over]);
	});

	it('says whether anything is being uploaded', () => {
		const at = (upload_rate: number) => dl({ status: 'imported', seeding, progress: { ...progress(1, 1), upload_rate } });
		expect(activity(at(2048))).toBe('↑ 2.0 KiB/s');
		expect(activity(at(0))).toBe('Idle');
		expect(activity(dl({ status: 'imported', seeding }))).toBe('Not running');
	});

	it('gives the ratio to the real size once that is known', () => {
		expect(uploadedSummary(dl({ size: 1024, seeding }))).toBe('1.5 KiB uploaded · ratio 1.5');
		expect(uploadedSummary(dl({ size: 1024, seeding, progress: progress(3072, 3072) }))).toBe('1.5 KiB uploaded · ratio 0.5');
		expect(uploadedSummary(dl({ size: 0, seeding }))).toBe('1.5 KiB uploaded');
	});
});

describe('retryTarget', () => {
	it('searches for what the failed download held', () => {
		expect(retryTarget(dl({ movie_id: 1 }), 900001)).toEqual({ kind: 'movie', tmdb_id: 900001 });
		expect(retryTarget(dl({ series_id: 7, episodes: ['S02E05'] }), 800007)).toEqual({
			kind: 'episode',
			tmdb_id: 800007,
			season: 2,
			episode: 5
		});
		expect(retryTarget(dl({ series_id: 7, episodes: ['S02E05', 'S02E06'] }), 800007)).toEqual({
			kind: 'season',
			tmdb_id: 800007,
			season: 2
		});
	});
	it('gives up when no single search covers it', () => {
		expect(retryTarget(dl({ movie_id: 1, movies: ['Skyfarer (2011)', 'Skyfarer: Ascent (2013)'] }), 900001)).toBeUndefined();
		expect(retryTarget(dl({ series_id: 7, episodes: ['S01E08', 'S02E01'] }), 800007)).toBeUndefined();
		expect(retryTarget(dl({ series_id: 7 }), 800007)).toBeUndefined();
	});
});

describe('activity', () => {
	it('says what a running download is doing', () => {
		expect(activity(dl({ status: 'completed' }))).toBe('Importing');
		expect(activity(dl({ paused: true, progress: progress(1, 2) }))).toBe('Paused');
		expect(activity(dl({}))).toBe('Not running');
		expect(activity(dl({ progress: { ...progress(0, 0), have_info: false } }))).toBe('Fetching metadata…');
		expect(activity(dl({ progress: { ...progress(1, 2), download_rate: 2048, eta_seconds: 65 } }))).toBe('2.0 KiB/s · 1m 05s left');
	});
});

describe('downloadName', () => {
	it('adds the episodes to the title, and falls back to the release', () => {
		expect(downloadName(dl({ title: 'Harbor Watch', episodes: ['S01E02'] }))).toBe('Harbor Watch S01E02');
		expect(downloadName(dl({}))).toBe('Some.Release.1080p-GRP');
	});
});

describe('activeDownloads', () => {
	it('keeps running downloads, newest first', () => {
		const old = dl({ movie_id: 1, added_at: '2026-11-01T00:00:00Z' });
		const recent = dl({ series_id: 2, status: 'completed', added_at: '2026-11-02T00:00:00Z' });
		const done = dl({ movie_id: 3, status: 'imported' });
		const failed = dl({ movie_id: 4, status: 'failed' });
		expect(activeDownloads([old, done, recent, failed])).toEqual([recent, old]);
	});
});

describe('downloadContents', () => {
	it('counts the movies of a pack', () => {
		expect(downloadContents(dl({ movies: ['Skyfarer (2011)', 'Skyfarer: Ascent (2013)', 'Skyfarer: Homeward (2015)'] }))).toBe(
			'3 movies'
		);
		expect(downloadContents(dl({ movies: ['Skyfarer (2011)'] }))).toBe('1 movie');
	});
	it('lists a few episodes and abbreviates many', () => {
		expect(downloadContents(dl({ episodes: ['S01E01', 'S01E02'] }))).toBe('S01E01, S01E02');
		expect(downloadContents(dl({ episodes: ['S01E01', 'S01E02', 'S01E03', 'S01E04'] }))).toBe('S01E01 … S01E04');
	});
	it('is empty for a single movie', () => {
		expect(downloadContents(dl({}))).toBe('');
	});
});
