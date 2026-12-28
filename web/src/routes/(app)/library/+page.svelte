<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { LibraryGrid, RSSSyncButton } from '#lib/components/organisms/index.js';
	import { ListLayout } from '#lib/components/templates/index.js';
	import { parseView, viewHref } from '#lib/domain/library.js';

	const view = $derived(parseView(page.url.searchParams));
</script>

<ListLayout title="Library">
	{#snippet toolbar()}<RSSSyncButton />{/snippet}
	<!-- Replaces the URL and keeps focus: the user may be typing in the search box. -->
	<LibraryGrid {view} onchange={(next) => void goto(viewHref(next), { replace: true, reset: false })} />
</ListLayout>
