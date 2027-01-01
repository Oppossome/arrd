<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { useIsRequester } from '#lib/api/user.js';
	import { goto } from '$app/navigation';
	import { Badge, Button, Icon, IconButton, Text } from '#lib/components/atoms/index.js';
	import { ConfirmDialog, ErrorMessage, MonitorToggle } from '#lib/components/molecules/index.js';
	import { DOWNLOADS, LIBRARY, matchHref } from '#lib/nav/links.js';
	import { formatBytes, timeAgo } from '#lib/utils/format.js';
	import { queries, useMutation } from '#lib/api/query.js';
	import { itemDownloads, needsAttention, unmatchedDownloads } from '#lib/domain/downloads.js';
	import { episodeTotals, seriesItem } from '#lib/domain/library.js';
	import { toasts } from '#lib/stores/toast.svelte.js';
	import RequestActions from './RequestActions.svelte';
	import type { SourcesRequest } from '#lib/domain/releases.js';

	interface Props {
		id: number;
		/** Show the sources to download whole-series packs from. */
		ondownload?: (request: SourcesRequest) => void;
	}
	let { id, ondownload }: Props = $props();

	const series = createQuery(() => queries.series(id));
	const requester = useIsRequester();
	const queue = createQuery(() => ({ ...queries.queue({ seriesId: id }), enabled: !requester }));
	const download = $derived(itemDownloads(queue.data ?? []).series.get(id));
	const downloading = $derived(download?.kind === 'active' ? download.episodes : 0);
	const toMatch = $derived(unmatchedDownloads(queue.data ?? []).at(0));
	const failed = $derived(needsAttention(queue.data ?? []).length);
	const monitor = useMutation('setSeriesMonitored');
	const refresh = useMutation('refreshSeries');
	const search = useMutation('autoSearch');
	const del = useMutation('deleteSeries');
	let confirming = $state(false);

	function getMissing(tmdbId: number) {
		search.mutate({ kind: 'series', tmdb_id: tmdbId }, {
			onSuccess: (r) => {
				const n = r.grabbed.length;
				toasts.push(n > 0 ? 'success' : 'info', n > 0 ? `Started ${n} download${n === 1 ? '' : 's'}` : 'No acceptable release found');
			}
		});
	}
</script>

{#if series.isError}
	<ErrorMessage error={series.error} />
{:else if series.data && requester}
	<div class="actions"><RequestActions kind="series" tmdbId={series.data.tmdb_id} /></div>
{:else if series.data}
	{@const s = series.data}
	{@const total = episodeTotals(s)}
	{@const missing = seriesItem(s, download).missing}
	<div class="stack">
		<div class="status">
			<Text size="sm" as="span">{total.have} of {total.aired} episodes</Text>
			{#if s.size_on_disk > 0}<Text size="sm" tone="muted" as="span">{formatBytes(s.size_on_disk)}</Text>{/if}
			{#if downloading > 0}<Badge tone="info">{downloading} downloading</Badge>{/if}
			{#if missing > 0}<Badge tone="warning">{missing} missing</Badge>{/if}
			{#if toMatch}<Badge tone="warning">Needs matching</Badge>{/if}
			{#if failed > 0}<Badge tone="danger">{failed} failed</Badge>{/if}
			{#if !s.monitored}<Badge>Not monitored</Badge>{/if}
			{#if s.status}<Text size="sm" tone="muted" as="span">{s.status}</Text>{/if}
		</div>
		<div class="actions">
			{#if toMatch}<Button variant="primary" href={matchHref(toMatch.id)}>Match files…</Button>{/if}
			{#if missing > 0}
				<Button variant={toMatch ? 'secondary' : 'primary'} loading={search.isPending} onclick={() => getMissing(s.tmdb_id)}>
					<Icon name="download" />Get {missing} missing
				</Button>
			{:else if download?.kind === 'active'}
				<Button variant="primary" href={DOWNLOADS}>View downloads</Button>
			{/if}
			{#if ondownload}
				<Button onclick={() => ondownload({ title: `${s.title} · Whole series`, target: { kind: 'series', tmdb_id: s.tmdb_id } })}>
					Choose series pack…
				</Button>
			{/if}
			<MonitorToggle
				showLabel
				monitored={s.monitored}
				what="this series"
				disabled={monitor.isPending}
				onchange={(v) => monitor.mutate({ id, monitored: v })}
			/>
			<IconButton
				icon="refresh"
				label="Refresh metadata"
				title="Refresh metadata (last refreshed {timeAgo(s.last_refreshed_at ?? s.added_at)})"
				spinning={refresh.isPending}
				onclick={() => refresh.mutate(id)}
			/>
			<IconButton icon="trash" tone="danger" label="Remove from library" onclick={() => (confirming = true)} />
		</div>
	</div>
	<ConfirmDialog
		open={confirming}
		title="Remove {s.title}?"
		confirmLabel="Remove from library"
		danger
		busy={del.isPending}
		onconfirm={() => del.mutate(id, { onSuccess: () => void goto(LIBRARY) })}
		oncancel={() => (confirming = false)}
	>
		<Text size="sm">It’s removed from your library and arrd stops looking for it. Files on disk are not deleted.</Text>
	</ConfirmDialog>
{/if}

<style>
	.stack {
		display: grid;
		gap: var(--space-4);
	}
	.status,
	.actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-3);
	}
</style>
