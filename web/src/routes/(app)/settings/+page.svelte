<script lang="ts">
	import { page } from '$app/state';
	import {
		DownloadSettingsForm,
		GeneralSettingsForm,
		IndexerDefinitionsPanel,
		IndexersPanel,
		MediaServersPanel,
		NetworkSettingsForm,
		QualitySettingsForm,
		RootFoldersPanel,
		SeedingSettingsForm,
		VPNPanel
	} from '#lib/components/organisms/index.js';
	import { SettingsLayout } from '#lib/components/templates/index.js';

	const tabs = [
		{ key: 'general', label: 'General', description: 'Keys, password, log out' },
		{ key: 'network', label: 'Network', description: 'Access from other devices' },
		{ key: 'downloads', label: 'Downloads', description: 'Folders, import and seeding' },
		{ key: 'quality', label: 'Quality', description: 'Resolution and size limits' },
		{ key: 'folders', label: 'Folders', description: 'Where movies and shows live' },
		{ key: 'indexers', label: 'Indexers', description: 'Sites to search' },
		{ key: 'mediaservers', label: 'Media servers', description: 'Rescan after imports' },
		{ key: 'vpn', label: 'VPN', description: 'Tunnel status and provider' }
	] as const;
	type Tab = (typeof tabs)[number]['key'];

	const picked = $derived(tabs.find((t) => t.key === page.url.searchParams.get('tab'))?.key);
	const active = $derived<Tab>(picked ?? 'general');
</script>

<SettingsLayout
	sections={[...tabs]}
	{active}
	picked={picked !== undefined}
	href={(k) => (k ? `/settings?tab=${k}` : '/settings')}
>
	{#if active === 'general'}<GeneralSettingsForm />
	{:else if active === 'network'}<NetworkSettingsForm />
	{:else if active === 'downloads'}
		<DownloadSettingsForm />
		<SeedingSettingsForm />
	{:else if active === 'quality'}<QualitySettingsForm />
	{:else if active === 'folders'}<RootFoldersPanel />
	{:else if active === 'indexers'}
		<IndexerDefinitionsPanel />
		<IndexersPanel />
	{:else if active === 'mediaservers'}<MediaServersPanel />
	{:else}<VPNPanel />{/if}
</SettingsLayout>
