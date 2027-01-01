import { fireEvent, screen, waitFor } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { mockFetch, renderWithClient, testClient } from '../../../test/helpers';
import type { Role, TitleRequest } from '#lib/api/types.js';
import RequestList from './RequestList.svelte';

afterEach(() => vi.unstubAllGlobals());

const show: TitleRequest = {
	media_type: 'tv',
	tmdb_id: 800001,
	status: 'pending',
	title: 'Harbor Watch',
	year: 2019,
	created_at: '2026-11-01T00:00:00Z',
	requesters: ['ana', 'ben'],
	seasons: [
		{ season: 1, requesters: ['ana'] },
		{ season: 2, requesters: ['ana', 'ben'] }
	]
};

function signedIn(role: Role) {
	const client = testClient();
	const user = { id: 1, username: 'ana', role, auto_approve: false, created_at: '' };
	client.setQueryData(['session'], { setup_complete: true, authenticated: true, user });
	return client;
}

describe('RequestList', () => {
	it('lets an admin approve only the ticked seasons', async () => {
		const fetch = mockFetch({
			'GET /api/v1/requests': () => Response.json([show]),
			'POST /api/v1/requests/tv/800001/approve': () => new Response(null, { status: 204 })
		});
		renderWithClient(RequestList, {}, signedIn('admin'));

		expect(await screen.findByText('Requested by ana, ben')).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('checkbox', { name: 'Season 2' }));
		await fireEvent.click(screen.getByRole('button', { name: 'Approve Harbor Watch' }));
		await waitFor(() => expect(fetch.mock.calls.some(([u]) => u.endsWith('/approve'))).toBe(true));
		const call = fetch.mock.calls.find(([u]) => u.endsWith('/approve'))!;
		expect(JSON.parse(call[1]?.body as string)).toEqual({ seasons: [1] });
	});

	it('lets a requester only cancel', async () => {
		mockFetch({ 'GET /api/v1/requests': () => Response.json([show]) });
		renderWithClient(RequestList, {}, signedIn('requester'));

		expect(await screen.findByRole('button', { name: 'Cancel request for Harbor Watch' })).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: /Approve/ })).toBeNull();
		expect(screen.queryByRole('checkbox')).toBeNull();
	});
});
