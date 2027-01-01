<script lang="ts">
	import { Badge, Button, Checkbox, Link, Poster, Text } from '#lib/components/atoms/index.js';
	import { posterURL } from '#lib/api/client.js';
	import type { TitleRequest } from '#lib/api/types.js';
	import { requestStatus, seasonName, toggleSkipped } from '#lib/domain/requests.js';
	import { discoverHref } from '#lib/nav/links.js';

	interface Props {
		request: TitleRequest;
		busy?: boolean;
		/** Offered to an admin for a pending request, with the ticked seasons of a series. */
		onapprove?: (seasons?: number[]) => void;
		ondecline?: () => void;
		/** Offered to whoever asked, for a pending request. */
		oncancel?: () => void;
	}
	let { request, busy = false, onapprove, ondecline, oncancel }: Props = $props();

	const status = $derived(requestStatus[request.status]);
	let skipped = $state<number[]>([]);
	const picked = $derived(request.seasons.map((s) => s.season).filter((n) => !skipped.includes(n)));
	const tv = $derived(request.media_type === 'tv');
</script>

<li class="row">
	<div class="art"><Poster src={posterURL(request.poster_path)} alt={request.title} /></div>
	<div class="body">
		<div class="head">
			<Link href={discoverHref(tv ? 'series' : 'movies', request.tmdb_id)}>{request.title}</Link>
			{#if request.year > 0}<Text size="sm" tone="muted" as="span">{request.year}</Text>{/if}
			<Badge tone={status.tone}>{status.label}</Badge>
		</div>
		<Text size="sm" tone="muted">Requested by {request.requesters.join(', ')}</Text>
		{#if tv}
			<ul class="seasons">
				{#each request.seasons as s (s.season)}
					<li>
						{#if onapprove}
							<Checkbox
								label={seasonName(s.season)}
								checked={!skipped.includes(s.season)}
								onchange={(e) => (skipped = toggleSkipped(skipped, s.season, e.currentTarget.checked))}
							/>
						{:else}
							<Text size="sm" as="span">{seasonName(s.season)}</Text>
						{/if}
						<Text size="xs" tone="muted" as="span">{s.requesters.join(', ')}</Text>
					</li>
				{/each}
			</ul>
		{/if}
		{#if onapprove || oncancel}
			<div class="actions">
				{#if onapprove}
					<Button
						variant="primary"
						size="sm"
						loading={busy}
						disabled={tv && picked.length === 0}
						aria-label="Approve {request.title}"
						onclick={() => onapprove(tv ? picked : undefined)}
					>
						Approve
					</Button>
					<Button size="sm" disabled={busy} aria-label="Decline {request.title}" onclick={ondecline}>Decline</Button>
				{/if}
				{#if oncancel}
					<Button size="sm" variant="ghost" disabled={busy} aria-label="Cancel request for {request.title}" onclick={oncancel}>
						Cancel request
					</Button>
				{/if}
			</div>
		{/if}
	</div>
</li>

<style>
	.row {
		display: grid;
		grid-template-columns: 4rem minmax(0, 1fr);
		gap: var(--space-4);
		padding: var(--space-4) 0;
		border-bottom: 1px solid var(--color-hairline);
	}
	.body {
		display: grid;
		align-content: start;
		gap: var(--space-2);
	}
	.head,
	.actions,
	.seasons li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-3);
	}
	.seasons {
		display: grid;
		gap: var(--space-1);
		margin: 0;
		padding: 0;
		list-style: none;
	}
</style>
