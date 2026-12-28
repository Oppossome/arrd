import { fireEvent, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { lookupMovie } from '../../../test/discover';
import { mockFetch, renderWithClient } from '../../../test/helpers';
import type { DiskImport } from '#lib/api/types.js';
import DiskImportPanel from './DiskImportPanel.svelte';

afterEach(() => vi.unstubAllGlobals());

const status = (over: Partial<DiskImport> = {}): DiskImport => ({
	state: 'idle',
	done: 0,
	total: 0,
	items: [],
	already_in_library: 0,
	imported: 0,
	problems: [],
	...over
});
const orchard = { tmdb_id: 900001, title: 'The Glass Orchard', year: 1999 };
const harbor = { tmdb_id: 800001, title: 'Harbor Watch', year: 2019 };
const ready = status({
	state: 'ready',
	already_in_library: 2,
	items: [
		{ id: 1, media_type: 'movie', path: '/m/The Glass Orchard (2019)', size: 5 * 1024 ** 3, quality: 'Bluray-1080p', match: orchard, doubt: 'The name says 2019, but this movie is from 1999.' },
		{ id: 2, media_type: 'movie', path: '/m/Lampions.mkv', size: 1024 ** 3, doubt: 'No movie has this name.' },
		{ id: 3, media_type: 'tv', path: '/t/Harbor Watch', size: 1024 ** 3, episodes: 3, match: harbor }
	]
});

/** A server that has scanned found, and finishes imports at once. */
function serve(found: DiskImport, start = found) {
	let now = start;
	const bodies: Record<string, unknown> = {};
	const fetch = mockFetch({
		'GET /api/v1/disk-import': () => Response.json(now),
		'POST /api/v1/disk-import/scan': (_u, init) => {
			bodies.scan = JSON.parse(init.body as string);
			now = found;
			return Response.json(now, { status: 202 });
		},
		'POST /api/v1/disk-import': (_u, init) => {
			bodies.import = JSON.parse(init.body as string);
			now = status({ state: 'done', imported: 2 });
			return Response.json(now, { status: 202 });
		},
		'GET /api/v1/movies/lookup': () => Response.json([lookupMovie(900002, 'Paper Lanterns')]),
		'GET /api/v1/rootfolders': () => Response.json([{ id: 7, media_type: 'movie', path: '/m', is_default: true }])
	});
	return { fetch, bodies };
}

describe('DiskImportPanel', () => {
	it('scans when opened, only the folder asked for', async () => {
		const { bodies } = serve({ ...ready, root_folder_id: 7 }, status());
		renderWithClient(DiskImportPanel, { folderId: 7 });
		expect(await screen.findByText(/Found 3 new titles in \/m\./)).toBeInTheDocument();
		expect(bodies.scan).toEqual({ root_folder_id: 7 });
	});

	it('imports what is certain or settled, and leaves out the rest', async () => {
		const { bodies } = serve(ready);
		renderWithClient(DiskImportPanel, {});
		const check = await screen.findByRole('region', { name: 'Check these' });
		expect(within(check).getByText('The name says 2019, but this movie is from 1999.')).toBeInTheDocument();
		expect(bodies.scan).toBeUndefined(); // the finished scan is still good

		await fireEvent.click(within(check).getByRole('button', { name: /^Yes/ }));
		expect(within(screen.getByRole('region', { name: 'Ready to import' })).getByText('The Glass Orchard (1999)')).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('checkbox', { name: /missing episodes/ }));
		await fireEvent.click(screen.getByRole('button', { name: 'Import 2 titles' }));

		expect(await screen.findByText('Imported 2 titles')).toBeInTheDocument();
		expect(bodies.import).toEqual({
			items: [
				{ id: 1, tmdb_id: 900001 },
				{ id: 3, tmdb_id: 800001 }
			],
			get_missing: true
		});
		expect(screen.getByText(/1 title was left out/)).toBeInTheDocument();
	});

	it('lets the user say what a file is', async () => {
		serve(ready);
		renderWithClient(DiskImportPanel, {});
		await fireEvent.click(await screen.findByRole('button', { name: 'Find the title for /m/Lampions.mkv' }));
		expect(screen.getByRole('searchbox', { name: 'Search movies' })).toHaveValue('Lampions');
		await fireEvent.click(await screen.findByRole('button', { name: 'Choose Paper Lanterns (2031)' }));
		await waitFor(() => expect(screen.queryByRole('region', { name: 'Not recognized' })).toBeNull());
		expect(screen.getByRole('button', { name: 'Import 2 titles' })).toBeEnabled();
	});

	it('says why a scan stopped', async () => {
		serve(status({ error: 'look up titles: TMDB is unreachable' }), status());
		renderWithClient(DiskImportPanel, {});
		expect(await screen.findByRole('alert')).toHaveTextContent('TMDB is unreachable');
		expect(screen.getByRole('button', { name: 'Scan again' })).toBeInTheDocument();
	});
});
