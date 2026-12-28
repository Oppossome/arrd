import { fireEvent, screen, waitFor } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { download } from '../../../test/fixtures';
import { mockFetch, renderWithClient } from '../../../test/helpers';
import type { Download } from '#lib/api/types.js';
import SeriesActions from './SeriesActions.svelte';

vi.mock('$app/navigation', () => ({ goto: vi.fn() }));
afterEach(() => vi.unstubAllGlobals());

const routes = (downloaded: number, queue: Download[] = []) => ({
	'GET /api/v1/series/4': () =>
		Response.json({
			id: 4,
			tmdb_id: 800001,
			title: 'Harbor Watch',
			year: 2019,
			monitored: true,
			added_at: '2026-11-01T00:00:00Z',
			seasons: [{ season: 1, episodes: 8, downloaded, monitored: 8, aired: 8, missing: 8 - downloaded, upcoming: 0, complete: downloaded === 8 }]
		}),
	'GET /api/v1/queue': () => Response.json(queue)
});

describe('SeriesActions', () => {
	it('gets the missing episodes and offers whole-series packs', async () => {
		const fetch = mockFetch({
			...routes(5, [download({ series_id: 4, episodes: ['S01E06'] })]),
			'POST /api/v1/searches': () => Response.json({ grabbed: [], releases_considered: 4, indexer_failures: [] })
		});
		const ondownload = vi.fn();
		renderWithClient(SeriesActions, { id: 4, ondownload });

		expect(await screen.findByText('5 of 8 episodes')).toBeInTheDocument();
		// The episode on its way isn't missing.
		await fireEvent.click(await screen.findByRole('button', { name: 'Get 2 missing' }));
		expect(screen.getByText('1 downloading')).toBeInTheDocument();
		await waitFor(() => expect(fetch.mock.calls.some(([u]) => u === '/api/v1/searches')).toBe(true));
		const call = fetch.mock.calls.find(([u]) => u === '/api/v1/searches')!;
		expect(JSON.parse(call[1]?.body as string)).toEqual({ target: { kind: 'series', tmdb_id: 800001 } });

		await fireEvent.click(screen.getByRole('button', { name: 'Choose series pack…' }));
		expect(ondownload).toHaveBeenCalledWith({ title: 'Harbor Watch · Whole series', target: { kind: 'series', tmdb_id: 800001 } });
	});

	it('has nothing to get for a complete series, and asks before removing it', async () => {
		mockFetch(routes(8));
		renderWithClient(SeriesActions, { id: 4 });
		expect(await screen.findByText('8 of 8 episodes')).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: /missing/ })).toBeNull();
		await fireEvent.click(screen.getByRole('button', { name: 'Remove from library' }));
		expect(await screen.findByText('Remove Harbor Watch?')).toBeInTheDocument();
	});
});
