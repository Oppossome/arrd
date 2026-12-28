<script lang="ts">
	import { tick } from 'svelte';
	import { createQuery } from '@tanstack/svelte-query';
	import { Button, Heading, Icon, Spinner, Text } from '#lib/components/atoms/index.js';
	import { EmptyState, ErrorMessage, MatchFileRow } from '#lib/components/molecules/index.js';
	import { queries, useMutation } from '#lib/api/query.js';
	import { plural } from '#lib/domain/diskImport.js';
	import { fromServer, importRequest, matchedCodes, pickFile, sortFiles, type MatchFile, type Pick } from '#lib/domain/matchFiles.js';
	import { DOWNLOADS, libraryHref } from '#lib/nav/links.js';

	interface Props {
		/** An unmatched download. */
		downloadId: number;
	}
	let { downloadId }: Props = $props();

	const queue = createQuery(() => queries.queue());
	const download = $derived(queue.data?.find((d) => d.id === downloadId && d.status === 'unmatched'));
	const seriesId = $derived(download?.series_id);
	const listed = createQuery(() => ({ ...queries.downloadFiles(downloadId), enabled: download !== undefined }));
	const known = createQuery(() => ({ ...queries.episodes(seriesId ?? 0), enabled: seriesId !== undefined }));

	// Reads both every time: a query only reports changes to what was read of it.
	const loading = $derived([listed.isPending, known.isPending].includes(true));

	// In order, specials last.
	const episodes = $derived(
		(known.data ?? []).toSorted((a, b) => (a.season || Infinity) - (b.season || Infinity) || a.episode - b.episode)
	);
	/** The files as the user has matched them; as arrd did until their first pick. */
	let draft = $state.raw<MatchFile[]>();
	const files = $derived(draft ?? (listed.data?.files ?? []).map(fromServer));
	const sorted = $derived(sortFiles(files));
	const nothingMatched = $derived(files.every((f) => f.episodeIds.length === 0 && !f.leftOut));
	const ready = $derived(files.reduce((n, f) => n + f.episodeIds.length, 0));
	const open = $derived(sorted.check.filter((f) => f.episodeIds.length === 0).length);

	let last = $state.raw<{ text: string; path: string; before: MatchFile[] | undefined }>();
	const rowId = (path: string) => `file-${files.findIndex((f) => f.path === path)}`;
	const focus = (id: string) => document.getElementById(id)?.focus();

	async function pick(path: string, choice: Pick) {
		const before = draft;
		const wasToCheck = sorted.check.some((f) => f.path === path);
		const result = pickFile(files, path, choice, { episodes, replacesFiles: listed.data?.replaces_files ?? false });
		draft = result.files;
		const chosen = result.files.find((f) => f.path === path)!;
		const what =
			choice === '' ? 'Match cleared' : choice === 'none' ? 'Left out one file' : `Set one file to ${matchedCodes(chosen, episodes)}`;
		last = { text: result.moved > 0 ? `${what}, and ${plural(result.moved, 'other')} followed` : what, path, before };
		await tick();
		// The file may have been folded away: go on to the next one to check.
		if (wasToCheck && !sorted.check.some((f) => f.path === path))
			focus(sorted.check.length > 0 ? rowId(sorted.check[0].path) : 'import-matched');
	}

	async function undo() {
		if (!last) return;
		const { before, path } = last;
		draft = before;
		last = undefined;
		await tick();
		focus(rowId(path));
	}

	const run = useMutation('importDownloadFiles');
	let imported = $state.raw<{ episodes: number; left: number; title: string; seriesId?: number }>();
	function runImport() {
		const result = {
			episodes: ready,
			left: files.filter((f) => f.episodeIds.length === 0).length,
			title: download?.title ?? 'this show',
			seriesId
		};
		run.mutate(
			{ id: downloadId, input: importRequest(files) },
			{
				onSuccess: () => {
					imported = result;
					scrollTo(0, 0);
				}
			}
		);
	}
</script>

