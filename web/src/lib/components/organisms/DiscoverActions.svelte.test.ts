import { fireEvent, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { mockFetch, renderWithClient } from '../../../test/helpers';
import DiscoverActions from './DiscoverActions.svelte';

afterEach(() => vi.unstubAllGlobals());

describe('DiscoverActions for a movie not in the library', () => {
	it('offers its sources and adds it to the library as monitored', async () => {
		let inLibrary = false;
		const fetch = mockFetch({
			'GET /api/v1/discover/movies/900001': () =>
				Response.json({
					tmdb_id: 900001,
					title: 'The Glass Orchard',
					original_title: 'The Glass Orchard',
					year: 1999,
					overview: 'A fictional orchard mystery.',
					...(inLibrary ? { library_id: 7 } : {})
				}),
			'GET /api/v1/rootfolders': () =>
				Response.json([
					{ id: 1, media_type: 'movie', path: '/media/old', is_default: false },
					{ id: 2, media_type: 'movie', path: '/media/films', is_default: true }
				]),
			'POST /api/v1/movies': () => {
				inLibrary = true;
				return Response.json({ id: 7 }, { status: 201 });
			}
		});
		const ondownload = vi.fn();
		renderWithClient(DiscoverActions, { kind: 'movies' as const, tmdbId: 900001, ondownload });

		await fireEvent.click(await screen.findByRole('button', { name: 'Choose release…' }));
		expect(ondownload).toHaveBeenCalledWith({
			title: 'The Glass Orchard',
			target: { kind: 'movie', tmdb_id: 900001 }
		});

		await fireEvent.click(screen.getByRole('button', { name: 'Add to library' }));
		const dialog = await screen.findByRole('dialog', { name: 'Add The Glass Orchard' });
		// The default folder is preselected.
		const folder = await within(dialog).findByRole('combobox', { name: 'Folder' });
		expect(within(folder).getByRole('option', { name: '/media/films', selected: true })).toBeInTheDocument();
		await fireEvent.click(within(dialog).getByRole('button', { name: 'Add to library' }));
		const post = await waitFor(() => {
			const call = fetch.mock.calls.find(([, i]) => i?.method === 'POST');
			expect(call).toBeDefined();
			return call;
		});
		expect(JSON.parse(post?.[1]?.body as string)).toEqual({
			tmdb_id: 900001,
			monitored: true,
			search: true,
			root_folder_id: 2
		});

		// The page refreshes and links to the library copy instead.
		expect(await screen.findByRole('link', { name: 'Open in library' })).toHaveAttribute('href', '/library/movies/7');
		expect(screen.queryByRole('button', { name: 'Add to library' })).not.toBeInTheDocument();
	});
});

describe('DiscoverActions for a series in the library', () => {
	it('links to the library copy and offers whole-series packs', async () => {
		mockFetch({
			'GET /api/v1/discover/series/800001': () =>
				Response.json({
					tmdb_id: 800001,
					title: 'Harbor Watch',
					original_title: 'Harbor Watch',
					year: 2019,
					overview: 'A fictional coastal drama.',
					library_id: 4
				})
		});
		const ondownload = vi.fn();
		renderWithClient(DiscoverActions, { kind: 'series' as const, tmdbId: 800001, ondownload });

		expect(await screen.findByRole('link', { name: 'Open in library' })).toHaveAttribute('href', '/library/shows/4');
		expect(screen.queryByRole('button', { name: 'Choose release…' })).not.toBeInTheDocument();

		await fireEvent.click(screen.getByRole('button', { name: 'Choose series pack…' }));
		expect(ondownload).toHaveBeenCalledWith({
			title: 'Harbor Watch · Whole series',
			target: { kind: 'series', tmdb_id: 800001 }
		});
	});
});

describe('DiscoverActions for a series not in the library', () => {
	it('adds it with only new episodes, without searching, when asked to', async () => {
		const fetch = mockFetch({
			'GET /api/v1/discover/series/800001': () =>
				Response.json({ tmdb_id: 800001, title: 'Harbor Watch', original_title: 'Harbor Watch', year: 2019, overview: '' }),
			'GET /api/v1/rootfolders': () => Response.json([{ id: 5, media_type: 'tv', path: '/media/shows', is_default: true }]),
			'POST /api/v1/series': () => Response.json({ id: 4 }, { status: 201 })
		});
		renderWithClient(DiscoverActions, { kind: 'series' as const, tmdbId: 800001 });

		await fireEvent.click(await screen.findByRole('button', { name: 'Add to library' }));
		const dialog = await screen.findByRole('dialog', { name: 'Add Harbor Watch' });
		await fireEvent.change(within(dialog).getByRole('combobox', { name: 'Episodes to get' }), { target: { value: 'future' } });
		await fireEvent.click(within(dialog).getByRole('checkbox', { name: 'Search for it now' }));
		await fireEvent.click(within(dialog).getByRole('button', { name: 'Add to library' }));

		await waitFor(() => expect(fetch.mock.calls.some(([, i]) => i?.method === 'POST')).toBe(true));
		const call = fetch.mock.calls.find(([, i]) => i?.method === 'POST')!;
		expect(JSON.parse(call[1]?.body as string)).toEqual({ tmdb_id: 800001, monitor: 'future', search: false, root_folder_id: 5 });
	});
});

describe('DiscoverActions for a movie in a collection', () => {
	it('offers multi-movie packs of the collection beside the movie itself', async () => {
		mockFetch({
			'GET /api/v1/discover/movies/900011': () =>
				Response.json({
					tmdb_id: 900011,
					title: 'Skyfarer',
					original_title: 'Skyfarer',
					year: 2011,
					overview: 'A fictional sky voyage.',
					collection: { id: 700001, name: 'Skyfarer Collection' }
				})
		});
		const ondownload = vi.fn();
		renderWithClient(DiscoverActions, { kind: 'movies' as const, tmdbId: 900011, ondownload });

		await fireEvent.click(await screen.findByRole('button', { name: 'Get collection…' }));
		expect(ondownload).toHaveBeenCalledWith({
			title: 'Skyfarer Collection · Movie packs',
			target: { kind: 'collection', tmdb_id: 900011 }
		});
		expect(screen.getByRole('button', { name: 'Choose release…' })).toBeInTheDocument();
	});
});
