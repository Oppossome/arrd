import { fireEvent, screen, waitFor } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { mockFetch, renderWithClient } from '../../../test/helpers';
import SeedingSettingsForm from './SeedingSettingsForm.svelte';

afterEach(() => vi.unstubAllGlobals());

describe('SeedingSettingsForm', () => {
	it('saves the limits, an emptied one as unlimited', async () => {
		let saved: unknown;
		mockFetch({
			'GET /api/v1/settings/seeding': () => Response.json({ ratio_limit: 0, time_limit_hours: 72, upload_limit_kb: 0 }),
			'PUT /api/v1/settings/seeding': (_url, init) => {
				saved = JSON.parse(init.body as string);
				return Response.json(saved);
			}
		});
		renderWithClient(SeedingSettingsForm, {});
		const time = await screen.findByLabelText('Time (hours)');
		expect(time).toHaveValue(72);
		await fireEvent.input(time, { target: { value: '' } });
		await fireEvent.input(screen.getByLabelText('Ratio'), { target: { value: '1.25' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Save seeding limits' }));
		await waitFor(() => expect(saved).toEqual({ ratio_limit: 1.25, time_limit_hours: 0, upload_limit_kb: 0 }));
	});
});
