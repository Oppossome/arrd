<script lang="ts">
	import { page } from '$app/state';
	import { DownloadList, MovieActions, MovieFile, ReleaseTable, TitleCast, TitleHero } from '#lib/components/organisms/index.js';
	import { DetailLayout, SourcesDialog } from '#lib/components/templates/index.js';
	import type { SourcesRequest } from '#lib/domain/releases.js';

	const id = $derived(Number(page.params.id));
	let sources = $state<SourcesRequest | null>(null);
</script>

{#key id}
	<DetailLayout bleed>
		{#snippet header()}
			<TitleHero kind="movies" libraryId={id}>
				{#snippet actions()}<MovieActions {id} ondownload={(r) => (sources = r)} />{/snippet}
			</TitleHero>
		{/snippet}
		<DownloadList filter={{ movieId: id }} ondownload={(r) => (sources = r)} />
		<MovieFile {id} />
		<TitleCast kind="movies" libraryId={id} />
	</DetailLayout>
{/key}

<SourcesDialog title={sources?.title} onclose={() => (sources = null)}>
	{#snippet children(heading)}
		{#if sources}<ReleaseTable target={sources.target} {heading} auto ongrabbed={() => (sources = null)} />{/if}
	{/snippet}
</SourcesDialog>
