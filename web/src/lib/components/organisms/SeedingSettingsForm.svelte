<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { Button, Heading, Input, Spinner, Text } from '#lib/components/atoms/index.js';
	import { ErrorMessage, FormField } from '#lib/components/molecules/index.js';
	import { fieldError } from '#lib/api/client.js';
	import { queries, useMutation } from '#lib/api/query.js';
	import { toasts } from '#lib/stores/toast.svelte.js';
	import type { SeedingSettings } from '#lib/api/types.js';

	const seeding = createQuery(() => queries.seedingSettings());
	const update = useMutation('updateSeeding');
	let draft = $state<SeedingSettings | null>(null);
	$effect(() => {
		if (seeding.data && !draft) draft = { ...seeding.data };
	});
	const fieldErr = (f: string) => fieldError(update.error, f);

	function save(e: SubmitEvent) {
		e.preventDefault();
		if (!draft) return;
		// An emptied field means no limit.
		const limits = {
			ratio_limit: Number(draft.ratio_limit),
			time_limit_hours: Number(draft.time_limit_hours),
			upload_limit_kb: Number(draft.upload_limit_kb)
		};
		update.mutate(limits, { onSuccess: () => toasts.push('success', 'Seeding limits saved') });
	}
</script>

<section aria-label="Seeding">
	<div class="intro">
		<Heading level={2}>Seeding</Heading>
		<Text size="sm" tone="muted">
			An imported download stops seeding at the first limit it reaches, and does not start again. Its files are kept.
		</Text>
	</div>
	{#if seeding.isError}
		<ErrorMessage error={seeding.error} />
	{:else if seeding.isPending || !draft}
		<Spinner label="Loading seeding limits" />
	{:else}
		<form class="form" onsubmit={save}>
			<div class="row">
				<FormField id="seed-ratio" label="Ratio" hint="Uploaded ÷ size. 0 means unlimited" error={fieldErr('ratio_limit')}>
					{#snippet children(a)}<Input {...a} type="number" min="0" step="any" bind:value={draft!.ratio_limit} />{/snippet}
				</FormField>
				<FormField id="seed-time" label="Time (hours)" hint="168 is a week. 0 means unlimited" error={fieldErr('time_limit_hours')}>
					{#snippet children(a)}<Input {...a} type="number" min="0" bind:value={draft!.time_limit_hours} />{/snippet}
				</FormField>
			</div>
			<FormField id="upload-limit" label="Upload speed (KiB/s)" hint="For all downloads together. 0 means unlimited" error={fieldErr('upload_limit_kb')}>
				{#snippet children(a)}<Input {...a} type="number" min="0" bind:value={draft!.upload_limit_kb} />{/snippet}
			</FormField>
			{#if update.error && !['ratio_limit', 'time_limit_hours', 'upload_limit_kb'].some(fieldErr)}
				<ErrorMessage error={update.error} />
			{/if}
			<div><Button type="submit" variant="primary" loading={update.isPending}>Save seeding limits</Button></div>
		</form>
	{/if}
</section>

<style>
	section,
	.form {
		display: grid;
		gap: var(--space-4);
	}
	section {
		padding-top: var(--space-6);
		border-top: 1px solid var(--color-border);
	}
	.intro {
		display: grid;
		gap: var(--space-1);
	}
	.row {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
		gap: var(--space-3);
	}
</style>
