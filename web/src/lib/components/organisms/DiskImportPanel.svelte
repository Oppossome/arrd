<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { Button, Checkbox, Heading, Icon, ProgressBar, Spinner, Text } from '#lib/components/atoms/index.js';
	import { EmptyState, ErrorMessage, FoundTitle } from '#lib/components/molecules/index.js';
	import { posterURL } from '#lib/api/client.js';
	import { libraryChanged, queries, useMutation } from '#lib/api/query.js';
	import {
		fileName,
		groupFound,
		importRequest,
		matchName,
		plural,
		type Decisions,
		type FoundItem
	} from '#lib/domain/diskImport.js';
	import { LIBRARY } from '#lib/nav/links.js';
	import MatchTitleDialog from './MatchTitleDialog.svelte';

	interface Props {
		/** The only root folder to look through; all of them when absent. */
		folderId?: number;
	}
	let { folderId }: Props = $props();

	const qc = useQueryClient();
	const status = createQuery(() => queries.diskImport());
	const movieRoots = createQuery(() => ({ ...queries.rootFolders('movie'), enabled: folderId !== undefined }));
	const tvRoots = createQuery(() => ({ ...queries.rootFolders('tv'), enabled: folderId !== undefined }));
	const place = $derived(
		folderId === undefined
			? 'your movie and show folders'
			: ([...(movieRoots.data ?? []), ...(tvRoots.data ?? [])].find((r) => r.id === folderId)?.path ?? 'this folder')
	);

	const scan = useMutation('scanDisk');
	const run = useMutation('importFromDisk');
	let decisions = $state<Decisions>({});
	let getMissing = $state(false);
	/** Titles found that the last import did not take. */
	let rest = $state(0);
	let matching = $state<FoundItem | null>(null);

	function startScan() {
		decisions = {};
		rest = 0;
		scan.mutate(folderId);
	}
	function decide(item: FoundItem, decision: Decisions[number]) {
		decisions[item.id] = { ...decisions[item.id], ...decision };
	}

	// Opening the page scans, unless a job is running or this very scan is
	// waiting for an answer.
	let opened = false;
	$effect(() => {
		const s = status.data;
		if (!s || opened) return;
		opened = true;
		const busy = s.state === 'scanning' || s.state === 'importing';
		if (!busy && !(s.state === 'ready' && s.root_folder_id === folderId)) startScan();
	});

	let last: string | undefined;
	$effect(() => {
		const state = status.data?.state;
		if (last === 'importing' && state === 'done') void libraryChanged(qc);
		last = state;
	});

	const found = $derived(groupFound(status.data?.items ?? [], decisions));
	const unsettled = $derived(found.check.length + found.unknown.length);
	const newShows = $derived(found.ready.some((i) => i.media_type === 'tv' && !i.match?.library_id));

	const foundText = $derived.by(() => {
		const already = status.data?.already_in_library ?? 0;
		const text = `Found ${plural(status.data?.items.length ?? 0, 'new title')} in ${place}.`;
		return already > 0 ? `${text} ${already} more ${already === 1 ? 'is' : 'are'} already in your library.` : text;
	});
	const doneText = $derived(
		rest > 0
			? `Nothing was moved or renamed. ${plural(rest, 'title')} ${rest === 1 ? 'was' : 'were'} left out. You can import again any time from Settings, under Folders.`
			: 'Nothing was moved or renamed.'
	);

	function runImport() {
		rest = (status.data?.items.length ?? 0) - found.ready.length;
		run.mutate(importRequest(found.ready, getMissing));
	}
</script>

