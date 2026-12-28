import { fireEvent, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { download } from '../../../test/fixtures';
import { mockFetch, renderWithClient } from '../../../test/helpers';
import type { Download, DownloadFile } from '#lib/api/types.js';
import MatchFilesPanel from './MatchFilesPanel.svelte';

beforeEach(() => vi.stubGlobal('scrollTo', vi.fn()));
afterEach(() => vi.unstubAllGlobals());

const episodes = ['Pilot', 'Low Tide', 'Fog Bank', 'Return'].map((title, i) => ({
	id: i + 1,
	season: i < 3 ? 1 : 2,
	episode: i < 3 ? i + 1 : 1,
	title,
	monitored: true,
	downloading: false,
	...(i === 2 ? { file_path: '/tv/3.mkv' } : {})
}));
const file = (over: Partial<DownloadFile>): DownloadFile => ({ path: 'batch/x.mkv', size: 1, episode_ids: [], reason: '', left_out: false, ...over });
const numbered = (n: number, over: Partial<DownloadFile> = {}) => file({ path: `batch/Harbor Watch ${n}.mkv`, number: n, ...over });

function show(files: DownloadFile[], row: Partial<Download> = {}) {
	let status: Download['status'] = 'unmatched';
	const fetch = mockFetch({
		'GET /api/v1/queue': () => Response.json([download({ id: 5, series_id: 3, title: 'Harbor Watch', ...row, status })]),
		'GET /api/v1/queue/5/files': () => Response.json({ replaces_files: true, files }),
		'GET /api/v1/series/3/episodes': () => Response.json(episodes),
		'POST /api/v1/queue/5/import': () => {
			status = 'imported';
			return new Response(null, { status: 204 });
		}
	});
	renderWithClient(MatchFilesPanel, { downloadId: 5 });
	return fetch;
}
const choose = (name: string, value: string) => fireEvent.change(screen.getByRole('combobox', { name }), { target: { value } });

describe('MatchFilesPanel', () => {
	it('shows what needs checking, and folds the rest away', async () => {
		show([
			numbered(1, { episode_ids: [1], matched_by: 'title', reason: 'Number and episode name agree' }),
			file({ path: 'batch/Extras/NCOP.mkv', left_out: true, reason: 'Looks like an opening' }),
			numbered(2, { suggested_episode_id: 2, reason: 'Its number fits another' })
		]);
		const check = await screen.findByRole('region', { name: 'To check' });
		expect(within(check).getAllByRole('listitem')).toHaveLength(1);
		expect(within(check).getByText('Its number fits another')).toBeInTheDocument();
		expect(screen.getByText('Extras/NCOP.mkv').closest('details')).not.toHaveAttribute('open');
		expect(screen.getByRole('button', { name: 'Import 1 episode' })).toBeEnabled();
		expect(screen.getByText(/1 file not matched yet, so it won’t be imported/)).toBeInTheDocument();

		await fireEvent.click(within(check).getByRole('button', { name: 'Use S01E02 for Harbor Watch 2.mkv' }));
		expect(screen.getByText('Nothing left to check')).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Import 2 episodes' })).toHaveFocus();
	});

	it('lets the other files follow a pick, undoes it, and imports', async () => {
		const fetch = show([numbered(1), numbered(2), numbered(3), numbered(4), numbered(5)]);
		await screen.findByText(/the rest follow by the numbers/);
		await choose('Harbor Watch 1.mkv', '1');
		expect(screen.getByRole('status')).toHaveTextContent('Set one file to S01E01, and 3 others followed');
		expect(screen.getByRole('combobox', { name: 'Harbor Watch 4.mkv' })).toHaveValue('4');
		expect(screen.getByText('Replaces the file you have')).toBeInTheDocument();
		expect(screen.getByRole('combobox', { name: 'Harbor Watch 5.mkv' })).toHaveFocus();

		await fireEvent.click(screen.getByRole('button', { name: 'Undo your last pick' }));
		expect(screen.getByRole('combobox', { name: 'Harbor Watch 1.mkv' })).toHaveValue('');
		expect(screen.getByRole('button', { name: 'Nothing to import yet' })).toBeDisabled();

		await choose('Harbor Watch 1.mkv', '1');
		await choose('Harbor Watch 3.mkv', 'none');
		await fireEvent.click(screen.getByRole('button', { name: 'Import 3 episodes' }));
		expect(await screen.findByText('Imported 3 episodes of Harbor Watch')).toBeInTheDocument();
		expect(screen.getByText('2 files were left in the downloads folder.')).toBeInTheDocument();
		expect(screen.getByRole('link', { name: 'Go to show' })).toHaveAttribute('href', '/library/shows/3');
		const sent = fetch.mock.calls.find(([url]) => url === '/api/v1/queue/5/import');
		expect(JSON.parse(sent?.[1]?.body as string)).toEqual({
			files: [1, 2, 4].map((n) => ({ path: `batch/Harbor Watch ${n}.mkv`, episode_ids: [n] }))
		});
	});

	it('refuses two files for one episode', async () => {
		show([numbered(1, { episode_ids: [1], matched_by: 'number' }), file({ path: 'batch/b.mkv' })]);
		await screen.findByRole('region', { name: 'To check' });
		await choose('b.mkv', '1');
		expect(screen.getAllByText('Another file is also S01E01')).toHaveLength(2);
		expect(screen.getByRole('button', { name: 'Import 2 episodes' })).toBeDisabled();
	});

	it('keeps the picks when the import fails', async () => {
		show([numbered(1, { episode_ids: [1], matched_by: 'number' })]);
		await screen.findByText('Nothing left to check');
		mockFetch({ 'POST /api/v1/queue/5/import': () => Response.json({ error: 'the disk is full' }, { status: 500 }) });
		await fireEvent.click(screen.getByRole('button', { name: 'Import 1 episode' }));
		expect(await screen.findByText(/the disk is full/)).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Import 1 episode' })).toBeEnabled();
	});

	it('says so when there is nothing to match', async () => {
		mockFetch({ 'GET /api/v1/queue': () => Response.json([download({ id: 5, status: 'imported' })]) });
		renderWithClient(MatchFilesPanel, { downloadId: 5 });
		await waitFor(() => expect(screen.getByText(/Nothing to match here/)).toBeInTheDocument());
	});
});
