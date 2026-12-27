import { render, screen } from '@testing-library/svelte';
import type { ComponentProps } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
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

	it('shows the balance as it is, without subtracting vacations again', () => {
		renderCard({ available: 12, used: 5, upcoming: 3 });

		expect(screen.getByText('days left').parentElement).toHaveTextContent('12');
		expect(screen.getByText('days available').parentElement).toHaveTextContent('12');
		expect(screen.getByText('days upcoming').parentElement).toHaveTextContent('3');
		expect(screen.getByText('days used this year').parentElement).toHaveTextContent('5');
	});

	it.each([0, -5])('survives a balance of %i', (available) => {
		renderCard({ available, used: 0, upcoming: 0 });

		expect(screen.getByText('days available').parentElement).toHaveTextContent(String(available));
		expect(screen.getByText('All adventured out this year!')).toBeInTheDocument();
	});

	it('counts down to the next vacation', () => {
		const nextVacation = vacationOn('2026-06-15', '2026-06-17');
		renderCard({ available: 12, used: 0, upcoming: 3, nextVacation });

		expect(screen.getByText('Next escape: Jun 15-17')).toBeInTheDocument();
		expect(screen.getByText('(5 days)')).toBeInTheDocument();
	});

	it('names an ongoing vacation the current one', () => {
		const nextVacation = vacationOn('2026-06-08', '2026-06-12');
		renderCard({ available: 12, used: 3, upcoming: 0, nextVacation });

		expect(screen.getByText('Current escape: Jun 8-12')).toBeInTheDocument();
		expect(screen.getByText('Enjoy your time off!')).toBeInTheDocument();
	});
});
