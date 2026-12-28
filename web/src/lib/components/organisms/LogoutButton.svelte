<script lang="ts">
	import { goto } from '$app/navigation';
	import { Button, Icon } from '#lib/components/atoms/index.js';
	import { useMutation } from '#lib/api/query.js';

	/** quiet: blends into the navigation. */
	let { quiet = false }: { quiet?: boolean } = $props();
	const logout = useMutation('logout');
</script>

<Button
	variant={quiet ? 'ghost' : 'secondary'}
	loading={logout.isPending}
	onclick={() => logout.mutate(undefined, { onSuccess: () => void goto('/login') })}
>
	<Icon name="logout" size={16} />Log out
</Button>
