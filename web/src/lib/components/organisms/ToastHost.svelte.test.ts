import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, describe, expect, it } from 'vitest';
import { toasts } from '#lib/stores/toast.svelte.js';
import ToastHost from './ToastHost.svelte';

afterEach(() => {
	toasts.items = [];
	document.querySelectorAll('dialog').forEach((d) => d.remove());
});

function openDialog(parent: Element = document.body): HTMLDialogElement {
	const dialog = document.createElement('dialog');
	dialog.setAttribute('open', '');
	parent.append(dialog);
	return dialog;
}

describe('ToastHost', () => {
	it('shows toasts inside the innermost open dialog, and outside once it closes', async () => {
		const { container } = render(ToastHost);
		toasts.push('error', 'Something failed', 0);
		const toast = await screen.findByRole('alert');
		expect(container).toContainElement(toast);

		const outer = openDialog();
		await waitFor(() => expect(outer).toContainElement(toast));
		const inner = openDialog(outer);
		await waitFor(() => expect(inner).toContainElement(toast));

		inner.removeAttribute('open');
		await waitFor(() => expect(inner).not.toContainElement(toast));
		expect(outer).toContainElement(toast);

		// A dialog that disappears does not take the toasts with it.
		outer.remove();
		await waitFor(() => expect(container).toContainElement(toast));
		await fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }));
		expect(screen.queryByRole('alert')).not.toBeInTheDocument();
	});
});
