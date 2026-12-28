<script lang="ts">
	import { page } from '$app/state';
	import { MatchFilesPanel } from '#lib/components/organisms/index.js';
	import { ListLayout } from '#lib/components/templates/index.js';

	const id = $derived(Number(page.params.id));
</script>

<ListLayout title="Match files">
	{#key id}<MatchFilesPanel downloadId={id} />{/key}
</ListLayout>
