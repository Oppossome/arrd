<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { Heading } from '#lib/components/atoms/index.js';
	import { CastRow } from '#lib/components/molecules/index.js';
	import { profileURL } from '#lib/api/client.js';
	import { queries } from '#lib/api/query.js';
	import type { MediaKind } from '#lib/nav/links.js';

	interface Props {
		kind: MediaKind;
		/** The TMDB title whose cast to show... */
		tmdbId?: number;
		/** ...or a library title. */
		libraryId?: number;
	}
	let { kind, tmdbId, libraryId }: Props = $props();

	const isMovie = $derived(kind === 'movies');
	const inLibrary = $derived(libraryId !== undefined);
	const libMovie = createQuery(() => ({ ...queries.movie(libraryId ?? 0), enabled: isMovie && inLibrary }));
	const libSeries = createQuery(() => ({ ...queries.series(libraryId ?? 0), enabled: !isMovie && inLibrary }));
	const id = $derived(tmdbId ?? (isMovie ? libMovie : libSeries).data?.tmdb_id);
	const movie = createQuery(() => ({ ...queries.discoverMovie(id ?? 0), enabled: isMovie && !!id }));
	const show = createQuery(() => ({ ...queries.discoverShow(id ?? 0), enabled: !isMovie && !!id }));
	const cast = $derived((isMovie ? movie : show).data?.extras?.cast ?? []);
</script>

{#if cast.length > 0}
	<section aria-label="Cast">
		<Heading level={2}>Cast</Heading>
		<CastRow cast={cast.map((c) => ({ name: c.name, character: c.character, photoSrc: profileURL(c.profile_path) }))} />
	</section>
{/if}

<style>
	section {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: var(--space-4);
	}
</style>
