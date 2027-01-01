<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { Badge, Button, Checkbox, Heading, IconButton, Input, Select, Spinner, Text } from '#lib/components/atoms/index.js';
	import { ConfirmDialog, ErrorMessage, FormField } from '#lib/components/molecules/index.js';
	import { fieldError } from '#lib/api/client.js';
	import { queries, useMutation } from '#lib/api/query.js';
	import type { Role, User } from '#lib/api/types.js';
	import { useUser } from '#lib/api/user.js';
	import { toasts } from '#lib/stores/toast.svelte.js';

	const me = useUser();
	const users = createQuery(() => queries.users());
	const create = useMutation('createUser');
	const update = useMutation('updateUser');
	const reset = useMutation('updateUser');
	const remove = useMutation('deleteUser');

	let username = $state('');
	let password = $state('');
	let role = $state<Role>('requester');
	let resetting = $state<User | null>(null);
	let newPassword = $state('');
	let deleting = $state<User | null>(null);

	function add(e: SubmitEvent) {
		e.preventDefault();
		create.mutate(
			{ username, password, role },
			{
				onSuccess: () => {
					toasts.push('success', `Added ${username}`);
					username = password = '';
				}
			}
		);
	}
	function closeReset() {
		resetting = null;
		newPassword = '';
		reset.reset();
	}
	function closeDelete() {
		deleting = null;
		remove.reset();
	}
</script>

<section class="block">
	<Heading level={2}>Users</Heading>
	<Text size="sm" tone="muted">Requesters browse and ask for titles; an admin approves them.</Text>
	{#if users.isPending}
		<Spinner label="Loading users" />
	{:else if users.isError}
		<ErrorMessage error={users.error} />
	{:else}
		<ul class="list">
			{#each users.data as u (u.id)}
				<li>
					<div class="who">
						<Text size="sm" as="span">{u.username}</Text>
						<Badge tone={u.role === 'admin' ? 'info' : 'neutral'}>{u.role === 'admin' ? 'Admin' : 'Requester'}</Badge>
					</div>
					<div class="controls">
					{#if u.role === 'requester'}
						<Checkbox
							label="Auto-approve"
							aria-label="Auto-approve {u.username}"
							checked={u.auto_approve}
							disabled={update.isPending}
							onchange={(e) => update.mutate({ id: u.id, input: { auto_approve: e.currentTarget.checked } })}
						/>
					{/if}
					{#if u.id !== me?.id}
						<Button size="sm" variant="ghost" aria-label="Reset password of {u.username}" onclick={() => (resetting = u)}>
							Reset password…
						</Button>
						<IconButton icon="trash" tone="danger" label="Delete {u.username}" onclick={() => (deleting = u)} />
					{/if}
					</div>
				</li>
			{/each}
		</ul>
	{/if}
</section>

<form class="block" aria-label="Add a user" onsubmit={add}>
	<Heading level={2}>Add a user</Heading>
	<FormField id="user-name" label="Username" error={fieldError(create.error, 'username')}>
		{#snippet children(a)}<Input {...a} autocomplete="off" autocapitalize="none" required bind:value={username} />{/snippet}
	</FormField>
	<FormField id="user-password" label="Password" hint="At least 8 characters" error={fieldError(create.error, 'password')}>
		{#snippet children(a)}<Input {...a} type="password" autocomplete="new-password" required minlength={8} bind:value={password} />{/snippet}
	</FormField>
	<FormField id="user-role" label="Role">
		{#snippet children(a)}
			<Select
				{...a}
				bind:value={role}
				options={[
					{ value: 'requester', label: 'Requester' },
					{ value: 'admin', label: 'Admin' }
				]}
			/>
		{/snippet}
	</FormField>
	{#if create.error && !fieldError(create.error, 'username') && !fieldError(create.error, 'password')}
		<ErrorMessage error={create.error} />
	{/if}
	<div><Button type="submit" variant="primary" loading={create.isPending}>Add user</Button></div>
</form>

<ConfirmDialog
	open={resetting !== null}
	title="Reset the password of {resetting?.username}?"
	confirmLabel="Reset password"
	busy={reset.isPending}
	onconfirm={() => resetting && reset.mutate({ id: resetting.id, input: { password: newPassword } }, { onSuccess: closeReset })}
	oncancel={closeReset}
>
	<FormField id="user-new-password" label="New password" hint="Signs them out everywhere." error={fieldError(reset.error, 'password')}>
		{#snippet children(a)}<Input {...a} type="password" autocomplete="new-password" bind:value={newPassword} />{/snippet}
	</FormField>
</ConfirmDialog>

<ConfirmDialog
	open={deleting !== null}
	title="Delete {deleting?.username}?"
	confirmLabel="Delete user"
	danger
	busy={remove.isPending}
	onconfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: closeDelete })}
	oncancel={closeDelete}
>
	<Text size="sm">Their requests are removed. Approved titles stay in the library.</Text>
	{#if remove.error}<ErrorMessage error={remove.error} />{/if}
</ConfirmDialog>

<style>
	.block {
		display: grid;
		gap: var(--space-3);
	}
	.list {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	/* Name on the left, controls on the right; on phones the controls drop below. */
	.list li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2) var(--space-4);
		min-height: 3.25rem;
		padding: var(--space-2) 0;
		border-bottom: 1px solid var(--color-hairline);
	}
	.who,
	.controls {
		display: flex;
		align-items: center;
		gap: var(--space-3);
	}
	.controls {
		flex-wrap: wrap;
		gap: var(--space-2);
	}
</style>
