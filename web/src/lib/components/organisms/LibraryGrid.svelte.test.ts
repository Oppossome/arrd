import { fireEvent, screen, waitFor } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { download, progress } from '../../../test/fixtures';
import { mockFetch, renderWithClient } from '../../../test/helpers';
import type { Movie } from '#lib/api/types.js';
import type { LibraryView } from '#lib/domain/library.js';
import LibraryGrid from './LibraryGrid.svelte';

afterEach(() => vi.unstubAllGlobals());

function movie(id: number, title: string, status: Movie['status']): Movie {
	return {
		id,
		tmdb_id: 900000 + id,
		title,
		original_title: title,
		year: 2021,
		overview: '',
		root_folder_id: 1,
		monitored: true,
		added_at: '2026-11-01T00:00:00Z',
		status
	};
}
const routes = {
	'GET /api/v1/movies': () =>
		Response.json([
			movie(1, 'Lantern Bay', 'downloading'),
			movie(2, 'Copper Hollow', 'missing'),
			movie(3, 'Old Pier', 'downloaded'),
			movie(4, 'Tin Meadow', 'missing')
		]),
	'GET /api/v1/series': () =>
		Response.json([
			{
				...movie(1, 'Harbor Watch', 'missing'),
				tmdb_id: 800001,
				seasons: [{ season: 1, episodes: 8, downloaded: 5, monitored: 8, aired: 7, missing: 2, upcoming: 1, complete: false }]
			}
		]),
	'GET /api/v1/queue': () =>
		Response.json([
			download({ movie_id: 1, progress: progress({ bytes_completed: 400, bytes_total: 1000 }) }),
			download({ movie_id: 2, status: 'failed' }),
			download({ movie_id: 3, status: 'imported' })
		])
};
const all: LibraryView = { sort: 'title', text: '' };

describe('LibraryGrid', () => {
	it('shows movies and shows together, with what is under way or needs attention', async () => {
		mockFetch(routes);
		renderWithClient(LibraryGrid, { view: all, onchange: vi.fn() });

		expect(await screen.findByRole('progressbar', { name: 'Lantern Bay download' })).toHaveAttribute('aria-valuenow', '40');
		expect(screen.getByText('Failed', { selector: '.corner' })).toBeInTheDocument();
		expect(screen.getByRole('link', { name: /Harbor Watch/ })).toHaveAttribute('href', '/library/shows/1');
		expect(screen.getByText('2 missing')).toBeInTheDocument();
		expect(screen.getByText('2021 · 5/7 episodes')).toBeInTheDocument();
	});

	it('reports the filters picked, and applies those it is given', async () => {
		mockFetch(routes);
		const onchange = vi.fn();
		const { unmount } = renderWithClient(LibraryGrid, { view: all, onchange });
		await fireEvent.click(await screen.findByRole('button', { name: /^Failed/ }));
		expect(onchange).toHaveBeenLastCalledWith({ ...all, status: 'failed' });
		await fireEvent.input(screen.getByRole('searchbox', { name: 'Find in library' }), { target: { value: 'pier' } });
		expect(onchange).toHaveBeenLastCalledWith({ ...all, text: 'pier' });
		unmount();

		renderWithClient(LibraryGrid, { view: { ...all, status: 'failed' as const }, onchange });
		expect(await screen.findByRole('link', { name: /Copper Hollow/ })).toBeInTheDocument();
		expect(screen.queryByRole('link', { name: /Lantern Bay/ })).toBeNull();
		expect(screen.queryByRole('link', { name: /Old Pier/ })).toBeNull();
	});

	it('searches for everything missing among the titles shown', async () => {
		const fetch = mockFetch({
			...routes,
			'POST /api/v1/searches': () => Response.json({ grabbed: [], releases_considered: 1, indexer_failures: [] })
		});
		renderWithClient(LibraryGrid, { view: { ...all, status: 'missing' as const }, onchange: vi.fn() });

		// Two episodes and Tin Meadow; the failed movie has its own filter.
		await fireEvent.click(await screen.findByRole('button', { name: 'Get all 3' }));
		const bodies = () =>
			fetch.mock.calls.filter(([u]) => u === '/api/v1/searches').map(([, i]) => (JSON.parse(i?.body as string) as { target: unknown }).target);
		await waitFor(() =>
			expect(bodies()).toEqual([
				{ kind: 'series', tmdb_id: 800001 },
				{ kind: 'movie', tmdb_id: 900004 }
			])
		);
	});

	it('offers a wider search when nothing in the library matches', async () => {
		mockFetch(routes);
		renderWithClient(LibraryGrid, { view: { ...all, text: 'quartz' }, onchange: vi.fn() });
		expect(await screen.findByRole('link', { name: 'Search all movies' })).toHaveAttribute('href', '/movies?q=quartz');
		expect(screen.getByRole('link', { name: 'Search all shows' })).toHaveAttribute('href', '/shows?q=quartz');
	});

	it('points an empty library to the catalogue', async () => {
		mockFetch({
			'GET /api/v1/movies': () => Response.json([]),
			'GET /api/v1/series': () => Response.json([]),
			'GET /api/v1/queue': () => Response.json([])
		});
		renderWithClient(LibraryGrid, { view: all, onchange: vi.fn() });
		expect(await screen.findByRole('link', { name: 'Browse movies' })).toHaveAttribute('href', '/movies');
		expect(screen.getByRole('link', { name: 'Import existing files…' })).toHaveAttribute('href', '/library/import');
	});
});
