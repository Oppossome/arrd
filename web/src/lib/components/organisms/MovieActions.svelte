<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { useIsRequester } from '#lib/api/user.js';
	import { goto } from '$app/navigation';
	import { Badge, Button, Icon, IconButton, Text } from '#lib/components/atoms/index.js';
	import { ConfirmDialog, ErrorMessage, MonitorToggle } from '#lib/components/molecules/index.js';
	import { DOWNLOADS, LIBRARY } from '#lib/nav/links.js';
	import { queries, useMutation } from '#lib/api/query.js';
	import { activeDownloads, activity, downloadPercent, needsAttention } from '#lib/domain/downloads.js';
	import { notOutYet } from '#lib/domain/library.js';
	import type { SourcesRequest } from '#lib/domain/releases.js';
	import { toasts } from '#lib/stores/toast.svelte.js';
	import RequestActions from './RequestActions.svelte';

	interface Props {
		id: number;
		/** Show the sources to download from. */
		ondownload: (request: SourcesRequest) => void;
	}
	let { id, ondownload }: Props = $props();

	const movie = createQuery(() => queries.movie(id));
	const requester = useIsRequester();
	const queue = createQuery(() => ({ ...queries.queue({ movieId: id }), enabled: !requester }));
	const active = $derived(activeDownloads(queue.data ?? [])[0]);
	const failed = $derived(needsAttention(queue.data ?? []).length > 0);
	// TMDB's view of the movie says which collection, if any, it belongs to.
	const tmdbMovie = createQuery(() => ({ ...queries.discoverMovie(movie.data?.tmdb_id ?? 0), enabled: !!movie.data }));
	const collection = $derived(tmdbMovie.data?.collection);
	const monitor = useMutation('setMovieMonitored');
	const search = useMutation('autoSearch');
	const del = useMutation('deleteMovie');
	let confirming = $state(false);

	function autoSearch(tmdbId: number) {
		search.mutate({ kind: 'movie', tmdb_id: tmdbId }, {
			onSuccess: (r) =>
				r.grabbed.length > 0
					? toasts.push('success', `Downloading ${r.grabbed[0].release_title}`)
					: toasts.push('info', `No acceptable release among ${r.releases_considered} results`)
		});
	}
</script>

{#if movie.isError}
	<ErrorMessage error={movie.error} />
{:else if movie.data && requester}
	<div class="actions"><RequestActions kind="movies" tmdbId={movie.data.tmdb_id} /></div>
{:else if movie.data}
	{@const m = movie.data}
	<div class="stack">
		<div class="status">
			{#if m.file_path}<Badge tone="success">In library</Badge>{/if}
			{#if active}
				<Badge tone="info">{m.file_path ? 'Replacing' : 'Downloading'}, {Math.floor(downloadPercent(active))}%</Badge>
				<Text size="sm" tone="muted" as="span">{activity(active)}</Text>
			{:else if failed}
				<Badge tone="danger">Failed</Badge>
			{:else if m.status === 'missing'}
				<Badge tone="warning">Missing</Badge>
			{:else if m.status === 'unmonitored'}
				<Badge>Not monitored</Badge>
			{/if}
			{#if notOutYet(m)}<Badge>Not out yet</Badge>{/if}
		</div>
		<div class="actions">
			{#if active}
				<Button variant="primary" href={DOWNLOADS}>View download</Button>
			{:else if !m.file_path && !failed && !notOutYet(m)}
				<Button variant="primary" loading={search.isPending} onclick={() => autoSearch(m.tmdb_id)}>
					<Icon name="download" />Get best release
				</Button>
			{/if}
			<Button onclick={() => ondownload({ title: m.title, target: { kind: 'movie', tmdb_id: m.tmdb_id } })}>
				{m.file_path ? 'Replace file…' : notOutYet(m) ? 'Search anyway…' : 'Choose release…'}
			</Button>
			{#if collection}
				<Button
					onclick={() =>
						ondownload({ title: `${collection.name} · Movie packs`, target: { kind: 'collection', tmdb_id: m.tmdb_id } })}
				>
					Get collection…
				</Button>
			{/if}
			<MonitorToggle
				showLabel
				monitored={m.monitored}
				what="this movie"
				disabled={monitor.isPending}
				onchange={(v) => monitor.mutate({ id, monitored: v })}
			/>
			<IconButton icon="trash" tone="danger" label="Remove from library" onclick={() => (confirming = true)} />
		</div>
	</div>
	<ConfirmDialog
		open={confirming}
		title="Remove {m.title}?"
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
	.status:empty {
		display: none;
	}
</style>
