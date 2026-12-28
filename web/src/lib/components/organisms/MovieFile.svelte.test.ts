import { screen } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { mockFetch, renderWithClient } from '../../../test/helpers';
import MovieFile from './MovieFile.svelte';

afterEach(() => vi.unstubAllGlobals());

const show = (over: Record<string, unknown>) => {
	mockFetch({ 'GET /api/v1/movies/3': () => Response.json({ id: 3, monitored: true, ...over }) });
	renderWithClient(MovieFile, { id: 3 });
};

describe('MovieFile', () => {
	it('shows the file’s quality, size and path', async () => {
		show({ file_path: '/media/ferry.mkv', file_quality: 'Bluray-1080p', file_size: 8 * 1024 ** 3 });
		expect(await screen.findByText('8.0 GiB')).toBeInTheDocument();
		expect(screen.getByText('/media/ferry.mkv')).toBeInTheDocument();
	});
	it('says when a movie comes out', async () => {
		show({ status: 'upcoming', available_from: '2999-05-20' });
		expect(await screen.findByText(/Digital release expected .*2999/)).toBeInTheDocument();
	});
});
