import { describe, expect, it } from 'vitest';
import { applyView, episodeTotals, movieItem, parseView, seriesItem, viewHref, type LibraryView } from './library';
import type { Movie, Series } from '../api/types';

const movie = (id: number, title: string, over: Partial<Movie> = {}): Movie => ({
	id,
	tmdb_id: 900000 + id,
	title,
	original_title: title,
	year: 2020,
	overview: '',
	root_folder_id: 1,
	monitored: true,
	added_at: '2026-11-01T00:00:00Z',
	status: 'downloaded',
	...over
});
const show = (seasons: [season: number, downloaded: number, aired: number, monitored: number][], monitored = true) =>
	({
		...movie(1, 'Harbor Watch'),
		monitored,
		seasons: seasons.map(([season, downloaded, aired, m]) => ({
			season,
			episodes: 10,
			downloaded,
			aired,
			monitored: m,
			complete: downloaded >= aired
		}))
	}) as unknown as Series;
const downloading = { kind: 'active' as const, percent: 5, paused: false, importing: false, episodes: 2 };

describe('episodeTotals', () => {
	it('adds up the regular seasons and leaves specials out', () => {
		expect(episodeTotals(show([[0, 0, 5, 5], [1, 8, 8, 10], [2, 1, 4, 10]]))).toEqual({ have: 9, aired: 12, missing: 3 });
	});
	it('counts nothing as missing that isn’t monitored', () => {
		expect(episodeTotals(show([[1, 2, 8, 0]])).missing).toBe(0);
		expect(episodeTotals(show([[1, 2, 8, 1]])).missing).toBe(1);
		expect(episodeTotals(show([[1, 2, 8, 10]], false)).missing).toBe(0);
	});
});

describe('library items', () => {
	it('does not count what is already downloading as missing', () => {
		expect(seriesItem(show([[1, 3, 8, 10]])).missing).toBe(5);
		expect(seriesItem(show([[1, 3, 8, 10]]), downloading).missing).toBe(3);
		expect(movieItem(movie(1, 'Old Pier', { status: 'missing' })).missing).toBe(1);
		expect(movieItem(movie(1, 'Old Pier', { status: 'missing' }), downloading).missing).toBe(0);
	});
});

describe('applyView', () => {
	const items = [
		movieItem(movie(1, 'The Old Pier', { year: 2001, added_at: '2026-11-03T00:00:00Z' })),
		movieItem(movie(2, 'Lantern Bay', { year: 2021, status: 'missing' })),
		seriesItem(show([[1, 8, 8, 10]]), { kind: 'failed' })
	];
	const titles = (over: Partial<LibraryView>) => applyView(items, { sort: 'title', text: '', ...over }).map((i) => i.title);

	it('orders by title without its article, by year or by date added', () => {
		expect(titles({})).toEqual(['Harbor Watch', 'Lantern Bay', 'The Old Pier']);
		expect(titles({ sort: 'year' })).toEqual(['Lantern Bay', 'Harbor Watch', 'The Old Pier']);
		expect(titles({ sort: 'added' })[0]).toBe('The Old Pier');
	});
	it('narrows by kind, status and part of the title', () => {
		expect(titles({ kind: 'series' })).toEqual(['Harbor Watch']);
		expect(titles({ status: 'missing' })).toEqual(['Lantern Bay']);
		expect(titles({ status: 'failed' })).toEqual(['Harbor Watch']);
		expect(titles({ status: 'downloading' })).toEqual([]);
		expect(titles({ text: ' PIER ' })).toEqual(['The Old Pier']);
	});
});

describe('library view in the URL', () => {
	it('survives the round trip', () => {
		const view: LibraryView = { kind: 'series', status: 'missing', sort: 'added', text: 'harbor watch' };
		expect(viewHref(view)).toBe('/library?kind=series&status=missing&sort=added&q=harbor+watch');
		expect(parseView(new URL(viewHref(view), 'http://arrd.local').searchParams)).toEqual(view);
	});
	it('leaves defaults out and ignores unknown values', () => {
		expect(viewHref({ sort: 'title', text: '' })).toBe('/library');
		expect(parseView(new URLSearchParams('kind=songs&status=odd&sort=size'))).toEqual({
			kind: undefined,
			status: undefined,
			sort: 'title',
			text: ''
		});
	});
});
