<script lang="ts">
	import { ConnectionStatus, DownloadList, ReleaseTable } from '#lib/components/organisms/index.js';
	import { ListLayout, SourcesDialog } from '#lib/components/templates/index.js';
	import type { SourcesRequest } from '#lib/domain/releases.js';

	let sources = $state<SourcesRequest | null>(null);
</script>

<ListLayout title="Downloads">
	{#snippet toolbar()}<ConnectionStatus />{/snippet}
	<DownloadList ondownload={(r) => (sources = r)} />
</ListLayout>

<SourcesDialog title={sources?.title} onclose={() => (sources = null)}>
	{#snippet children(heading)}
		{#if sources}<ReleaseTable target={sources.target} {heading} auto ongrabbed={() => (sources = null)} />{/if}
	{/snippet}
</SourcesDialog>
