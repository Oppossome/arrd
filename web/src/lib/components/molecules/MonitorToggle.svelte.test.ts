import { fireEvent, render, screen } from '@testing-library/svelte';
import { describe, expect, it, vi } from 'vitest';
import MonitorToggle from './MonitorToggle.svelte';

describe('MonitorToggle', () => {
	it('renders a bare icon button by default', () => {
		render(MonitorToggle, { monitored: true, what: 'this movie', onchange: vi.fn() });
		expect(screen.getByRole('button', { name: 'Monitor this movie', pressed: true })).toBeInTheDocument();
		expect(screen.queryByText('Monitored')).not.toBeInTheDocument();
	});

	it('with showLabel, says the state and toggles once when the caption is clicked', async () => {
		const onchange = vi.fn();
		render(MonitorToggle, { monitored: false, what: 'this movie', showLabel: true, onchange });

		expect(screen.getByRole('button', { name: 'Monitor this movie', pressed: false })).toBeInTheDocument();
		await fireEvent.click(screen.getByText('Monitor'));
		expect(onchange).toHaveBeenCalledExactlyOnceWith(true);
	});

	it('asks to stop when it is on', async () => {
		const onchange = vi.fn();
		render(MonitorToggle, { monitored: true, what: 'this movie', showLabel: true, onchange });

		expect(screen.getByText('Monitored')).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('button'));
		expect(onchange).toHaveBeenCalledExactlyOnceWith(false);
	});
});
