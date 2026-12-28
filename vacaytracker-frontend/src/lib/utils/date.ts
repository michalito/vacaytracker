// Date utility types
export interface CalendarDay {
	date: Date;
	dateString: string; // YYYY-MM-DD format
	dayOfMonth: number;
	dayOfWeek: number; // 0=Monday, 6=Sunday (EU week)
	isCurrentMonth: boolean;
	isWeekend: boolean;
}

// Parse YYYY-MM-DD string to Date
export function parseISODate(dateString: string): Date {
	const [year, month, day] = dateString.split('-').map(Number);
	return new Date(year, month - 1, day);
}

// Format Date to YYYY-MM-DD string
export function formatDateISO(date: Date): string {
	const year = date.getFullYear();
	const month = String(date.getMonth() + 1).padStart(2, '0');
	const day = String(date.getDate()).padStart(2, '0');
	return `${year}-${month}-${day}`;
}

/**
 * Numbers the quarters of an hour. A day begins with one of them in every time zone, also where the
 * server is.
 */
export function quarterHour(time: number): number {
	return Math.floor(time / (15 * 60 * 1000));
}

// Format "December 2025"
export function formatMonthYear(date: Date, locale = 'en-US'): string {
	return date.toLocaleDateString(locale, { month: 'long', year: 'numeric' });
}

// Format "Dec 1 - Dec 7, 2025"
export function formatWeekRange(startDate: Date, locale = 'en-US'): string {
	const endDate = addDays(startDate, 6);
	const startMonth = startDate.toLocaleDateString(locale, { month: 'short' });
	const endMonth = endDate.toLocaleDateString(locale, { month: 'short' });
	const startDay = startDate.getDate();
	const endDay = endDate.getDate();
	const year = endDate.getFullYear();

	if (startMonth === endMonth) {
		return `${startMonth} ${startDay} - ${endDay}, ${year}`;
	}
	return `${startMonth} ${startDay} - ${endMonth} ${endDay}, ${year}`;
}

// Add days to a date
export function addDays(date: Date, days: number): Date {
	const result = new Date(date);
	result.setDate(result.getDate() + days);
	return result;
}

// Add weeks to a date
export function addWeeks(date: Date, weeks: number): Date {
	return addDays(date, weeks * 7);
}

// Add months to a date. January 31 plus a month is the last day of February, not a day in March.
export function addMonths(date: Date, months: number): Date {
	const result = new Date(date);
	result.setMonth(result.getMonth() + months);
	if (result.getDate() !== date.getDate()) result.setDate(0);
	return result;
}

/**
 * Group date-ranged items (e.g. vacations) by the calendar days they cover.
 * ISO date strings compare correctly as plain strings, so no Date parsing or timezone is involved.
 * @returns dateString (YYYY-MM-DD) -> items, only for days with at least one item
 */
export function groupByDay<T extends { startDate: string; endDate: string }>(
	days: CalendarDay[],
	items: T[]
): Map<string, T[]> {
	return new Map(
		days
			.map((day) => {
				const dayItems = items.filter(
					(item) => item.startDate <= day.dateString && day.dateString <= item.endDate
				);
				return [day.dateString, dayItems] as const;
			})
			.filter(([, dayItems]) => dayItems.length > 0)
	);
}

// Get Monday of the week containing the given date (EU standard: week starts Monday)
export function getMonday(date: Date): Date {
	const d = new Date(date);
	const day = d.getDay();
	// Sunday is 0, so we need to go back 6 days; otherwise go back (day - 1) days
	const diff = day === 0 ? -6 : 1 - day;
	d.setDate(d.getDate() + diff);
	return d;
}

// Create a CalendarDay object
function createCalendarDay(date: Date, currentMonth: number): CalendarDay {
	const dayOfWeek = date.getDay();
	// Convert Sunday=0..Saturday=6 to Monday=0..Sunday=6
	const euDayOfWeek = dayOfWeek === 0 ? 6 : dayOfWeek - 1;

	return {
		date: new Date(date),
		dateString: formatDateISO(date),
		dayOfMonth: date.getDate(),
		dayOfWeek: euDayOfWeek,
		isCurrentMonth: date.getMonth() === currentMonth,
		isWeekend: euDayOfWeek >= 5 // Saturday=5, Sunday=6
	};
}

// Get 7 days for week view (Monday-Sunday)
export function getWeekDays(date: Date): CalendarDay[] {
	const monday = getMonday(date);
	const currentMonth = date.getMonth();
	const days: CalendarDay[] = [];

	for (let i = 0; i < 7; i++) {
		const d = addDays(monday, i);
		days.push(createCalendarDay(d, currentMonth));
	}

	return days;
}

// Get 42 days (6 weeks) for month view, starting from Monday
export function getCalendarGridDays(year: number, month: number): CalendarDay[] {
	// First day of the month
	const firstOfMonth = new Date(year, month - 1, 1);
	// Find the Monday of the week containing the first day
	const monday = getMonday(firstOfMonth);

	const days: CalendarDay[] = [];
	const currentMonth = month - 1; // 0-indexed for comparison

	for (let i = 0; i < 42; i++) {
		const d = addDays(monday, i);
		days.push(createCalendarDay(d, currentMonth));
	}

	return days;
}

/** The months that the days from start to end fall in. */
export function getMonthsBetween(start: Date, end: Date): { month: number; year: number }[] {
	const months: { month: number; year: number }[] = [];
	let first = new Date(start.getFullYear(), start.getMonth(), 1);
	while (first <= end) {
		months.push({ month: first.getMonth() + 1, year: first.getFullYear() });
		first = addMonths(first, 1);
	}
	return months;
}

