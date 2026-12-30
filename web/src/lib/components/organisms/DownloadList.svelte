<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { Button, Checkbox, Heading, Icon, Spinner, Text } from '#lib/components/atoms/index.js';
	import { ConfirmDialog, DownloadRow, ErrorMessage, FailedDownload, PastDownload, UnmatchedDownload } from '#lib/components/molecules/index.js';
	import { queries, useMutation, type QueueFilter } from '#lib/api/query.js';
	import {
		activeDownloads,
		downloadName,
		isActive,
		needsAttention,
		pastDownloads,
		retryTarget,
		seedingDownloads,
		unmatchedDownloads
	} from '#lib/domain/downloads.js';
	import type { ReleaseTarget, SourcesRequest } from '#lib/domain/releases.js';
	import { libraryHref } from '#lib/nav/links.js';
	import { toasts } from '#lib/stores/toast.svelte.js';
	import type { Download } from '#lib/api/types.js';
	import PeerPopover from './PeerPopover.svelte';

	interface Props {
		/** One title's downloads, for its own page: names are not links, and nothing shows while there are none. */
		filter?: QueueFilter;
		/** Show the sources to pick another release from. */
		ondownload: (request: SourcesRequest) => void;
	}
	let { filter, ondownload }: Props = $props();

	const queue = createQuery(() => queries.queue(filter));
	const failed = $derived(needsAttention(queue.data ?? []));
	const unmatched = $derived(unmatchedDownloads(queue.data ?? []));
	const active = $derived(activeDownloads(queue.data ?? []));
	const seeding = $derived(seedingDownloads(queue.data ?? []));
	const past = $derived(pastDownloads(queue.data ?? []));

	const href = (d: Download) => {
		if (filter) return undefined;
		return d.movie_id ? libraryHref('movies', d.movie_id) : d.series_id ? libraryHref('series', d.series_id) : undefined;
	};

	// Searches go by TMDB id, which the library knows.
	const movies = createQuery(() => ({ ...queries.movies(), enabled: failed.some((d) => d.movie_id) }));
	const series = createQuery(() => ({ ...queries.seriesList(), enabled: failed.some((d) => d.series_id) }));
	function targetOf(d: Download): ReleaseTarget | undefined {
		const title = d.movie_id ? movies.data?.find((m) => m.id === d.movie_id) : series.data?.find((s) => s.id === d.series_id);
		return title && retryTarget(d, title.tmdb_id);
	}

	const autoSearch = useMutation('autoSearch');
	let searching = $state<number | null>(null);
	function retry(d: Download, target: ReleaseTarget) {
		searching = d.id;
		autoSearch.mutate(target, {
			onSuccess: (r) =>
				r.grabbed.length > 0
					? toasts.push('success', `Downloading ${r.grabbed[0].release_title}`)
					: toasts.push('info', 'No other acceptable release found'),
			onSettled: () => (searching = null)
		});
	}

	const pause = useMutation('pauseDownload');
	const resume = useMutation('resumeDownload');
	const busy = (d: Download) =>
		(pause.isPending && pause.variables === d.id) || (resume.isPending && resume.variables === d.id);
	const pausable = $derived(active.filter((d) => d.status === 'downloading'));
	const running = $derived(pausable.filter((d) => !d.paused));
	function toggleAll() {
		if (running.length > 0) for (const d of running) pause.mutate(d.id);
		else for (const d of pausable) resume.mutate(d.id);
	}

	let peersOf = $state<Download | null>(null);
	const remove = useMutation('removeDownload');
	let removing = $state<Download | null>(null);
	let deleteData = $state(false);
	function askRemove(d: Download) {
		removing = d;
		deleteData = false;
	}
	function confirmRemove() {
		if (removing) remove.mutate({ id: removing.id, deleteData }, { onSuccess: () => (removing = null) });
	}
</script>

{#if queue.isError}
	<ErrorMessage error={queue.error} />
{:else if queue.isPending}
	{#if !filter}<Spinner label="Loading downloads" />{/if}
{:else}
	{#if unmatched.length + failed.length > 0}
		<section aria-label="Needs attention">
			{#if !filter}<Heading level={2}>Needs attention</Heading>{/if}
			{#each unmatched as d (d.id)}
				<UnmatchedDownload download={d} href={href(d)} onremove={() => askRemove(d)} />
			{/each}
			{#each failed as d (d.id)}
				{@const target = targetOf(d)}
				<FailedDownload
					download={d}
					href={href(d)}
					searching={searching === d.id}
					onretry={target && (() => retry(d, target))}
					onchoose={target && (() => ondownload({ title: downloadName(d), target }))}
					ondismiss={() => askRemove(d)}
				/>
			{/each}
		</section>
	{/if}

	{#if !filter || active.length > 0}
		<section aria-label="Active">
			<div class="head">
				<Heading level={2}>{filter ? 'Downloading' : 'Active'}</Heading>
				<Text size="sm" tone="muted" as="span">{active.length}</Text>
				{#if !filter && pausable.length > 0}
					<span class="end">
						<Button size="sm" onclick={toggleAll}>
							<Icon name={running.length > 0 ? 'pause' : 'play'} size={14} />{running.length > 0 ? 'Pause all' : 'Resume all'}
						</Button>
					</span>
				{/if}
			</div>
			<div>
				{#each active as d (d.id)}
					<DownloadRow
						download={d}
						href={href(d)}
						busy={busy(d)}
						onpause={() => pause.mutate(d.id)}
						onresume={() => resume.mutate(d.id)}
						onremove={() => askRemove(d)}
						onpeers={() => (peersOf = d)}
					/>
				{:else}
					<Text size="sm" tone="muted">Nothing is downloading. New downloads show up here.</Text>
				{/each}
			</div>
		</section>
	{/if}

	{#if seeding.length > 0}
		<section aria-label="Seeding">
			<div class="head">
				<Heading level={2}>Seeding</Heading>
				<Text size="sm" tone="muted" as="span">{seeding.length}</Text>
			</div>
			<div>
				{#each seeding as d (d.id)}
					<DownloadRow download={d} href={href(d)} onremove={() => askRemove(d)} onpeers={() => (peersOf = d)} />
				{/each}
			</div>
		</section>
	{/if}

	{#if past.length > 0}
		<section aria-label="History">
			<Heading level={2}>History</Heading>
			<ul>
				{#each past as d (d.id)}<PastDownload download={d} href={href(d)} onremove={() => askRemove(d)} />{/each}
			</ul>
		</section>
	{/if}
{/if}

<PeerPopover downloadId={peersOf?.id ?? null} title={peersOf ? downloadName(peersOf) : ''} onclose={() => (peersOf = null)} />

<ConfirmDialog
	open={removing !== null}
	title="Remove download"
	confirmLabel="Remove"
	danger
	busy={remove.isPending}
	onconfirm={confirmRemove}
	oncancel={() => (removing = null)}
>
	<Text size="sm">
		{removing?.seeding ? 'Stop seeding and forget' : removing && isActive(removing) ? 'Stop and forget' : 'Forget'} <strong>{removing?.release_title}</strong>? Files already in your library are
		kept.
	</Text>
	<Checkbox bind:checked={deleteData} label="Also delete the downloaded data" />
</ConfirmDialog>

<style>
	section {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: var(--space-4);
	}
	.head {
		display: flex;
		align-items: center;
		gap: var(--space-3);
	}
	.end {
		margin-left: auto;
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
</style>