{#snippet rows(list: MatchFile[], checking: boolean)}
	<ul>
		{#each list as file (file.path)}
			<MatchFileRow
				id={rowId(file.path)}
				{file}
				{episodes}
				shared={checking && file.episodeIds.length > 0}
				onpick={(choice) => pick(file.path, choice)}
			/>
		{/each}
	</ul>
{/snippet}

{#snippet folded(title: string, list: MatchFile[])}
	{#if list.length > 0}
		<details>
			<summary>
				<span class="arrow"><Icon name="chevron" size={16} /></span>
				<Heading level={2}>{title}</Heading>
				<Text size="sm" tone="muted" as="span">{list.length}</Text>
			</summary>
			{@render rows(list, false)}
		</details>
	{/if}
{/snippet}

{#if imported}
	<div class="done" role="status">
		<Icon name="check" size={28} />
		<Heading level={2}>Imported {plural(imported.episodes, 'episode')} of {imported.title}</Heading>
		{#if imported.left > 0}
			<Text tone="muted">{plural(imported.left, 'file')} {imported.left === 1 ? 'was' : 'were'} left in the downloads folder.</Text>
		{/if}
		<div class="actions">
			{#if imported.seriesId}<Button variant="primary" href={libraryHref('series', imported.seriesId)}>Go to show</Button>{/if}
			<Button href={DOWNLOADS}>Downloads</Button>
		</div>
	</div>
{:else if queue.isError}
	<ErrorMessage error={queue.error} />
{:else if queue.isPending}
	<Spinner label="Loading files" />
{:else if !download}
	<EmptyState message="Nothing to match here. This download was imported or removed.">
		{#snippet action()}<Button variant="primary" href={DOWNLOADS}>Go to downloads</Button>{/snippet}
	</EmptyState>
{:else if listed.isError || known.isError}
	<ErrorMessage error={listed.error ?? known.error} />
{:else if loading}
	<Spinner label="Loading files" />
{:else}
	<div class="intro">
		<Text>
			These files are from a download of
			{#if seriesId}<a href={libraryHref('series', seriesId)}>{download.title}</a>{:else}{download.title}{/if}.
		</Text>
		<Text size="xs" tone="muted" mono>{download.release_title}</Text>
	</div>

	{#if sorted.check.length > 0}
		<section aria-label="To check">
			<div class="actions">
				<Heading level={2}>To check</Heading>
				<Text size="sm" tone="muted" as="span">{sorted.check.length}</Text>
			</div>
			{#if nothingMatched}
				<Text size="sm">
					arrd couldn’t match any of these.
					{#if files.some((f) => f.number !== undefined)}
						Choose the episode for one file, and the rest follow by the numbers in their names.
					{:else}
						Choose the episode for each file you want to import.
					{/if}
				</Text>
			{/if}
			{@render rows(sorted.check, true)}
		</section>
	{:else}
		<div class="settled"><Icon name="check" /><Text as="span">Nothing left to check</Text></div>
	{/if}
	{@render folded('Matched', sorted.matched)}
	{@render folded('Left out', sorted.leftOut)}

	<div class="bar">
		<div class="actions change">
			<span role="status"><Text size="sm" as="span">{last?.text ?? ''}</Text></span>
			{#if last}<Button size="sm" variant="ghost" aria-label="Undo your last pick" onclick={undo}>Undo</Button>{/if}
		</div>
		{#if run.isError}<ErrorMessage error={run.error} />{/if}
		<div class="actions">
			<Button id="import-matched" variant="primary" disabled={ready === 0 || sorted.shared} loading={run.isPending} onclick={runImport}>
				{ready > 0 ? `Import ${plural(ready, 'episode')}` : 'Nothing to import yet'}
			</Button>
			{#if sorted.shared}
				<Text size="sm" tone="danger" as="span">Two files can’t be the same episode</Text>
			{:else if open > 0 && ready > 0}
				<Text size="sm" tone="muted" as="span">
					{plural(open, 'file')} not matched yet, so {open === 1 ? 'it' : 'they'} won’t be imported
				</Text>
			{/if}
		</div>
	</div>
{/if}

<style>
	section,
	.intro {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: var(--space-2);
	}
	.intro {
		overflow-wrap: anywhere;
	}
	.actions,
	.settled {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-3);
	}
	.settled > :global(svg) {
		color: var(--color-success);
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	summary {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		min-height: 2.75rem;
		border-radius: var(--radius-md);
		cursor: pointer;
	}
	summary::-webkit-details-marker {
		display: none;
	}
	.arrow {
		display: grid;
		color: var(--color-text-muted);
		transition: transform var(--transition-fast);
	}
	details[open] .arrow {
		transform: rotate(90deg);
	}
	.done {
		display: grid;
		justify-items: center;
		gap: var(--space-3);
		padding: var(--space-7) var(--space-4);
		text-align: center;
	}
	/* Stays in reach under a long list. */
	.bar {
		position: sticky;
		bottom: 0;
		z-index: 1;
		display: grid;
		gap: var(--space-2);
		padding: var(--space-4) 0;
		border-top: 1px solid var(--color-border);
		background: var(--color-bg);
	}
	.change:not(:has(button)) {
		display: contents;
	}
	@media (max-width: 48rem) {
		/* Above the tab bar; the shadow covers the list in any gap between them. */
		.bar {
			bottom: var(--tab-bar);
			box-shadow: 0 var(--space-4) var(--color-bg);
		}
	}
</style>
