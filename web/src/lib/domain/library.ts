// The Library page: movies and shows as one list, and how it is narrowed
// and ordered. The view lives in the URL, so Back and reload return to it.

import { LIBRARY, type MediaKind } from '../nav/links';
import type { Movie, Series } from '../api/types';
import type { ItemDownload } from './downloads';
import { formatDate, today } from '../utils/format';

export interface LibraryItem {
	kind: MediaKind;
	id: number;
	tmdbId: number;
	title: string;
	year: number;
	poster?: string;
	addedAt: string;
	/** Movies (0 or 1) or episodes that are out and wanted, but not here or on their way. */
	missing: number;
	/** A movie that is not out yet, or a show with episodes still to air. */
	upcoming: boolean;
	/** TMDB's average score, 0-10; absent without votes. */
	rating?: number;
	download?: ItemDownload;
	/** What there is of it: a movie's quality or release date, or a show's episode count. */
	have: string;
	monitored: boolean;
}

export type LibraryStatus = 'missing' | 'failed' | 'downloading' | 'upcoming';
export type LibrarySort = 'title' | 'year' | 'added' | 'rating';

export interface LibraryView {
	/** Only movies or only shows. */
	kind?: MediaKind;
	status?: LibraryStatus;
	sort: LibrarySort;
	/** Part of a title. */
	text: string;
}

export const statusFilters: { value: LibraryStatus; label: string }[] = [
	{ value: 'missing', label: 'Missing' },
	{ value: 'failed', label: 'Failed' },
	{ value: 'downloading', label: 'Downloading' },
	{ value: 'upcoming', label: 'Not out yet' }
];

export const librarySorts: { value: LibrarySort; label: string }[] = [
	{ value: 'title', label: 'Title' },
	{ value: 'year', label: 'Newest' },
	{ value: 'added', label: 'Recently added' },
	{ value: 'rating', label: 'Top rated' }
];

/** Whether a movie has no file because it isn't out at home yet. */
export const notOutYet = (m: Movie) => !m.file_path && (m.available_from ?? '') > today();

export function movieItem(m: Movie, download?: ItemDownload): LibraryItem {
	return {
		kind: 'movies',
		id: m.id,
		tmdbId: m.tmdb_id,
		title: m.title,
		year: m.year,
		poster: m.poster_path,
		addedAt: m.added_at,
		missing: m.status === 'missing' && !download ? 1 : 0,
		upcoming: notOutYet(m),
		rating: m.rating,
		download,
		have: notOutYet(m) ? `Out ${formatDate(m.available_from)}` : (m.file_quality?.split('-').at(-1) ?? ''),
		monitored: m.monitored
	};
}

/** Episode totals over the regular seasons; specials are extras. */
export function episodeTotals(s: Series): { have: number; aired: number; missing: number; upcoming: number } {
	const total = { have: 0, aired: 0, missing: 0, upcoming: 0 };
	for (const x of s.seasons) {
		if (x.season === 0) continue;
		total.have += x.downloaded;
		total.aired += x.aired;
		total.upcoming += x.upcoming;
		if (s.monitored) total.missing += x.missing;
	}
	return total;
}

export function seriesItem(s: Series, download?: ItemDownload): LibraryItem {
	const { have, aired, missing, upcoming } = episodeTotals(s);
	const underWay = (download?.kind === 'active' ? download.episodes : 0) + (download?.unmatched ?? 0);
	return {
		kind: 'series',
		id: s.id,
		tmdbId: s.tmdb_id,
		title: s.title,
		year: s.year,
		poster: s.poster_path,
		addedAt: s.added_at,
		missing: Math.max(0, missing - underWay),
		upcoming: upcoming > 0,
		rating: s.rating,
		download,
		have: `${have}/${aired} episodes`,
		monitored: s.monitored
	};
}

export function hasStatus(i: LibraryItem, status: LibraryStatus): boolean {
	switch (status) {
		case 'missing':
			return i.missing > 0;
		case 'failed':
			return i.download?.kind === 'failed';
		case 'downloading':
			return i.download?.kind === 'active';
		case 'upcoming':
			return i.upcoming;
	}
}

const sortName = (i: LibraryItem) => i.title.replace(/^(the|an?) /i, '');
const orders: Record<LibrarySort, (a: LibraryItem, b: LibraryItem) => number> = {
	title: (a, b) => sortName(a).localeCompare(sortName(b)),
	year: (a, b) => b.year - a.year || sortName(a).localeCompare(sortName(b)),
	added: (a, b) => b.addedAt.localeCompare(a.addedAt),
	rating: (a, b) => (b.rating ?? 0) - (a.rating ?? 0) || sortName(a).localeCompare(sortName(b))
};

/** The titles a view shows, in its order. */
export function applyView(items: LibraryItem[], view: LibraryView): LibraryItem[] {
	const text = view.text.trim().toLowerCase();
	return items
		.filter(
			(i) =>
				(!view.kind || i.kind === view.kind) &&
				(!view.status || hasStatus(i, view.status)) &&
				i.title.toLowerCase().includes(text)
		)
		.sort(orders[view.sort]);
}

/** A view from the URL; anything unknown falls back to showing everything by title. */
export function parseView(params: Pick<URLSearchParams, 'get'>): LibraryView {
	const kind = params.get('kind');
	return {
		kind: kind === 'movies' || kind === 'series' ? kind : undefined,
		status: statusFilters.find((s) => s.value === params.get('status'))?.value,
		sort: librarySorts.find((s) => s.value === params.get('sort'))?.value ?? 'title',
		text: params.get('q') ?? ''
	};
}

export function viewHref(view: LibraryView): string {
	const params = new URLSearchParams();
	if (view.kind) params.set('kind', view.kind);
	if (view.status) params.set('status', view.status);
	if (view.sort !== 'title') params.set('sort', view.sort);
	if (view.text) params.set('q', view.text);
	const query = params.toString();
	return query ? `${LIBRARY}?${query}` : LIBRARY;
}
