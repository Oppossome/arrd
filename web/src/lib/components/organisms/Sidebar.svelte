<script lang="ts">
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';
	import { Icon, type IconName } from '#lib/components/atoms/index.js';
	import { activeDownloads, needsAttention, unmatchedDownloads } from '#lib/domain/downloads.js';
	import { DOWNLOADS, HOME, LIBRARY, REQUESTS } from '#lib/nav/links.js';
	import { useIsRequester } from '#lib/api/user.js';
	import { pendingCount } from '#lib/domain/requests.js';
	import { queries } from '#lib/api/query.js';
	import ConnectionStatus from './ConnectionStatus.svelte';
	import LogoutButton from './LogoutButton.svelte';

	const requester = useIsRequester();
	const links: { href: string; label: string; icon: IconName }[] = [
		{ href: '/movies', label: 'Movies', icon: 'film' },
		{ href: '/shows', label: 'Shows', icon: 'tv' },
		{ href: LIBRARY, label: 'Library', icon: 'folder' },
		{ href: REQUESTS, label: 'Requests', icon: 'bookmark' },
		...(requester ? [] : [{ href: DOWNLOADS, label: 'Downloads', icon: 'download' as const }]),
		{ href: '/settings', label: requester ? 'Account' : 'Settings', icon: 'settings' }
	];
	const requests = createQuery(() => ({ ...queries.requests(), enabled: !requester }));
	// Only admins are told what waits; a requester's pages fill the same cache.
	const waiting = $derived(requester ? 0 : pendingCount(requests.data ?? []));
	const queue = createQuery(() => ({ ...queries.queue(), enabled: !requester }));
	const active = $derived(activeDownloads(queue.data ?? []).length);
	const failed = $derived(needsAttention(queue.data ?? []).length);
	const unmatched = $derived(unmatchedDownloads(queue.data ?? []).length);
	const attention = $derived(failed + unmatched);
	const downloadsLabel = $derived(
		['Downloads', active > 0 && `${active} active`, failed > 0 && `${failed} failed`, unmatched > 0 && `${unmatched} to match`]
			.filter(Boolean)
			.join(', ')
	);
	/** What a link is read out as, where its badge says more than its label. */
	const spoken = $derived<Record<string, string | undefined>>({
		[DOWNLOADS]: downloadsLabel,
		[REQUESTS]: waiting > 0 ? `Requests, ${waiting} pending` : undefined
	});
	const current = (href: string) => page.url.pathname === href || page.url.pathname.startsWith(href + '/');
</script>

<div class="sidebar">
	<a class="brand" href={HOME}>arrd</a>
	<nav aria-label="Main">
		{#each links as link (link.href)}
			<a
				href={link.href}
				aria-current={current(link.href) ? 'page' : undefined}
				aria-label={spoken[link.href]}
			>
				<Icon name={link.icon} />
				<span>{link.label}</span>
				{#if link.href === REQUESTS && waiting > 0}
					<span class="counts" aria-hidden="true"><span class="count">{waiting}</span></span>
				{/if}
				{#if link.href === DOWNLOADS && active + attention > 0}
					<span class="counts" aria-hidden="true">
						{#if attention > 0}
							<span class="count attention" class:failed={failed > 0}><Icon name="alert" size={11} />{attention}</span>
						{/if}
						{#if active > 0}<span class="count">{active}</span>{/if}
					</span>
				{/if}
			</a>
		{/each}
	</nav>
	<div class="footer">
		{#if !requester}<ConnectionStatus />{/if}
		<div class="logout"><LogoutButton quiet /></div>
	</div>
</div>

<style>
	.sidebar {
		position: sticky;
		top: 0;
		display: flex;
		flex-direction: column;
		gap: var(--space-4);
		height: 100vh;
		padding: var(--space-5) var(--space-3);
		overflow-y: auto;
	}
	.brand {
		padding: 0 var(--space-3);
		color: var(--color-text);
		font-size: var(--text-xl);
		font-weight: var(--weight-bold);
		letter-spacing: -0.045em;
		text-decoration: none;
	}
	nav {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 2px;
	}
	nav a {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		padding: var(--space-2) var(--space-3);
		border-radius: var(--radius-md);
		color: var(--color-text-muted);
		font-size: var(--text-sm);
		text-decoration: none;
		transition:
			background var(--transition-fast),
			color var(--transition-fast);
	}
	nav a:hover {
		background: var(--color-surface);
		color: var(--color-text);
	}
	nav a[aria-current] {
		background: var(--color-surface-raised);
		color: var(--color-text);
		font-weight: var(--weight-bold);
	}
	.counts {
		display: flex;
		gap: var(--space-2);
		margin-left: auto;
	}
	.count {
		display: inline-flex;
		align-items: center;
		gap: 3px;
		color: var(--color-text-muted);
		font-size: var(--text-xs);
		font-weight: var(--weight-medium);
		font-variant-numeric: tabular-nums;
	}
	.count.attention {
		color: var(--color-warning);
	}
	.count.attention.failed {
		color: var(--color-danger);
	}
	.footer {
		display: grid;
		gap: var(--space-1);
		margin-top: auto;
		padding: 0 var(--space-3);
	}
	/* Lines the button's icon up with the rows above it. */
	.logout {
		margin: var(--space-1) calc(-1 * var(--space-4));
	}

	/* Phones and small tablets: a tab bar. Its settings page has Log out. */
	@media (max-width: 48rem) {
		.sidebar {
			position: static;
			height: auto;
			padding: 0 var(--space-1) env(safe-area-inset-bottom);
			overflow: visible;
		}
		.brand,
		.footer {
			display: none;
		}
		nav {
			grid-auto-flow: column;
			grid-auto-columns: minmax(0, 1fr);
			grid-template-columns: none;
			gap: 0;
		}
		nav a {
			position: relative;
			flex-direction: column;
			gap: 2px;
			padding: var(--space-2) 0;
			border-radius: 0;
			font-size: var(--text-2xs);
		}
		nav a:focus-visible {
			outline-offset: -2px;
		}
		nav a[aria-current] {
			background: linear-gradient(var(--color-text) 0 0) top center / 1.5rem 2px no-repeat;
		}
		.counts {
			position: absolute;
			top: var(--space-1);
			left: calc(50% + 0.5rem);
			margin: 0;
		}
		.count {
			padding: 0 5px;
			line-height: 1.5;
		}
		/* Six labels on the narrowest phones. */
		nav a span {
			letter-spacing: -0.02em;
		}
		/* Room for one badge: what needs attention first, else what's active. */
		.count > :global(svg),
		.count.attention + .count {
			display: none;
		}
		.count.attention {
			border-radius: var(--radius-pill);
			background: var(--color-warning);
			color: var(--color-bg);
		}
		.count.attention.failed {
			background: var(--color-danger);
			color: var(--color-bg);
		}
	}
	@media (max-width: 23rem) {
		nav a {
			font-size: 0.625rem;
		}
	}
</style>
