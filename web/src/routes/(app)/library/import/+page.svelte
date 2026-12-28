<script lang="ts">
	import { page } from '$app/state';
	import { DiskImportPanel } from '#lib/components/organisms/index.js';
	import { ListLayout } from '#lib/components/templates/index.js';

	// ?folder= limits the scan to one root folder.
	const folder = $derived(Number(page.url.searchParams.get('folder')) || undefined);
</script>

<ListLayout title="Import existing files">
	{#key folder}<DiskImportPanel folderId={folder} />{/key}
</ListLayout>
