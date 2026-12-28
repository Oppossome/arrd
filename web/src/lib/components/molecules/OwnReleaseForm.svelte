<script lang="ts">
	import { Button, Text, Textarea } from '#lib/components/atoms/index.js';
	import FormField from './FormField.svelte';

	interface Props {
		busy?: boolean;
		/** What is wrong with the magnet link or the file. */
		magnetError?: string;
		fileError?: string;
		/** What adding the release does to files the user has. */
		note: string;
		/** Called with one of the two; the magnet link wins when both are given. */
		onsubmit: (release: { magnet?: string; file?: File }) => void;
		oncancel: () => void;
	}
	let { busy = false, magnetError, fileError, note, onsubmit, oncancel }: Props = $props();

	const uid = $props.id();
	let magnet = $state('');
	let file = $state<File>();
	let picker: HTMLInputElement;

	function submit(e: SubmitEvent) {
		e.preventDefault();
		const link = magnet.trim();
		onsubmit(link ? { magnet: link } : { file });
	}

	function pickFile(e: Event & { currentTarget: HTMLInputElement }) {
		file = e.currentTarget.files?.[0];
		// Picking the same file again must fire another change event.
		e.currentTarget.value = '';
		if (file) magnet = '';
	}
</script>

<form onsubmit={submit}>
	<FormField id="{uid}-magnet" label="Magnet link" error={magnetError}>
		{#snippet children(attrs)}
			<Textarea {...attrs} bind:value={magnet} rows={3} monospace placeholder="magnet:?xt=urn:btih:…" oninput={() => (file = undefined)} />
		{/snippet}
	</FormField>
	<FormField id="{uid}-file" label="Or a .torrent file" error={fileError}>
		{#snippet children({ id, 'aria-describedby': describedBy })}
			<div class="file">
				<input
					bind:this={picker}
					class="hidden"
					type="file"
					accept=".torrent,application/x-bittorrent"
					aria-label=".torrent file"
					onchange={pickFile}
				/>
				<Button {id} aria-describedby={describedBy} onclick={() => picker.click()}>Choose file…</Button>
				<span class="name"><Text as="span" size="sm" tone={file ? undefined : 'muted'}>{file?.name ?? 'No file chosen'}</Text></span>
			</div>
		{/snippet}
	</FormField>
	<Text size="sm" tone="muted">Your quality limits don’t apply to releases you add yourself. {note}</Text>
	<div class="buttons">
		<Button variant="ghost" onclick={oncancel}>Cancel</Button>
		<Button type="submit" variant="primary" loading={busy}>Download</Button>
	</div>
</form>

<style>
	form {
		display: grid;
		gap: var(--space-4);
	}
	.file {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		min-width: 0;
	}
	.name {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.hidden {
		display: none;
	}
	.buttons {
		display: flex;
		justify-content: flex-end;
		gap: var(--space-2);
	}
</style>
