<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { useIsRequester } from '#lib/api/user.js';
	import { Badge, Button, Icon } from '#lib/components/atoms/index.js';
	import { libraryHref } from '#lib/nav/links.js';
	import { queries } from '#lib/api/query.js';
	import type { SourcesRequest } from '#lib/domain/releases.js';
	import AddTitleDialog from './AddTitleDialog.svelte';
	import RequestActions from './RequestActions.svelte';

	interface Props {
		kind: 'movies' | 'series';
		tmdbId: number;
		/** Show the sources to download from: the movie, or whole-series packs of a series. */
		ondownload?: (request: SourcesRequest) => void;
	}
	let { kind, tmdbId, ondownload }: Props = $props();

	const movie = createQuery(() => ({ ...queries.discoverMovie(tmdbId), enabled: kind === 'movies' }));
	const show = createQuery(() => ({ ...queries.discoverShow(tmdbId), enabled: kind === 'series' }));
	const item = $derived(kind === 'movies' ? movie.data : show.data);
	const inLibrary = $derived(item?.library_id ? libraryHref(kind, item.library_id) : undefined);
	const collection = $derived(kind === 'movies' ? movie.data?.collection : undefined);
	let adding = $state(false);
	const requester = useIsRequester();
</script>

{#if requester}
	<RequestActions {kind} {tmdbId} />
{:else if item}
	{#if inLibrary}
		<Badge tone="success">In library</Badge>
		<Button variant="primary" href={inLibrary}>Open in library</Button>
	{:else}
		<Button variant="primary" onclick={() => (adding = true)}><Icon name="plus" />Add to library</Button>
	{/if}
	{#if ondownload && kind === 'movies'}
		<Button onclick={() => ondownload({ title: item.title, target: { kind: 'movie', tmdb_id: tmdbId } })}>Choose release…</Button>
	{:else if ondownload}
		<Button onclick={() => ondownload({ title: `${item.title} · Whole series`, target: { kind: 'series', tmdb_id: tmdbId } })}>
			Choose series pack…
		</Button>
	{/if}
	{#if ondownload && collection}
		<Button
			onclick={() => ondownload({ title: `${collection.name} · Movie packs`, target: { kind: 'collection', tmdb_id: tmdbId } })}
		>
			Get collection…
		</Button>
	{/if}
	<AddTitleDialog {kind} {tmdbId} title={item.title} availableFrom={movie.data?.available_from} open={adding && !inLibrary} onclose={() => (adding = false)} />
{/if}
