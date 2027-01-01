import { fireEvent, screen, within } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { download, progress } from '../../../test/fixtures';
import { mockFetch, renderWithClient, testClient } from '../../../test/helpers';
import type { Episode, LookupSeries, SeasonDetails, Series } from '#lib/api/types.js';
import SeasonBrowser from './SeasonBrowser.svelte';

afterEach(() => vi.unstubAllGlobals());

const show = (over: Partial<LookupSeries> = {}): LookupSeries => ({
	tmdb_id: 800001,
	title: 'Harbor Watch',
	original_title: 'Harbor Watch',
	year: 2019,
	overview: 'A fictional coastal drama.',
	seasons: [
		{ season_number: 0, episode_count: 1 },
		{ season_number: 1, episode_count: 2, name: 'Season 1', air_date: '2019-09-01' },
		{ season_number: 2, episode_count: 1, name: 'Season 2', air_date: '2024-06-10' },
		{ season_number: 3, episode_count: 0 } // announced, no episodes yet
	],
	...over
});

const season = (n: number, titles: string[]): SeasonDetails => ({
	season_number: n,
	name: `Season ${n}`,
	overview: '',
	episodes: titles.map((title, i) => ({
		season: n,
		episode: i + 1,
		title,
		overview: `${title} synopsis.`,
		air_date: '2019-09-01',
		runtime: 47,
		still_path: `/still${n}${i + 1}.jpg`
	}))
});

describe('SeasonBrowser for a show not in the library', () => {
	it('tabs through seasons and asks for an episode or season download', async () => {
		mockFetch({
			'GET /api/v1/discover/series/800001': () => Response.json(show()),
			'GET /api/v1/discover/series/800001/seasons/2': () => Response.json(season(2, ['Return'])),
			'GET /api/v1/discover/series/800001/seasons/1': () => Response.json(season(1, ['Pilot', 'Low Tide']))
		});
		const ondownload = vi.fn();
		renderWithClient(SeasonBrowser, { tmdbId: 800001, ondownload });

		// Seasons in order, specials last, empty seasons left out; the latest is open.
		const tabs = await screen.findAllByRole('tab');
		expect(tabs.map((t) => t.textContent?.trim())).toEqual(['Season 1', 'Season 2', 'Specials']);
		expect(screen.getByRole('tab', { name: 'Season 2' })).toHaveAttribute('aria-selected', 'true');
		expect(await screen.findByText('Return')).toBeInTheDocument();

		await fireEvent.click(screen.getByRole('tab', { name: /^Season 1/ }));
		const lowTide = await screen.findByRole('article', { name: 'S01E02 Low Tide' });
		expect(within(lowTide).getByText('Low Tide synopsis.')).toBeInTheDocument();
		expect(within(lowTide).getByText('47m')).toBeInTheDocument();

		await fireEvent.click(within(lowTide).getByRole('button', { name: 'Choose a release for S01E02' }));
		expect(ondownload).toHaveBeenLastCalledWith({
			title: 'Harbor Watch · S01E02 Low Tide',
			target: { kind: 'episode', tmdb_id: 800001, season: 1, episode: 2 }
		});

		await fireEvent.click(screen.getByRole('button', { name: 'Choose season pack…' }));
		expect(ondownload).toHaveBeenLastCalledWith({
			title: 'Harbor Watch · Season 1',
			target: { kind: 'season', tmdb_id: 800001, season: 1 }
		});
		// Library controls only appear for library shows.
		expect(screen.queryByRole('button', { name: /^(Get|Monitor|Replace) / })).not.toBeInTheDocument();
	});
});

