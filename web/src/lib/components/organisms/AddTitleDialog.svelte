<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { Checkbox, Select, Text } from '#lib/components/atoms/index.js';
	import { ConfirmDialog, ErrorMessage, FormField } from '#lib/components/molecules/index.js';
	import { queries, useMutation } from '#lib/api/query.js';
	import type { MediaKind } from '#lib/nav/links.js';
	import { toasts } from '#lib/stores/toast.svelte.js';
	import type { MonitorMode } from '#lib/api/types.js';
	import { formatDate, today } from '#lib/utils/format.js';

	interface Props {
		kind: MediaKind;
		tmdbId: number;
		title: string;
		/** The day (YYYY-MM-DD) a movie can be watched at home, if known. */
		availableFrom?: string;
		open: boolean;
		onclose: () => void;
	}
	let { kind, tmdbId, title, availableFrom = '', open, onclose }: Props = $props();

	const folders = createQuery(() => ({ ...queries.rootFolders(kind === 'movies' ? 'movie' : 'tv'), enabled: open }));
	let picked = $state<number>();
	// The default folder until the user picks another; none lets the server choose.
	const folder = $derived(picked ?? (folders.data?.find((f) => f.is_default) ?? folders.data?.[0])?.id);
	let monitor = $state<MonitorMode>('all');
	let search = $state(true);
	const notOut = $derived(kind === 'movies' && availableFrom > today());

	const addMovie = useMutation('addMovie');
	const addSeries = useMutation('addSeries');
	const adding = $derived(addMovie.isPending || addSeries.isPending);
	const error = $derived(addMovie.error ?? addSeries.error);

	function add() {
		const done = {
			onSuccess: () => {
				toasts.push('success', `Added ${title}`);
				onclose();
			}
		};
		const body = { tmdb_id: tmdbId, search, ...(folder === undefined ? {} : { root_folder_id: folder }) };
		if (kind === 'movies') addMovie.mutate({ ...body, monitored: true }, done);
		else addSeries.mutate({ ...body, monitor }, done);
	}
</script>

<ConfirmDialog {open} title="Add {title}" confirmLabel="Add to library" busy={adding} onconfirm={add} oncancel={onclose}>
	{#if folders.data && folders.data.length > 1 && folder !== undefined}
		<FormField id="add-folder" label="Folder">
			{#snippet children(a)}
				<Select
					{...a}
					value={folder}
					options={(folders.data ?? []).map((f) => ({ value: f.id, label: f.path }))}
					onchange={(e) => (picked = Number(e.currentTarget.value))}
				/>
			{/snippet}
		</FormField>
	{/if}
	{#if kind === 'series'}
		<FormField id="add-monitor" label="Episodes to get">
			{#snippet children(a)}
				<Select
					{...a}
					bind:value={monitor}
					options={[
						{ value: 'all', label: 'Every episode, old and new' },
						{ value: 'future', label: 'New episodes only' }
					]}
				/>
			{/snippet}
		</FormField>
	{/if}
	{#if notOut}
		<Text size="sm" tone="muted">
			It isn’t out yet. arrd starts looking on {formatDate(availableFrom)}, because copies that turn up before the digital release are usually
			fake.
		</Text>
	{:else}
		<Checkbox bind:checked={search} label="Search for it now" />
		<Text size="sm" tone="muted">arrd keeps checking your indexers for anything that’s missing until you turn monitoring off.</Text>
	{/if}
	{#if error}<ErrorMessage {error} />{/if}
</ConfirmDialog>