{#snippet group(title: string, note: string, items: FoundItem[], row: typeof checkRow)}
	{#if items.length > 0}
		<section aria-label={title}>
			<div class="head">
				<Heading level={2}>{title}</Heading>
				<Text size="sm" tone="muted" as="span">{items.length}</Text>
			</div>
			{#if note}<Text size="sm" tone="muted">{note}</Text>{/if}
			<ul>{#each items as item (item.id)}{@render row(item)}{/each}</ul>
		</section>
	{/if}
{/snippet}

{#snippet leaveOut(item: FoundItem)}
	<Button size="sm" variant="ghost" aria-label="Leave out {item.path}" onclick={() => decide(item, { leftOut: true })}>Leave out</Button>
{/snippet}

{#snippet checkRow(item: FoundItem)}
	{@const m = item.match!}
	<FoundTitle {item} title="Is this {matchName(m)}?" note={item.doubt} posterSrc={posterURL(m.poster_path, 'w185')}>
		{#snippet actions()}
			<Button size="sm" aria-label="Yes, {item.path} is {matchName(m)}" onclick={() => decide(item, { pick: m })}>Yes</Button>
			<Button size="sm" aria-label="Choose another title for {item.path}" onclick={() => (matching = item)}>Choose another…</Button>
			{@render leaveOut(item)}
		{/snippet}
	</FoundTitle>
{/snippet}

{#snippet unknownRow(item: FoundItem)}
	<FoundTitle {item} title={fileName(item.path)} note={item.doubt}>
		{#snippet actions()}
			<Button size="sm" aria-label="Find the title for {item.path}" onclick={() => (matching = item)}>Find title…</Button>
			{@render leaveOut(item)}
		{/snippet}
	</FoundTitle>
{/snippet}

{#snippet readyRow(item: FoundItem)}
	{@const m = item.match!}
	<FoundTitle
		{item}
		title={matchName(m)}
		note={m.library_id ? 'In your library, missing until now' : undefined}
		posterSrc={posterURL(m.poster_path, 'w185')}
	>
		{#snippet actions()}
			<Button size="sm" variant="ghost" aria-label="Change the title for {item.path}" onclick={() => (matching = item)}>Change…</Button>
			{@render leaveOut(item)}
		{/snippet}
	</FoundTitle>
{/snippet}

{#snippet leftOutRow(item: FoundItem)}
	<FoundTitle {item} title={fileName(item.path)}>
		{#snippet actions()}
			<Button size="sm" aria-label="Stop leaving out {item.path}" onclick={() => decide(item, { leftOut: false })}>Undo</Button>
		{/snippet}
	</FoundTitle>
{/snippet}

{#snippet problems()}
	{#if status.data && status.data.problems.length > 0}
		<details>
			<summary>{status.data.problems.length === 1 ? '1 file or folder was' : `${status.data.problems.length} files or folders were`} left out</summary>
			<ul class="problems">
				{#each status.data.problems as p, i (i)}
					<li>
						<Text size="xs" mono>{p.path}</Text>
						<Text size="sm" tone="muted">{p.message}</Text>
					</li>
				{/each}
			</ul>
		</details>
	{/if}
{/snippet}

{#snippet working(title: string, note: string, done: number, total: number)}
	<div class="state">
		<Spinner label={title} />
		<Text>{title}</Text>
		{#if total > 0}
			<div class="progress"><ProgressBar value={(done / total) * 100} label={title} /></div>
			<Text size="sm" tone="muted">{done} of {plural(total, 'title')}</Text>
		{/if}
		<Text size="sm" tone="muted">{note}</Text>
	</div>
{/snippet}

{#if status.isError}
	<ErrorMessage error={status.error} />
{:else if scan.isError}
	<ErrorMessage error={scan.error} />
	<div class="actions"><Button onclick={startScan}>Try again</Button></div>
{:else if !status.data || scan.isPending || status.data.state === 'scanning'}
	{@render working(
		`Looking through ${place}…`,
		'Large libraries take a few minutes. Nothing is changed until you import.',
		status.data?.done ?? 0,
		status.data?.state === 'scanning' ? status.data.total : 0
	)}
{:else if status.data.state === 'importing'}
	{@render working('Importing…', 'Files stay where they are and keep their names.', status.data.done, status.data.total)}
{:else if status.data.state === 'idle'}
	{#if status.data.error}<ErrorMessage error={`The scan stopped: ${status.data.error}`} />{/if}
	{@render problems()}
	<div class="actions"><Button onclick={startScan}>Scan again</Button></div>
{:else if status.data.state === 'done'}
	<div class="state">
		<Icon name="check" size={28} />
		<Heading level={2}>Imported {plural(status.data.imported, 'title')}</Heading>
		<Text tone="muted">{doneText}</Text>
		<div class="actions">
			<Button variant="primary" href={LIBRARY}>Go to library</Button>
			{#if rest > 0}<Button onclick={startScan}>Import the rest…</Button>{/if}
		</div>
	</div>
	{@render problems()}
{:else if status.data.items.length === 0}
	<EmptyState
		message={status.data.already_in_library > 0
			? `Nothing new in ${place}. Everything found (${plural(status.data.already_in_library, 'title')}) is already in your library.`
			: `No movies or shows were found in ${place}.`}
	>
		{#snippet action()}
			<div class="actions">
				<Button onclick={startScan}>Scan again</Button>
				<Button href={LIBRARY}>Go to library</Button>
			</div>
		{/snippet}
	</EmptyState>
	{@render problems()}
{:else}
	<div class="intro">
		<Text>{foundText}</Text>
		<Text size="sm" tone="muted">Files stay where they are and keep their names.</Text>
	</div>
	{@render problems()}
	{@render group('Check these', 'arrd has a guess, but isn’t sure.', found.check, checkRow)}
	{@render group('Not recognized', 'Say what these are, or leave them out.', found.unknown, unknownRow)}
	{@render group('Ready to import', '', found.ready, readyRow)}
	{@render group('Left out', '', found.leftOut, leftOutRow)}

	<div class="bar">
		{#if newShows}
			<div>
				<Checkbox bind:checked={getMissing} label="Also get the missing episodes of new shows" />
				<Text size="xs" tone="muted">Off: arrd only gets new episodes of these shows.</Text>
			</div>
		{/if}
		<div class="actions">
			{#if unsettled > 0}
				<Text size="sm" tone="muted" as="span">{unsettled} still to settle {unsettled === 1 ? 'is' : 'are'} left out</Text>
			{/if}
			<Button variant="primary" disabled={found.ready.length === 0} loading={run.isPending} onclick={runImport}>
				{found.ready.length > 0 ? `Import ${plural(found.ready.length, 'title')}` : 'Nothing to import yet'}
			</Button>
		</div>
	</div>
{/if}

{#if matching}
	{#key matching.id}
		<MatchTitleDialog
			item={matching}
			onpick={(pick) => {
				if (matching) decide(matching, { pick, leftOut: false });
				matching = null;
			}}
			onclose={() => (matching = null)}
		/>
	{/key}
{/if}

<style>
	section,
	.intro {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: var(--space-2);
	}
	.head,
	.actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-3);
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.state {
		display: grid;
		justify-items: center;
		gap: var(--space-3);
		padding: var(--space-7) var(--space-4);
		text-align: center;
	}
	.progress {
		width: min(20rem, 100%);
	}
	summary {
		color: var(--color-warning);
		font-size: var(--text-sm);
		cursor: pointer;
	}
	.problems {
		display: grid;
		gap: var(--space-3);
		padding-top: var(--space-3);
	}
	/* Stays in reach under a long list. */
	.bar {
		position: sticky;
		bottom: 0;
		z-index: 1;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-3) var(--space-5);
		padding: var(--space-4) 0;
		border-top: 1px solid var(--color-border);
		background: var(--color-bg);
	}
	.bar .actions {
		margin-left: auto;
	}
	@media (max-width: 48rem) {
		/* Above the tab bar. */
		.bar {
			bottom: var(--tab-bar);
		}
	}
</style>
