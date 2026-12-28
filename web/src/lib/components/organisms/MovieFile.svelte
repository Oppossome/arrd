<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { Heading, Text } from '#lib/components/atoms/index.js';
	import { queries } from '#lib/api/query.js';

	/** A library movie's file, or why there is none. */
	let { id }: { id: number } = $props();
	const movie = createQuery(() => queries.movie(id));
</script>

{#if movie.data}
	{@const m = movie.data}
	<section aria-label="File">
		<Heading level={2}>File</Heading>
		{#if m.file_path}
			<dl>
				<dt>Quality</dt>
				<dd>{m.file_quality ?? 'Unknown'}</dd>
				<dt>Path</dt>
				<dd class="path">{m.file_path}</dd>
			</dl>
		{:else}
			<Text size="sm" tone="muted">
				{m.monitored
					? 'No file yet. arrd checks your indexers for it automatically.'
					: 'No file. arrd isn’t looking for one because monitoring is off.'}
			</Text>
		{/if}
	</section>
{/if}

<style>
	section {
		display: grid;
		gap: var(--space-4);
	}
	dl {
		display: grid;
		grid-template-columns: max-content minmax(0, 1fr);
		gap: var(--space-2) var(--space-5);
		margin: 0;
		font-size: var(--text-sm);
	}
	dt {
		color: var(--color-text-muted);
	}
	dd {
		margin: 0;
	}
	.path {
		font-family: var(--font-mono);
		overflow-wrap: anywhere;
	}
</style>
