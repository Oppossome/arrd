<script lang="ts">
	import { page } from '$app/state';
	import { useIsRequester } from '#lib/api/user.js';
	import { DownloadList, ReleaseTable, SeasonBrowser, SeriesActions, TitleCast, TitleHero } from '#lib/components/organisms/index.js';
	import { DetailLayout, SourcesDialog } from '#lib/components/templates/index.js';
	import type { SourcesRequest } from '#lib/domain/releases.js';

	const requester = useIsRequester();
	const id = $derived(Number(page.params.id));
	let sources = $state<SourcesRequest | null>(null);
</script>

{#key id}
	<DetailLayout bleed>
		{#snippet header()}
			<TitleHero kind="series" libraryId={id}>
				{#snippet actions()}<SeriesActions {id} ondownload={(r) => (sources = r)} />{/snippet}
			</TitleHero>
		{/snippet}
		<SeasonBrowser seriesId={id} ondownload={(r) => (sources = r)} />
		{#if !requester}<DownloadList filter={{ seriesId: id }} ondownload={(r) => (sources = r)} />{/if}
		<TitleCast kind="series" libraryId={id} />
	</DetailLayout>
{/key}

<SourcesDialog title={sources?.title} onclose={() => (sources = null)}>
	{#snippet children(heading)}
		{#if sources}<ReleaseTable target={sources.target} {heading} auto ongrabbed={() => (sources = null)} />{/if}
	{/snippet}
</SourcesDialog>
