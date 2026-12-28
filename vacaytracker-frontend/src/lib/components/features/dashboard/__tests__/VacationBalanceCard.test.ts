import { render, screen } from '@testing-library/svelte';
import type { ComponentProps } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { mockBalance } from '#lib/__mocks__/balance.js';
import type { VacationRequest } from '#lib/types/index.js';
import TooltipHarness from '#lib/components/ui/__tests__/TooltipHarness.svelte';
import VacationBalanceCard from '../VacationBalanceCard.svelte';

function vacationOn(startDate: string, endDate: string): VacationRequest {
	return {
		id: '1',
		userId: 'u1',
		startDate,
		endDate,
		totalDays: 3,
		status: 'approved',
		createdAt: '2026-01-01T00:00:00Z',
		updatedAt: '2026-01-01T00:00:00Z'
	};
}

type Props = ComponentProps<typeof VacationBalanceCard>;

function renderCard(props: Props) {
	render(TooltipHarness, { props: { component: VacationBalanceCard, props: { ...props } } });
}

describe('VacationBalanceCard', () => {
	beforeEach(() => {
		vi.useFakeTimers({ toFake: ['Date'] });
		vi.setSystemTime(new Date(2026, 5, 10, 12)); // Noon on June 10, 2026
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	const row = (label: string) => screen.getByText(label).parentElement;

	it('shows where the days of the vacation year have gone', () => {
		renderCard({ balance: mockBalance({ total: 25, used: 5, upcoming: 3, pending: 2 }) });

		expect(screen.getByText('1 Jan 2026 – 31 Dec 2026')).toBeInTheDocument();
		expect(row('of 25 days')).toHaveTextContent('15');
		expect(row('days available')).toHaveTextContent('15');
		expect(row('days waiting for approval')).toHaveTextContent('2');
		expect(row('days upcoming')).toHaveTextContent('3');
		expect(row('days used')).toHaveTextContent('5');
		const ring = screen.getByText('of 25 days').closest('.relative')!;
		expect(ring.querySelectorAll('circle')).toHaveLength(5); // the background and four parts
	});

	it('leaves out what there is none of', () => {
		renderCard({ balance: mockBalance() });

		expect(row('days available')).toHaveTextContent('25');
		for (const label of ['days waiting for approval', 'days upcoming', 'days used']) {
			expect(screen.queryByText(label)).not.toBeInTheDocument();
		}
	});

	it('also shows the next vacation year', () => {
		const nextBalance = mockBalance({ from: '2027-01-01', to: '2027-12-31', upcoming: 4 });
		renderCard({ balance: mockBalance({ used: 25 }), nextBalance });

		expect(screen.getByText('From 1 Jan 2027: 21 of 25 days available')).toBeInTheDocument();
	});

	it.each([
		[25, 0],
		[20, -5]
	])('survives a balance of which nothing is left (total %i)', (total, available) => {
		renderCard({ balance: mockBalance({ total, used: 25 }) });

		expect(row('days available')).toHaveTextContent(String(available));
		expect(screen.getByText('All adventured out this year!')).toBeInTheDocument();
	});

	it('counts down to the next vacation', () => {
		const nextVacation = vacationOn('2026-06-15', '2026-06-17');
		renderCard({ balance: mockBalance({ upcoming: 3 }), nextVacation });

		expect(screen.getByText('Next escape: Jun 15-17')).toBeInTheDocument();
		expect(screen.getByText('(5 days)')).toBeInTheDocument();
	});

	it('names an ongoing vacation the current one', () => {
		const nextVacation = vacationOn('2026-06-08', '2026-06-12');
		renderCard({ balance: mockBalance({ used: 3 }), nextVacation });

		expect(screen.getByText('Current escape: Jun 8-12')).toBeInTheDocument();
		expect(screen.getByText('Enjoy your time off!')).toBeInTheDocument();
	});
});
