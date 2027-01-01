<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { Spinner } from '#lib/components/atoms/index.js';
	import { EmptyState, ErrorMessage, RequestRow } from '#lib/components/molecules/index.js';
	import { queries, useMutation } from '#lib/api/query.js';
	import type { TitleRequest } from '#lib/api/types.js';
	import { useIsRequester } from '#lib/api/user.js';
	import { pendingFirst } from '#lib/domain/requests.js';

	const requester = useIsRequester();
	const requests = createQuery(() => queries.requests());
	const approve = useMutation('approveRequest');
	const decline = useMutation('declineRequest');
	const cancel = useMutation('cancelRequest');

	const busy = $derived(approve.isPending || decline.isPending || cancel.isPending);
	const title = (r: TitleRequest) => ({ mediaType: r.media_type, tmdbId: r.tmdb_id });
</script>

{#if requests.isPending}
	<Spinner label="Loading requests" />
{:else if requests.isError}
	<ErrorMessage error={requests.error} />
{:else if requests.data.length === 0}
	<EmptyState message={requester ? 'You haven’t requested anything yet.' : 'Nobody has requested anything yet.'} />
{:else}
	<ul class="list">
		{#each pendingFirst(requests.data) as r (`${r.media_type}-${r.tmdb_id}-${r.status}`)}
			{@const pending = r.status === 'pending'}
			<RequestRow
				request={r}
				{busy}
				onapprove={pending && !requester ? (seasons) => approve.mutate({ ...title(r), seasons }) : undefined}
				ondecline={() => decline.mutate(title(r))}
				oncancel={pending && requester ? () => cancel.mutate(title(r)) : undefined}
			/>
		{/each}
	</ul>
{/if}

<style>
	.list {
		margin: 0;
		padding: 0;
		list-style: none;
	}
</style>
