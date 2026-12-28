import { render, screen, waitFor } from '@testing-library/svelte';
import { userEvent, type UserEvent } from '@testing-library/user-event';
import { createRawSnippet } from 'svelte';
import { describe, it, expect, vi } from 'vitest';
import Modal from '../Modal.svelte';

const body = createRawSnippet(() => ({ render: () => '<p>Modal body</p>' }));

function setup(props: Record<string, unknown> = {}) {
	const onClosed = vi.fn();
	const utils = render(Modal, {
		props: { open: true, title: 'Edit User', children: body, onClosed, ...props }
	});
	return { ...utils, onClosed, user: userEvent.setup() };
}

async function clickOutside(user: UserEvent) {
	// jsdom has no layout: the dialog is at 0,0 without a size, so any other point is outside
	await user.pointer({
		keys: '[MouseLeft]',
		target: document.querySelector('[data-dialog-overlay]')!,
		coords: { clientX: 10, clientY: 10 }
	});
	// Bits waits a moment before it treats a click as outside
	await new Promise((resolve) => setTimeout(resolve, 50));
}

describe('Modal', () => {
	it('renders a dialog named by its title with the body and description', async () => {
		setup({ description: 'Update the details below' });

		const dialog = await screen.findByRole('dialog', { name: 'Edit User' });
		expect(dialog).toHaveAccessibleDescription('Update the details below');
		expect(screen.getByText('Modal body')).toBeInTheDocument();
	});

	it('gives the icon-only close button an accessible name', async () => {
		setup({ closeLabel: 'Close user form' });
		expect(await screen.findByRole('button', { name: 'Close user form' })).toBeInTheDocument();
	});

	it('defaults the close button label', async () => {
		setup();
		expect(await screen.findByRole('button', { name: 'Close dialog' })).toBeInTheDocument();
	});

	it('reports onClosed after the close button closes it', async () => {
		const { user, onClosed } = setup();
		await user.click(await screen.findByRole('button', { name: 'Close dialog' }));

		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
		await waitFor(() => expect(onClosed).toHaveBeenCalledTimes(1));
	});

	it('reports onClosed when closed from code, not only from its own controls', async () => {
		const { rerender, onClosed } = setup();
		await screen.findByRole('dialog');
		await rerender({ open: false });

		await waitFor(() => expect(onClosed).toHaveBeenCalledTimes(1));
	});

	it('cannot be dismissed while its action runs', async () => {
		const { user, rerender, onClosed } = setup({ isSubmitting: true });
		await screen.findByRole('dialog');

		expect(screen.getByRole('button', { name: 'Close dialog' })).toBeDisabled();
		await user.keyboard('{Escape}');
		await clickOutside(user);
		expect(screen.getByRole('dialog')).toBeInTheDocument();
		expect(onClosed).not.toHaveBeenCalled();

		// The same click closes it once the action is done
		await rerender({ isSubmitting: false });
		await clickOutside(user);
		await waitFor(() => expect(onClosed).toHaveBeenCalledTimes(1));
	});

	// The rest of a double click must not repeat the action while the dialog fades out
	it('is inert from the moment it starts closing', async () => {
		const fade = Promise.withResolvers<void>();
		const animation = { finished: fade.promise } as unknown as Animation;
		const { rerender, onClosed } = setup();
		const dialog = await screen.findByRole('dialog');
		dialog.getAnimations = () => [animation];
		// jsdom does not know `inert`, so Svelte writes its value as text
		expect(dialog).toHaveAttribute('inert', 'false');

		await rerender({ open: false });
		expect(dialog).toHaveAttribute('inert', 'true');
		expect(onClosed).not.toHaveBeenCalled();

		fade.resolve();
		await waitFor(() => expect(onClosed).toHaveBeenCalledTimes(1));
	});

	it('reports onClosed after Escape', async () => {
		const { user, onClosed } = setup();
		await screen.findByRole('dialog');
		await user.keyboard('{Escape}');

		await waitFor(() => expect(onClosed).toHaveBeenCalledTimes(1));
	});
});
