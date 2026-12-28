import { render, screen } from '@testing-library/svelte';
import { createRawSnippet } from 'svelte';
import { describe, expect, it } from 'vitest';
import LockableFields from '../LockableFields.svelte';

const children = createRawSnippet(() => ({
	render: () => '<div><input aria-label="Name" /><input aria-label="Email" /></div>'
}));
const setup = () => render(LockableFields, { props: { locked: false, children } });

describe('LockableFields', () => {
	it('disables its fields while it is locked and gives the focus back afterwards', async () => {
		const { rerender } = setup();
		const name = screen.getByLabelText('Name');
		name.focus();

		await rerender({ locked: true });
		expect(name).toBeDisabled();
		// Browsers take the focus away from a disabled field, jsdom does not
		const other = document.body.appendChild(document.createElement('button'));
		other.focus();
		other.remove();
		expect(document.body).toHaveFocus();

		await rerender({ locked: false });
		expect(name).toBeEnabled();
		expect(name).toHaveFocus();
	});

	it('leaves the focus alone if the user has moved on', async () => {
		const { rerender } = setup();
		const link = document.body.appendChild(document.createElement('button'));
		screen.getByLabelText('Name').focus();

		await rerender({ locked: true });
		link.focus();
		await rerender({ locked: false });

		expect(link).toHaveFocus();
		link.remove();
	});
});
