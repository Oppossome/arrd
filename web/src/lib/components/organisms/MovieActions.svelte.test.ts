import { fireEvent, screen, waitFor } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { download, progress } from '../../../test/fixtures';
import { mockFetch, renderWithClient } from '../../../test/helpers';
import type { Download } from '#lib/api/types.js';
import MovieActions from './MovieActions.svelte';

vi.mock('$app/navigation', () => ({ goto: vi.fn() }));

afterEach(() => vi.unstubAllGlobals());

function movie(overrides: Record<string, unknown>) {
	return {
		id: 3,
		tmdb_id: 900003,
		title: 'The Lantern Ferry',
		original_title: 'The Lantern Ferry',
		year: 2011,
		overview: 'A fictional river crossing.',
		root_folder_id: 1,
		added_at: '2026-01-01T00:00:00Z',
		...overrides
	};
}

/** The library movie, and TMDB's view of it (in collection, when given). */
function routes(m: ReturnType<typeof movie>, collection?: { id: number; name: string }, queue: Download[] = []) {
	return {
		'GET /api/v1/queue': () => Response.json(queue),
		'GET /api/v1/movies/3': () => Response.json(m),
		'GET /api/v1/discover/movies/900003': () =>
			Response.json({
				tmdb_id: 900003,
				title: m.title,
				original_title: m.original_title,
				year: m.year,
				overview: m.overview,
				library_id: 3,
				...(collection ? { collection } : {})
			})
	};
}

describe('MovieActions', () => {
	it('offers multi-movie packs of the movie’s collection', async () => {
		mockFetch(routes(movie({ monitored: true, status: 'missing' }), { id: 700003, name: 'Lantern Ferry Collection' }));
		const ondownload = vi.fn();
		renderWithClient(MovieActions, { id: 3, ondownload });

		await fireEvent.click(await screen.findByRole('button', { name: 'Get collection…' }));
		expect(ondownload).toHaveBeenCalledWith({
			title: 'Lantern Ferry Collection · Movie packs',
			target: { kind: 'collection', tmdb_id: 900003 }
		});
	});

	it('runs an automatic search for the movie by TMDB id', async () => {
		const fetch = mockFetch({
			...routes(movie({ monitored: true, status: 'missing' })),
			'POST /api/v1/searches': () => Response.json({ grabbed: [], releases_considered: 4, indexer_failures: [] })
		});
		renderWithClient(MovieActions, { id: 3, ondownload: vi.fn() });

		await fireEvent.click(await screen.findByRole('button', { name: 'Get best release' }));
		await waitFor(() => expect(fetch).toHaveBeenCalledWith('/api/v1/searches', expect.objectContaining({ method: 'POST' })));
		const call = fetch.mock.calls.find(([u]) => u === '/api/v1/searches')!;
		expect(JSON.parse((call[1] as RequestInit).body as string)).toEqual({ target: { kind: 'movie', tmdb_id: 900003 } });
	});

	it('offers no collection download for a standalone movie', async () => {
		const fetch = mockFetch(routes(movie({ monitored: true, status: 'missing' })));
		renderWithClient(MovieActions, { id: 3, ondownload: vi.fn() });

		expect(await screen.findByRole('button', { name: 'Choose release…' })).toBeInTheDocument();
		await waitFor(() => expect(fetch.mock.calls.some(([u]) => String(u).includes('/discover/movies/900003'))).toBe(true));
		expect(screen.queryByRole('button', { name: 'Get collection…' })).not.toBeInTheDocument();
	});

	it('says when a movie isn’t monitored and lets the user turn it on', async () => {
		mockFetch(routes(movie({ monitored: false, status: 'unmonitored' })));
		renderWithClient(MovieActions, { id: 3, ondownload: vi.fn() });

		expect(await screen.findByRole('button', { name: 'Monitor this movie', pressed: false })).toBeInTheDocument();
		expect(screen.getByText('Not monitored')).toBeInTheDocument();
		expect(screen.queryByText('Monitored')).not.toBeInTheDocument();
	});

	it('shows the status badge for a monitored movie', async () => {
		mockFetch(routes(movie({ monitored: true, status: 'missing' })));
		renderWithClient(MovieActions, { id: 3, ondownload: vi.fn() });

		expect(await screen.findByText('Missing')).toBeInTheDocument();
	});

	it('offers no automatic search for a movie that is not out yet', async () => {
		mockFetch(routes(movie({ monitored: true, status: 'upcoming', available_from: '2999-05-20' })));
		const ondownload = vi.fn();
		renderWithClient(MovieActions, { id: 3, ondownload });

		await fireEvent.click(await screen.findByRole('button', { name: 'Search anyway…' }));
		expect(ondownload).toHaveBeenCalled();
		expect(screen.getByText('Not out yet')).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Get best release' })).not.toBeInTheDocument();
	});

	it('links to the download while one is running instead of offering another search', async () => {
		const running = download({ movie_id: 3, progress: progress({ bytes_completed: 640 }) });
		mockFetch(routes(movie({ monitored: true, status: 'downloading' }), undefined, [running]));
		renderWithClient(MovieActions, { id: 3, ondownload: vi.fn() });

		expect(await screen.findByRole('link', { name: 'View download' })).toHaveAttribute('href', '/downloads');
		expect(screen.getByText('Downloading, 64%')).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Get best release' })).not.toBeInTheDocument();
	});

	it('offers to replace the file of a movie that has one', async () => {
		mockFetch(routes(movie({ monitored: true, status: 'downloaded', file_path: '/media/ferry.mkv' })));
		const ondownload = vi.fn();
		renderWithClient(MovieActions, { id: 3, ondownload });

		await fireEvent.click(await screen.findByRole('button', { name: 'Replace file…' }));
		expect(ondownload).toHaveBeenCalledWith({ title: 'The Lantern Ferry', target: { kind: 'movie', tmdb_id: 900003 } });
		expect(screen.getByText('In library')).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Get best release' })).not.toBeInTheDocument();
	});

	it('asks for confirmation from the delete icon button', async () => {
		mockFetch(routes(movie({ monitored: true, status: 'missing' })));
		renderWithClient(MovieActions, { id: 3, ondownload: vi.fn() });

		await fireEvent.click(await screen.findByRole('button', { name: 'Remove from library' }));
		expect(await screen.findByText('Remove The Lantern Ferry?')).toBeInTheDocument();
	});
});
