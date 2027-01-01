<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { Badge, Button, Checkbox, Icon, Text } from '#lib/components/atoms/index.js';
	import { ConfirmDialog, ErrorMessage } from '#lib/components/molecules/index.js';
	import { queries, useMutation } from '#lib/api/query.js';
	import { compareSeasons, requestStatus, seasonName, toggleSkipped } from '#lib/domain/requests.js';
	import { toasts } from '#lib/stores/toast.svelte.js';

	interface Props {
		kind: 'movies' | 'series';
		tmdbId: number;
	}
	let { kind, tmdbId }: Props = $props();

	const mediaType = $derived(kind === 'movies' ? 'movie' : 'tv');
	const movie = createQuery(() => ({ ...queries.discoverMovie(tmdbId), enabled: kind === 'movies' }));
	const show = createQuery(() => ({ ...queries.discoverShow(tmdbId), enabled: kind === 'series' }));
	const item = $derived(kind === 'movies' ? movie.data : show.data);
	const requests = createQuery(() => queries.requests());
	const own = $derived((requests.data ?? []).filter((r) => r.media_type === mediaType && r.tmdb_id === tmdbId));

	const libraryMovie = createQuery(() => ({
		...queries.movie(movie.data?.library_id ?? 0),
		enabled: kind === 'movies' && !!movie.data?.library_id
	}));
	const librarySeries = createQuery(() => ({
		...queries.series(show.data?.library_id ?? 0),
		enabled: kind === 'series' && !!show.data?.library_id
	}));

	/** The user's requests that were not declined. */
	const live = $derived(own.filter((r) => r.status !== 'declined'));

	/** Seasons not worth asking for: downloaded, or already asked for. */
	const taken = $derived(
		new Set([
			...(librarySeries.data?.seasons ?? []).filter((s) => s.downloaded >= s.episodes).map((s) => s.season),
			...live.flatMap((r) => r.seasons.map((s) => s.season))
		])
	);
	const seasons = $derived((show.data?.seasons ?? []).map((s) => s.season_number).toSorted(compareSeasons));
	const open = $derived(seasons.filter((n) => !taken.has(n)));

	const movieAsked = $derived(live.length > 0 || !!libraryMovie.data?.file_path);
	const canRequest = $derived(
		!requests.isPending && (kind === 'movies' ? !movieAsked : open.some((n) => n !== 0))
	);

	const create = useMutation('createRequest');
	const cancel = useMutation('cancelRequest');
	let choosing = $state(false);
	let skipped = $state<number[]>([]);
	// Specials are only asked for when ticked.
	let specials = $state(false);
	const picked = $derived(open.filter((n) => (n === 0 ? specials : !skipped.includes(n))));

	function request(wanted?: number[]) {
		create.mutate(
			{ media_type: mediaType, tmdb_id: tmdbId, seasons: wanted },
			{
				onSuccess: () => {
					choosing = false;
					toasts.push('success', `Requested ${item?.title}`);
				}
			}
		);
	}
</script>

{#if item}
	{#each own as r (r.status)}
		<Badge tone={requestStatus[r.status].tone}>
			{requestStatus[r.status].label}{r.seasons.length ? `: ${r.seasons.map((s) => seasonName(s.season)).join(', ')}` : ''}
		</Badge>
	{/each}
	{#if libraryMovie.data?.file_path && own.length === 0}<Badge tone="success">Available</Badge>{/if}
	{#if canRequest}
		<Button variant="primary" loading={create.isPending && !choosing} onclick={() => (kind === 'movies' ? request() : (choosing = true))}>
			<Icon name="plus" />{kind === 'movies' ? 'Request' : 'Request seasons…'}
		</Button>
	{/if}
	{#if own.some((r) => r.status === 'pending')}
		<Button variant="ghost" loading={cancel.isPending} onclick={() => cancel.mutate({ mediaType, tmdbId })}>Cancel request</Button>
	{/if}
	<ConfirmDialog
		open={choosing}
		title="Request {item.title}"
		confirmLabel="Request"
		busy={create.isPending}
		onconfirm={() => picked.length > 0 && request(picked)}
		oncancel={() => (choosing = false)}
	>
		<div class="seasons">
			{#each open as n (n)}
				<Checkbox
					label={seasonName(n)}
					checked={picked.includes(n)}
					onchange={(e) => {
						if (n === 0) specials = e.currentTarget.checked;
						else skipped = toggleSkipped(skipped, n, e.currentTarget.checked);
					}}
				/>
			{/each}
		</div>
		{#if picked.length === 0}<Text size="sm" tone="muted">Tick at least one season.</Text>{/if}
		{#if create.error}<ErrorMessage error={create.error} />{/if}
	</ConfirmDialog>
{/if}

<style>
	.seasons {
		display: grid;
		gap: var(--space-2);
		max-height: 50vh;
		overflow-y: auto;
	}
</style>
