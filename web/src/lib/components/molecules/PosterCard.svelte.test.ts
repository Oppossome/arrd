import { render, screen } from '@testing-library/svelte';
import { describe, expect, it } from 'vitest';
import type { ItemDownload } from '#lib/domain/downloads.js';
import PosterCard from './PosterCard.svelte';

const base = { href: '/library/movies/1', title: 'Lantern Bay', year: 2021 };
const active = (over: Partial<Extract<ItemDownload, { kind: 'active' }>>): ItemDownload => ({
	kind: 'active',
	percent: 10,
	paused: false,
	importing: false,
	episodes: 0,
	...over
});
const bar = () => screen.getByRole('progressbar', { name: 'Lantern Bay download' });

describe('PosterCard', () => {
	it('shows no overlay without a download', () => {
		render(PosterCard, { props: base });
		expect(screen.queryByRole('progressbar')).toBeNull();
	});

	it('shows download progress over the poster', () => {
		render(PosterCard, { props: { ...base, download: active({ percent: 42.5 }) } });
		expect(bar()).toHaveAttribute('aria-valuenow', '42.5');
		expect(screen.getByText('42%')).toBeInTheDocument();
	});

	it('marks paused, importing and failed downloads', () => {
		const { unmount } = render(PosterCard, { props: { ...base, download: active({ paused: true }) } });
		expect(bar()).toBeInTheDocument();
		expect(screen.getByText('Paused at 10%')).toBeInTheDocument();
		unmount();

		const imp = render(PosterCard, { props: { ...base, download: active({ percent: 100, importing: true }) } });
		expect(screen.getByText('Importing')).toBeInTheDocument();
		imp.unmount();

		render(PosterCard, { props: { ...base, missing: 1, download: { kind: 'failed' } } });
		expect(screen.getByText('Failed')).toBeInTheDocument();
		expect(screen.queryByText('Missing')).toBeNull();
	});

	it('counts missing and downloading episodes', () => {
		render(PosterCard, { props: { ...base, missing: 3, download: active({ episodes: 2 }) } });
		expect(screen.getByText('3 missing')).toBeInTheDocument();
		expect(screen.getByText('2 episodes')).toBeInTheDocument();
	});
});
