<script lang="ts">
	import { untrack } from 'svelte';
	import { createQuery } from '@tanstack/svelte-query';
	import { Button, Poster, Spinner, Text } from '#lib/components/atoms/index.js';
	import { ErrorMessage, Modal, SearchBox } from '#lib/components/molecules/index.js';
	import { posterURL } from '#lib/api/client.js';
	import { queries } from '#lib/api/query.js';
	import type { DiskImportItem, DiskImportMatch, LookupMovie } from '#lib/api/types.js';
	import { matchName, searchText } from '#lib/domain/diskImport.js';

	/** Lets the user say which title an item found on disk is. */
	interface Props {
		item: DiskImportItem;
		onpick: (match: DiskImportMatch) => void;
		onclose: () => void;
	}
	let { item, onpick, onclose }: Props = $props();
	const noun = $derived(item.media_type === 'movie' ? 'movies' : 'shows');

	// The dialog is made anew for each item.
	const start = untrack(() => searchText(item.path));
	let text = $state(start);
	let query = $state(start);
	$effect(() => {
		const next = text.trim();
		const timer = setTimeout(() => (query = next), 300);
		return () => clearTimeout(timer);
	});
	const results = createQuery(() => queries.lookup(item.media_type === 'movie' ? 'movies' : 'series', query));

	const toMatch = (r: LookupMovie): DiskImportMatch => ({
		tmdb_id: r.tmdb_id,
		title: r.title,
		year: r.year,
		poster_path: r.poster_path,
		library_id: r.library_id
	});
</script>

<Modal open title="Which title is this?" {onclose}>
	<div class="match">
		<Text size="xs" tone="muted" mono>{item.path}</Text>
		<SearchBox bind:value={text} label="Search {noun}" placeholder="Search {noun}" />
		{#if query === ''}
			<Text size="sm" tone="muted">Type a title to search for.</Text>
		{:else if results.isPending}
			<Spinner label="Searching" />
		{:else if results.isError}
			<ErrorMessage error={results.error} />
		{:else}
			<ul>
				{#each results.data as r (r.tmdb_id)}
					{@const m = toMatch(r)}
					<li>
						<div class="thumb"><Poster src={posterURL(r.poster_path, 'w185')} alt="" /></div>
						<span class="name">
							{matchName(m)}
							{#if m.library_id}<Text size="xs" tone="muted">In your library</Text>{/if}
						</span>
						<Button size="sm" aria-label="Choose {matchName(m)}" onclick={() => onpick(m)}>Choose</Button>
					</li>
				{:else}
					<li><Text size="sm" tone="muted">No {noun} match.</Text></li>
				{/each}
			</ul>
		{/if}
	</div>
</Modal>

<style>
	.match {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: var(--space-4);
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		padding: var(--space-2) 0;
	}
	.thumb {
		flex: 0 0 2.5rem;
	}
	.name {
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
	}
</style>
