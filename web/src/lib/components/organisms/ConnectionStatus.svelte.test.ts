import { screen } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { throughput } from '../../../test/fixtures';
import { mockFetch, renderWithClient } from '../../../test/helpers';
import ConnectionStatus from './ConnectionStatus.svelte';

afterEach(() => vi.unstubAllGlobals());

const routes = (vpn: object, rates = throughput()) => ({
	'GET /api/v1/settings/vpn': () => Response.json(vpn),
	'GET /api/v1/queue/throughput': () => Response.json(rates)
});

describe('ConnectionStatus', () => {
	it('shows the tunnel and the current rates', async () => {
		mockFetch(routes({ configured: true, tunnel_up: true }, throughput({ active: 1, download_rate: 3 * 1024 * 1024, upload_rate: 512 })));
		renderWithClient(ConnectionStatus, {});
		expect(await screen.findByRole('link', { name: 'VPN connected' })).toHaveAttribute('href', '/settings?tab=vpn');
		expect(await screen.findByText('↓ 3.0 MiB/s')).toBeInTheDocument();
		expect(screen.getByText('↑ 512 B/s')).toBeInTheDocument();
	});

	it('says when the tunnel is down', async () => {
		mockFetch(routes({ configured: true, tunnel_up: false }));
		renderWithClient(ConnectionStatus, {});
		expect(await screen.findByRole('link', { name: 'VPN disconnected' })).toBeInTheDocument();
	});

	it('leaves the VPN out when none is set up', async () => {
		mockFetch(routes({ configured: false, tunnel_up: false }));
		renderWithClient(ConnectionStatus, {});
		expect(await screen.findByRole('group', { name: 'Transfer rates' })).toBeInTheDocument();
		expect(screen.queryByRole('link')).toBeNull();
	});
});