describe('SeasonBrowser for a library show', () => {
	it('merges library status into the episodes and downloads by TMDB id', async () => {
		const series = {
			id: 4,
			tmdb_id: 800001,
			title: 'Harbor Watch',
			seasons: [
				{ season: 1, episodes: 2, downloaded: 1, monitored: 2, aired: 2, complete: false },
				{ season: 2, episodes: 1, downloaded: 0, monitored: 1, aired: 1, complete: false }
			]
		} as unknown as Series;
		const episode = (n: number, over: Partial<Episode> = {}): Episode => ({
			id: 40 + n,
			series_id: 4,
			season: 1,
			episode: n,
			title: `Episode ${n}`,
			air_date: '2019-09-01',
			monitored: true,
			downloading: false,
			...over
		});
		mockFetch({
			'GET /api/v1/queue': () => Response.json([]),
			'GET /api/v1/series/4': () => Response.json(series),
			'GET /api/v1/series/4/episodes': () =>
				Response.json([episode(1, { file_path: '/tv/a.mkv', file_quality: 'WEBDL-1080p' }), episode(2)]),
			'GET /api/v1/discover/series/800001': () => Response.json(show({ library_id: 4 })),
			'GET /api/v1/discover/series/800001/seasons/2': () => Response.json(season(2, ['Return'])),
			'GET /api/v1/discover/series/800001/seasons/1': () => Response.json(season(1, ['Pilot', 'Low Tide']))
		});
		const ondownload = vi.fn();
		renderWithClient(SeasonBrowser, { seriesId: 4, ondownload });

		await fireEvent.click(await screen.findByRole('tab', { name: /^Season 1/ }));
		const pilot = await screen.findByRole('article', { name: 'S01E01 Pilot' });
		expect(within(pilot).getByText('WEBDL-1080p')).toBeInTheDocument();
		expect(within(screen.getByRole('article', { name: 'S01E02 Low Tide' })).getByText('Missing')).toBeInTheDocument();
		expect(within(screen.getByRole('tab', { name: /^Season 1/ })).getByText('1/2')).toBeInTheDocument();

		await fireEvent.click(within(pilot).getByRole('button', { name: 'Replace S01E01' }));
		expect(ondownload).toHaveBeenLastCalledWith({
			title: 'Harbor Watch · S01E01 Pilot',
			target: { kind: 'episode', tmdb_id: 800001, season: 1, episode: 1 }
		});
		await fireEvent.click(screen.getByRole('button', { name: 'Choose season pack…' }));
		expect(ondownload).toHaveBeenLastCalledWith({
			title: 'Harbor Watch · Season 1',
			target: { kind: 'season', tmdb_id: 800001, season: 1 }
		});
	});

	it('fits each episode’s action to its state and can hide the ones it has', async () => {
		const row = (n: number, over: Partial<Episode>): Episode => ({
			id: 40 + n,
			series_id: 4,
			season: 1,
			episode: n,
			title: '',
			air_date: '2019-09-01',
			monitored: true,
			downloading: false,
			...over
		});
		const details = season(1, ['Pilot', 'Low Tide', 'Undertow', 'Landfall']);
		details.episodes[3].air_date = '2999-01-02';
		const fetch = mockFetch({
			'GET /api/v1/series/4': () =>
				Response.json({
					id: 4,
					tmdb_id: 800001,
					title: 'Harbor Watch',
					seasons: [{ season: 1, episodes: 4, downloaded: 1, monitored: 4, aired: 3, complete: false }]
				}),
			'GET /api/v1/series/4/episodes': () =>
				Response.json([
					row(1, { file_path: '/tv/a.mkv', file_quality: 'WEBDL-1080p' }),
					row(2, { downloading: true }),
					row(3, {}),
					row(4, { air_date: '2999-01-02' })
				]),
			'GET /api/v1/queue': () =>
				Response.json([download({ series_id: 4, episodes: ['S01E02'], progress: progress({ bytes_completed: 300 }) })]),
			'GET /api/v1/discover/series/800001': () =>
				Response.json(show({ library_id: 4, seasons: [{ season_number: 1, episode_count: 4, name: 'Season 1' }] })),
			'GET /api/v1/discover/series/800001/seasons/1': () => Response.json(details),
			'POST /api/v1/searches': () => Response.json({ grabbed: [], releases_considered: 1, indexer_failures: [] })
		});
		renderWithClient(SeasonBrowser, { seriesId: 4, ondownload: vi.fn() });

		const lowTide = await screen.findByRole('article', { name: 'S01E02 Low Tide' });
		expect(await within(lowTide).findByRole('link', { name: /View download/ })).toHaveAttribute('href', '/downloads');
		expect(within(lowTide).getByRole('progressbar', { name: 'S01E02 progress' })).toHaveAttribute('aria-valuenow', '30');

		const landfall = screen.getByRole('article', { name: 'S01E04 Landfall' });
		expect(within(landfall).getByText(/^Airs /)).toBeInTheDocument();
		expect(within(landfall).queryByRole('button', { name: /Get|Choose/ })).toBeNull();

		// Only Undertow is out, wanted and not on its way.
		expect(screen.getByRole('button', { name: 'Get 1 missing' })).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('button', { name: 'Get S01E03' }));
		await vi.waitFor(() => expect(fetch.mock.calls.some(([u]) => u === '/api/v1/searches')).toBe(true));
		const call = fetch.mock.calls.find(([u]) => u === '/api/v1/searches')!;
		expect(JSON.parse(call[1]?.body as string)).toEqual({ target: { kind: 'episode', tmdb_id: 800001, season: 1, episode: 3 } });

		await fireEvent.click(screen.getByRole('button', { name: 'Hide what I have' }));
		expect(screen.queryByRole('article', { name: 'S01E01 Pilot' })).toBeNull();
		expect(screen.getAllByRole('article')).toHaveLength(3);
	});
});

describe('SeasonBrowser for a requester', () => {
	it('shows the episodes without any download controls', async () => {
		mockFetch({
			'GET /api/v1/discover/series/800001': () => Response.json(show()),
			'GET /api/v1/discover/series/800001/seasons/2': () => Response.json(season(2, ['Return']))
		});
		const client = testClient();
		const user = { id: 2, username: 'ana', role: 'requester', auto_approve: false, created_at: '' };
		client.setQueryData(['session'], { setup_complete: true, authenticated: true, user });
		renderWithClient(SeasonBrowser, { tmdbId: 800001, ondownload: vi.fn() }, client);

		expect(await screen.findByRole('article', { name: 'S02E01 Return' })).toBeInTheDocument();
		expect(screen.getByRole('heading', { name: 'Season 2' })).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: /season|Choose|Get|Replace/i })).toBeNull();
	});
});
