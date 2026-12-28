import { render, screen } from '@testing-library/svelte';
import { describe, expect, it, vi } from 'vitest';
import { mockYear } from '#lib/__mocks__/balance.js';
import type { ManagedUser } from '#lib/types/index.js';

vi.mock('#lib/api/admin.js', () => ({ adminApi: { listUsers: vi.fn() } }));

import { adminApi } from '#lib/api/admin.js';
import { admin } from '#lib/stores/admin.svelte.js';
import AdminSection from '../AdminSection.svelte';

describe('AdminSection', () => {
	it('only shows the size of the crew when it is known', async () => {
		vi.spyOn(console, 'error').mockImplementation(() => {});
		vi.mocked(adminApi.listUsers).mockRejectedValueOnce(new Error('offline'));
		await admin.fetchUsers({ limit: 1 });
		render(AdminSection);
		const crew = screen.getByText('Total Crew').parentElement;
		expect(crew).toHaveTextContent('–');

		vi.mocked(adminApi.listUsers).mockResolvedValueOnce({
			users: [{ id: 'u1', name: 'Captain' } as ManagedUser],
			pagination: { page: 1, limit: 1, total: 23, totalPages: 23 },
			vacationYear: mockYear,
			totalBalance: 460
		});
		await admin.refreshUsers();
		await expect.poll(() => crew).toHaveTextContent('23');
	});
});
