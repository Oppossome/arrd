<script lang="ts">
	import { Button, Select, Text } from '#lib/components/atoms/index.js';
	import { seasonName } from '#lib/domain/requests.js';
	import { matchedCodes, pathInDownload, pickOf, type MatchFile, type Pick } from '#lib/domain/matchFiles.js';
	import { episodeCode, formatBytes } from '#lib/utils/format.js';
	import type { Episode } from '#lib/api/types.js';

	interface Props {
		id: string;
		file: MatchFile;
		/** The show's episodes, in order. */
		episodes: Episode[];
		/** Another file is matched to the same episode. */
		shared?: boolean;
		onpick: (pick: Pick) => void;
	}
	let { id, file, episodes, shared = false, onpick }: Props = $props();

	const name = $derived(pathInDownload(file.path));
	const codes = $derived(matchedCodes(file, episodes));
	const replaces = $derived(episodes.some((e) => file.episodeIds.includes(e.id) && e.file_path));
	const suggested = $derived(file.episodeIds.length === 0 ? episodes.find((e) => e.id === file.suggestedId) : undefined);
	const groups = $derived.by(() => {
		const seasons = Map.groupBy(episodes, (e) => e.season);
		return [...seasons].map(([season, eps]) => ({
			label: seasonName(season),
			options: eps.map((e) => ({
				value: e.id,
				// A file with several episodes is listed under its first.
				label: file.episodeIds.length > 1 && file.episodeIds[0] === e.id ? codes : `${episodeCode(e.season, e.episode)} · ${e.title || 'TBA'}`
			}))
		}));
	});
	const options: { value: Pick; label: string }[] = [
		{ value: '', label: 'Choose an episode…' },
		{ value: 'none', label: 'Not an episode' }
	];
</script>

<li>
	<div class="text">
		<span id="{id}-name"><Text size="sm" mono as="span">{name}</Text></span>
		<span class="facts">
			<Text size="xs" tone="muted" as="span">{formatBytes(file.size)}</Text>
			{#if shared}
				<Text size="xs" tone="danger" as="span">Another file is also {codes}</Text>
			{:else if replaces}
				<Text size="xs" as="span">Replaces the file you have</Text>
			{:else}
				<Text size="xs" tone="muted" as="span">{file.reason}</Text>
			{/if}
		</span>
	</div>
	<div class="pick">
		{#if suggested}
			{@const code = episodeCode(suggested.season, suggested.episode)}
			<Button aria-label="Use {code} for {name}" onclick={() => onpick(suggested.id)}>Use {code}</Button>
		{/if}
		<div class="select">
			<Select
				{id}
				bind:value={() => pickOf(file), onpick}
				{options}
				{groups}
				aria-labelledby="{id}-name"
				aria-invalid={shared || undefined}
			/>
		</div>
	</div>
</li>

<style>
	li {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		align-items: center;
		gap: var(--space-2) var(--space-4);
		padding: var(--space-3) 0;
		border-bottom: 1px solid var(--color-border);
	}
	li:last-child {
		border-bottom: 0;
	}
	.text {
		display: grid;
		gap: var(--space-1);
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.facts,
	.pick {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-1) var(--space-3);
	}
	.pick {
		justify-content: flex-end;
	}
	.select {
		flex: 0 1 17rem;
		width: 17rem;
		min-width: 0;
	}
	@media (max-width: 48rem) {
		li {
			grid-template-columns: minmax(0, 1fr);
		}
		.pick {
			justify-content: flex-start;
		}
		.select {
			flex: 1 1 12rem;
			width: auto;
		}
	}
</style>
