<script lang="ts">
	import { Button, Heading, Input, Text } from '#lib/components/atoms/index.js';
	import { ErrorMessage, FormField } from '#lib/components/molecules/index.js';
	import { fieldError } from '#lib/api/client.js';
	import { useMutation } from '#lib/api/query.js';
	import { toasts } from '#lib/stores/toast.svelte.js';
	import LogoutButton from './LogoutButton.svelte';

	const changePassword = useMutation('changePassword');

	let changingPassword = $state(false);
	let current = $state('');
	let next = $state('');
	let confirm = $state('');
	const mismatch = $derived(confirm.length > 0 && next !== confirm);

	function closePassword() {
		changingPassword = false;
		current = next = confirm = '';
		changePassword.reset();
	}
	function savePassword(e: SubmitEvent) {
		e.preventDefault();
		if (mismatch) return;
		changePassword.mutate(
			{ current, next },
			{
				onSuccess: () => {
					closePassword();
					toasts.push('success', 'Password changed; other sessions were signed out');
				}
			}
		);
	}
	const currentPwErr = $derived(fieldError(changePassword.error, 'current_password'));
	const newPwErr = $derived(fieldError(changePassword.error, 'new_password'));
</script>

<section class="section" aria-label="Password">
	<div class="head">
		<Heading level={2}>Password</Heading>
		<Text size="sm" tone="muted">Changing it signs out your other sessions.</Text>
	</div>
	{#if changingPassword}
		<form class="stack" onsubmit={savePassword}>
			<FormField id="pw-current" label="Current password" error={currentPwErr}>
				{#snippet children(a)}<Input {...a} type="password" autocomplete="current-password" bind:value={current} required />{/snippet}
			</FormField>
			<div class="pair">
				<FormField id="pw-new" label="New password" hint="At least 8 characters" error={newPwErr}>
					{#snippet children(a)}<Input {...a} type="password" autocomplete="new-password" bind:value={next} required minlength={8} />{/snippet}
				</FormField>
				<FormField id="pw-confirm" label="Confirm new password" error={mismatch ? 'Passwords do not match' : undefined}>
					{#snippet children(a)}<Input {...a} type="password" autocomplete="new-password" bind:value={confirm} required />{/snippet}
				</FormField>
			</div>
			{#if changePassword.error && !currentPwErr && !newPwErr}
				<ErrorMessage error={changePassword.error} />
			{/if}
			<div class="actions">
				<Button onclick={closePassword} disabled={changePassword.isPending}>Cancel</Button>
				<Button type="submit" variant="primary" disabled={mismatch} loading={changePassword.isPending}>Change password</Button>
			</div>
		</form>
	{:else}
		<div class="account">
			<Button onclick={() => (changingPassword = true)}>Change password…</Button>
			<LogoutButton />
		</div>
	{/if}
</section>

<style>
	.section {
		display: grid;
		gap: var(--space-4);
	}
	.head {
		display: grid;
		gap: var(--space-1);
	}
	.stack {
		display: grid;
		gap: var(--space-3);
	}
	.pair {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
		align-items: start;
		gap: var(--space-3);
	}
	.actions {
		display: flex;
		justify-content: flex-end;
		gap: var(--space-2);
	}
	.account {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-3);
	}
</style>