// ============================================
// UI Display Formatting Functions
// ============================================

/**
 * A YYYY-MM-DD string is a calendar day and is read as local time: `new Date` would read it as
 * UTC midnight, which is the previous day west of UTC. Timestamps are read as they are.
 */
function toDisplayDate(dateStr: string): Date {
	return /^\d{4}-\d{2}-\d{2}$/.test(dateStr) ? parseISODate(dateStr) : new Date(dateStr);
}

/**
 * Format date string to short display format: "15 Jan"
 * @param dateStr - ISO date string (YYYY-MM-DD) or any valid date string
 * @param locale - Locale for formatting (default: 'en-GB')
 */
export function formatDateShort(dateStr: string, locale = 'en-GB'): string {
	return toDisplayDate(dateStr).toLocaleDateString(locale, {
		day: 'numeric',
		month: 'short'
	});
}

/**
 * Format date string to medium display format: "15 Jan 2025"
 * @param dateStr - ISO date string (YYYY-MM-DD) or any valid date string
 * @param locale - Locale for formatting (default: 'en-GB')
 */
export function formatDateMedium(dateStr: string, locale = 'en-GB'): string {
	return toDisplayDate(dateStr).toLocaleDateString(locale, {
		day: 'numeric',
		month: 'short',
		year: 'numeric'
	});
}

/**
 * Format date string to long display format: "15 January 2025"
 * @param dateStr - ISO date string (YYYY-MM-DD) or any valid date string
 * @param locale - Locale for formatting (default: 'en-GB')
 */
export function formatDateLong(dateStr: string | undefined, locale = 'en-GB'): string {
	if (!dateStr) return 'Not set';
	return toDisplayDate(dateStr).toLocaleDateString(locale, {
		day: 'numeric',
		month: 'long',
		year: 'numeric'
	});
}

/**
 * Format date range to display format: "15 Jan - 20 Jan"
 * @param startDate - Start date string
 * @param endDate - End date string
 * @param locale - Locale for formatting (default: 'en-GB')
 */
export function formatDateRangeShort(startDate: string, endDate: string, locale = 'en-GB'): string {
	const startStr = formatDateShort(startDate, locale);
	const endStr = formatDateShort(endDate, locale);
	return `${startStr} - ${endStr}`;
}

// ============================================
// @internationalized/date Integration
// ============================================

import type { DateValue } from '@internationalized/date';
import { toCalendarDate } from '@internationalized/date';

// ============================================
// Vacation Status Utilities
// ============================================

// These take "today" as an argument: components pass `clock.today`, which keeps them up to date.

/**
 * Check if a vacation is ongoing on a day; the first and the last day count
 * @param vacation - Vacation with ISO dates (YYYY-MM-DD)
 * @param today - ISO date string (YYYY-MM-DD)
 */
export function isOngoing(
	vacation: { startDate: string; endDate: string },
	today: string
): boolean {
	return vacation.startDate <= today && vacation.endDate >= today;
}

const MS_PER_DAY = 24 * 60 * 60 * 1000;

/**
 * Whole calendar days from one ISO date (YYYY-MM-DD) to another, negative if `to` is earlier.
 * Both are read as UTC, where every day has 24 hours, so clock changes in between don't matter.
 */
export function daysBetween(from: string, to: string): number {
	return (Date.parse(to) - Date.parse(from)) / MS_PER_DAY;
}

/**
 * Convert @internationalized/date DateValue to API format (DD/MM/YYYY)
 * @param dateValue - DateValue from Bits UI date picker
 */
export function dateValueToApiFormat(dateValue: DateValue): string {
	const day = String(dateValue.day).padStart(2, '0');
	const month = String(dateValue.month).padStart(2, '0');
	return `${day}/${month}/${dateValue.year}`;
}

/**
 * Weekdays excluded by default (0 = Sunday, 6 = Saturday).
 * Matches DefaultWeekendPolicy in the API.
 */
export const DEFAULT_EXCLUDED_DAYS: readonly number[] = [0, 6];

/**
 * Day of week for a DateValue (0 = Sunday ... 6 = Saturday).
 * Computed in UTC so the result never depends on the browser's timezone or DST.
 */
export function getWeekday(date: DateValue): number {
	return toCalendarDate(date).toDate('UTC').getUTCDay();
}

/**
 * Whether a date is excluded from business days under the weekend policy.
 * Mirrors WeekendPolicy.IsDayExcluded in the API.
 */
export function isExcludedDay(
	date: DateValue,
	excludeWeekends: boolean = true,
	excludedDays: readonly number[] = DEFAULT_EXCLUDED_DAYS
): boolean {
	return excludeWeekends && excludedDays.includes(getWeekday(date));
}

/**
 * Calculate business days between two DateValue dates (inclusive).
 * Mirrors calculateBusinessDays in the API so the preview matches what the server stores.
 * @param start - Start date
 * @param end - End date
 * @param excludeWeekends - Whether the weekend policy applies (default: true)
 * @param excludedDays - Weekdays to skip when the policy applies (default: Saturday and Sunday)
 */
export function calculateBusinessDays(
	start: DateValue,
	end: DateValue,
	excludeWeekends: boolean = true,
	excludedDays: readonly number[] = DEFAULT_EXCLUDED_DAYS
): number {
	let days = 0;

	for (let current = start; current.compare(end) <= 0; current = current.add({ days: 1 })) {
		if (!isExcludedDay(current, excludeWeekends, excludedDays)) {
			days++;
		}
	}

	return days;
}
