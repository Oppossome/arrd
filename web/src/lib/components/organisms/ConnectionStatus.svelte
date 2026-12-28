<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { Icon } from '#lib/components/atoms/index.js';
	import { queries } from '#lib/api/query.js';
	import { formatRate } from '#lib/utils/format.js';

	const POLL_MS = 15_000;
	const vpn = createQuery(() => ({ ...queries.vpnSettings(false), refetchInterval: POLL_MS }));
	const throughput = createQuery(() => queries.throughput());
</script>

{#if vpn.data?.configured}
	{@const up = vpn.data.tunnel_up}
	<a class="vpn" class:down={!up} href="/settings?tab=vpn">
		<Icon name="shield" size={16} />{up ? 'VPN connected' : 'VPN disconnected'}
	</a>
{/if}
{#if throughput.data}
	<span class="rates" role="group" aria-label="Transfer rates">
		<span>↓ {formatRate(throughput.data.download_rate)}</span>
		<span>↑ {formatRate(throughput.data.upload_rate)}</span>
	</span>
{/if}

<style>
	.vpn {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
		min-height: var(--control-height);
		color: var(--color-text-muted);
		font-size: var(--text-sm);
		text-decoration: none;
	}
	.vpn:hover {
		color: var(--color-text);
	}
	.vpn > :global(svg) {
		color: var(--color-success);
	}
	.vpn.down,
	.vpn.down > :global(svg) {
		color: var(--color-danger);
	}
	.rates {
		display: flex;
		flex-wrap: wrap;
		gap: 0 var(--space-3);
		color: var(--color-text-muted);
		font-size: var(--text-xs);
		font-variant-numeric: tabular-nums;
	}
</style>
