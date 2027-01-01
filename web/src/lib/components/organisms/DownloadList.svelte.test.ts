import { fireEvent, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { download, peer, progress } from '../../../test/fixtures';
import { mockFetch, renderWithClient } from '../../../test/helpers';
import type { Download } from '#lib/api/types.js';
import { countryName } from '#lib/utils/countries.js';
import DownloadList from './DownloadList.svelte';

afterEach(() => vi.unstubAllGlobals());

const queue = (rows: Download[]) => ({ 'GET /api/v1/queue': () => Response.json(rows) });
const library = {
	'GET /api/v1/movies': () => Response.json([{ id: 4, tmdb_id: 900004, title: 'Lantern Bay' }]),
	'GET /api/v1/series': () => Response.json([{ id: 3, tmdb_id: 800003, title: 'Harbor Watch', seasons: [] }])
};

describe('DownloadList', () => {
	it('asks to match the files of a download arrd can’t read', async () => {
		mockFetch({
			...library,
			...queue([download({ id: 9, series_id: 3, title: 'Harbor Watch', status: 'unmatched', error: '2 of 4 files need you.' })])
		});
		renderWithClient(DownloadList, { ondownload: vi.fn() });
		const attention = await screen.findByRole('region', { name: 'Needs attention' });
		expect(within(attention).getByText('2 of 4 files need you.')).toBeInTheDocument();
		expect(within(attention).getByRole('link', { name: 'Match files of Harbor Watch' })).toHaveAttribute('href', '/downloads/9/match');
		expect(screen.queryByRole('region', { name: 'History' })).not.toBeInTheDocument();
	});

	it('sorts downloads into active, failed and past', async () => {
		mockFetch({
			...library,
			...queue([
				download({
					series_id: 3,
					title: 'Harbor Watch',
					episodes: ['S01E01', 'S01E02'],
					progress: progress({ bytes_completed: 500, bytes_total: 1000 })
				}),
				download({ movie_id: 4, title: 'Lantern Bay', status: 'failed', error: 'no usable video' }),
				download({ movie_id: 5, title: 'Old Pier', status: 'imported' })
			])
		});
		renderWithClient(DownloadList, { ondownload: vi.fn() });

		const active = await screen.findByRole('region', { name: 'Active' });
		expect(within(active).getAllByRole('article')).toHaveLength(1);
		expect(within(active).getByRole('link', { name: 'Harbor Watch S01E01, S01E02' })).toHaveAttribute('href', '/library/shows/3');
		expect(within(active).getByRole('progressbar', { name: 'Download progress' })).toHaveAttribute('aria-valuenow', '50');

		const failed = screen.getByRole('region', { name: 'Needs attention' });
		expect(within(failed).getByRole('link', { name: 'Lantern Bay' })).toHaveAttribute('href', '/library/movies/4');
		expect(within(failed).getByText('no usable video')).toBeInTheDocument();

		const past = screen.getByRole('region', { name: 'History' });
		expect(within(past).getByRole('link', { name: 'Old Pier' })).toBeInTheDocument();
		expect(within(past).getAllByRole('listitem')).toHaveLength(1);
	});

	it('lists what is seeding apart from the history', async () => {
		const seeding = { uploaded_bytes: 500, seeded_seconds: 3600 };
		mockFetch(
			queue([
				download({ movie_id: 4, title: 'Lantern Bay', status: 'imported', seeding, progress: progress() }),
				download({ movie_id: 5, title: 'Old Pier', status: 'imported' })
			])
		);
		renderWithClient(DownloadList, { ondownload: vi.fn() });

		const region = await screen.findByRole('region', { name: 'Seeding' });
		expect(within(region).getAllByRole('article')).toHaveLength(1);
		expect(within(region).getByRole('link', { name: 'Lantern Bay' })).toHaveAttribute('href', '/library/movies/4');
		const past = screen.getByRole('region', { name: 'History' });
		expect(within(past).queryByText('Lantern Bay')).toBeNull();

		await fireEvent.click(within(region).getByRole('button', { name: 'Remove' }));
		const dialog = await screen.findByRole('dialog', { name: 'Remove download' });
		expect(within(dialog).getByText(/Stop seeding and forget/)).toBeInTheDocument();
	});

	it('says so when nothing is downloading', async () => {
		mockFetch(queue([]));
		renderWithClient(DownloadList, { ondownload: vi.fn() });
		expect(await screen.findByText(/Nothing is downloading/)).toBeInTheDocument();
		expect(screen.queryByRole('region', { name: 'Needs attention' })).toBeNull();
		expect(screen.queryByRole('region', { name: 'History' })).toBeNull();
	});

	it('shows nothing active on a title’s page without running downloads', async () => {
		const fetch = mockFetch(queue([download({ movie_id: 4, title: 'Lantern Bay', status: 'imported' })]));
		renderWithClient(DownloadList, { filter: { movieId: 4 }, ondownload: vi.fn() });
		expect(await screen.findByRole('region', { name: 'History' })).toBeInTheDocument();
		expect(fetch.mock.calls[0][0]).toBe('/api/v1/queue?movie_id=4');
		expect(screen.queryByRole('region', { name: 'Active' })).toBeNull();
		// The page is the title's own, so its name is no link.
		expect(screen.queryByRole('link', { name: 'Lantern Bay' })).toBeNull();
	});

	it('pauses one download, or all that are running', async () => {
		const posted = () => fetch.mock.calls.filter(([, i]) => i?.method === 'POST').map(([u]) => u);
		const fetch = mockFetch({
			...queue([
				download({ id: 7, movie_id: 4, title: 'Lantern Bay', progress: progress() }),
				download({ id: 8, movie_id: 5, title: 'Old Pier', paused: true, progress: progress() }),
				download({ id: 9, movie_id: 6, title: 'Copper Hollow', status: 'completed' })
			]),
			'POST /api/v1/queue/7/pause': () => new Response(null, { status: 204 })
		});
		renderWithClient(DownloadList, { ondownload: vi.fn() });

		const row = await screen.findByRole('article', { name: 'Lantern Bay' });
		await fireEvent.click(within(row).getByRole('button', { name: 'Pause' }));
		await waitFor(() => expect(posted()).toEqual(['/api/v1/queue/7/pause']));

		// Not the paused one, nor the one being imported.
		await fireEvent.click(screen.getByRole('button', { name: 'Pause all' }));
		await waitFor(() => expect(posted()).toEqual(['/api/v1/queue/7/pause', '/api/v1/queue/7/pause']));
	});

	it('resumes all once everything is paused', async () => {
		const fetch = mockFetch({
			...queue([download({ id: 7, movie_id: 4, paused: true }), download({ id: 8, movie_id: 5, paused: true })]),
			'POST /api/v1/queue/7/resume': () => new Response(null, { status: 204 }),
			'POST /api/v1/queue/8/resume': () => new Response(null, { status: 204 })
		});
		renderWithClient(DownloadList, { ondownload: vi.fn() });
		await fireEvent.click(await screen.findByRole('button', { name: 'Resume all' }));
		await waitFor(() => expect(fetch.mock.calls.filter(([, i]) => i?.method === 'POST')).toHaveLength(2));
	});

	it('replaces a failed episode with the next best release, or one the user picks', async () => {
		const fetch = mockFetch({
			...library,
			...queue([download({ series_id: 3, title: 'Harbor Watch', episodes: ['S01E02'], status: 'failed' })]),
			'POST /api/v1/searches': () => Response.json({ grabbed: [], releases_considered: 2, indexer_failures: [] })
		});
		const ondownload = vi.fn();
		renderWithClient(DownloadList, { ondownload });
		const target = { kind: 'episode', tmdb_id: 800003, season: 1, episode: 2 };

		await fireEvent.click(await screen.findByRole('button', { name: 'Get next best' }));
		await waitFor(() => expect(fetch.mock.calls.some(([u]) => u === '/api/v1/searches')).toBe(true));
		const call = fetch.mock.calls.find(([u]) => u === '/api/v1/searches')!;
		expect(JSON.parse(call[1]?.body as string)).toEqual({ target });

		await fireEvent.click(screen.getByRole('button', { name: 'Choose another…' }));
		expect(ondownload).toHaveBeenCalledWith({ title: 'Harbor Watch S01E02', target });
	});

	it('removes a download only once confirmed, keeping its data unless asked', async () => {
		const fetch = mockFetch({
			...queue([download({ id: 7, movie_id: 4, title: 'Lantern Bay' })]),
			'DELETE /api/v1/queue/7': () => new Response(null, { status: 204 })
		});
		const deleted = () => fetch.mock.calls.filter(([, i]) => i?.method === 'DELETE').map(([u]) => u);
		renderWithClient(DownloadList, { ondownload: vi.fn() });

		await fireEvent.click(await screen.findByRole('button', { name: 'Remove' }));
		expect(deleted()).toEqual([]);
		const dialog = await screen.findByRole('dialog', { name: 'Remove download' });
		expect(within(dialog).getByRole('checkbox', { name: 'Also delete the downloaded data' })).not.toBeChecked();
		await fireEvent.click(within(dialog).getByRole('button', { name: 'Remove' }));
		await waitFor(() => expect(deleted()).toHaveLength(1));
		expect(deleted()[0]).not.toContain('delete_data=true');
	});

	it('opens the peer list with addresses and countries', async () => {
		const running = download({
			id: 9,
			title: 'Lantern Bay',
			progress: progress({ countries: [{ country: 'DE', count: 1 }, { country: '', count: 1 }] })
		});
		mockFetch({
			...queue([running]),
			'GET /api/v1/queue/9/peers': () =>
				Response.json([
					peer({ ip: '198.51.100.7', port: 51413, country: 'DE', download_rate: 1024, progress: 0.5 }),
					peer({ ip: '2001:db8::5', port: 6881, country: '', client: '', source: 'dht' })
				])
		});
		renderWithClient(DownloadList, { ondownload: vi.fn() });

		await fireEvent.click(await screen.findByRole('button', { name: 'Show 2 peers' }));
		const dialog = await screen.findByRole('dialog', { name: 'Peers of Lantern Bay' });
		expect(await within(dialog).findByText('198.51.100.7:51413')).toBeInTheDocument();
		expect(within(dialog).getByText('[2001:db8::5]:6881')).toBeInTheDocument();
		expect(within(dialog).getByRole('img', { name: countryName('DE') })).toBeInTheDocument();
		expect(within(dialog).getByRole('img', { name: 'Unknown location' })).toBeInTheDocument();
		expect(within(dialog).getByText('DHT')).toBeInTheDocument();
		expect(within(dialog).getByText('50%')).toBeInTheDocument();
		expect(within(dialog).getByRole('link', { name: 'IP Geolocation by DB-IP' })).toHaveAttribute('href', 'https://db-ip.com');
	});

	it('lists two connections to one peer address', async () => {
		const running = download({ id: 9, progress: progress({ countries: [{ country: 'DE', count: 2 }] }) });
		const twice = peer({ ip: '198.51.100.7', port: 51413 });
		mockFetch({ ...queue([running]), 'GET /api/v1/queue/9/peers': () => Response.json([twice, twice]) });
		renderWithClient(DownloadList, { ondownload: vi.fn() });

		await fireEvent.click(await screen.findByRole('button', { name: 'Show 2 peers' }));
		expect(await screen.findAllByText('198.51.100.7:51413')).toHaveLength(2);
	});
});
