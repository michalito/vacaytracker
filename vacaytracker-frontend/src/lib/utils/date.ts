// Date utility types
export interface DateRange {
	start: Date;
	end: Date;
}

export interface CalendarDay {
	date: Date;
	dateString: string; // YYYY-MM-DD format
	dayOfMonth: number;
	dayOfWeek: number; // 0=Monday, 6=Sunday (EU week)
	isToday: boolean;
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

// Add months to a date
export function addMonths(date: Date, months: number): Date {
	const result = new Date(date);
	result.setMonth(result.getMonth() + months);
	return result;
}

// Check if two dates are the same day
export function isSameDay(a: Date, b: Date): boolean {
	return (
		a.getFullYear() === b.getFullYear() &&
		a.getMonth() === b.getMonth() &&
		a.getDate() === b.getDate()
	);
}

// Check if a date is within a range (inclusive)
export function isDateInRange(date: Date, start: Date, end: Date): boolean {
	const d = new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime();
	const s = new Date(start.getFullYear(), start.getMonth(), start.getDate()).getTime();
	const e = new Date(end.getFullYear(), end.getMonth(), end.getDate()).getTime();
	return d >= s && d <= e;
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
	const today = new Date();
	const dayOfWeek = date.getDay();
	// Convert Sunday=0..Saturday=6 to Monday=0..Sunday=6
	const euDayOfWeek = dayOfWeek === 0 ? 6 : dayOfWeek - 1;

	return {
		date: new Date(date),
		dateString: formatDateISO(date),
		dayOfMonth: date.getDate(),
		dayOfWeek: euDayOfWeek,
		isToday: isSameDay(date, today),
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

// Get week boundaries (Monday to Sunday)
export function getWeekBoundaries(date: Date): DateRange {
	const monday = getMonday(date);
	const sunday = addDays(monday, 6);
	return { start: monday, end: sunday };
}

// Get month boundaries
export function getMonthBoundaries(year: number, month: number): DateRange {
	const start = new Date(year, month - 1, 1);
	const end = new Date(year, month, 0); // Last day of month
	return { start, end };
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

// Get ISO week number (EU standard)
export function getWeekNumber(date: Date): number {
	const d = new Date(Date.UTC(date.getFullYear(), date.getMonth(), date.getDate()));
	const dayNum = d.getUTCDay() || 7;
	d.setUTCDate(d.getUTCDate() + 4 - dayNum);
	const yearStart = new Date(Date.UTC(d.getUTCFullYear(), 0, 1));
	return Math.ceil(((d.getTime() - yearStart.getTime()) / 86400000 + 1) / 7);
}

// Get the months needed for a week view (handles month boundaries)
export function getMonthsForWeek(date: Date): { month: number; year: number }[] {
	const { start, end } = getWeekBoundaries(date);
	const months: { month: number; year: number }[] = [];

	const startMonth = start.getMonth() + 1;
	const startYear = start.getFullYear();
	months.push({ month: startMonth, year: startYear });

	const endMonth = end.getMonth() + 1;
	const endYear = end.getFullYear();

	if (startMonth !== endMonth || startYear !== endYear) {
		months.push({ month: endMonth, year: endYear });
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

/**
 * Convert HTML date input (YYYY-MM-DD) to EU API format (DD/MM/YYYY)
 * @param dateStr - Date in YYYY-MM-DD format (from HTML date input)
 */
export function toApiDateFormat(dateStr: string): string {
	const [year, month, day] = dateStr.split('-');
	return `${day}/${month}/${year}`;
}

/**
 * Convert EU format (DD/MM/YYYY) to ISO format (YYYY-MM-DD)
 * @param dateStr - Date in DD/MM/YYYY format
 */
export function fromApiDateFormat(dateStr: string): string {
	const [day, month, year] = dateStr.split('/');
	return `${year}-${month.padStart(2, '0')}-${day.padStart(2, '0')}`;
}

// ============================================
// @internationalized/date Integration
// ============================================

import type { DateValue } from '@internationalized/date';
import { toCalendarDate } from '@internationalized/date';

// ============================================
// Vacation Status Utilities
// ============================================

/**
 * Check if a vacation is currently ongoing (today is within the date range)
 * @param startDate - ISO date string (YYYY-MM-DD)
 * @param endDate - ISO date string (YYYY-MM-DD)
 */
export function isCurrentlyOngoing(startDate: string, endDate: string): boolean {
	const today = formatDateISO(new Date());
	return startDate <= today && endDate >= today;
}

const MS_PER_DAY = 24 * 60 * 60 * 1000;

/**
 * Whole calendar days from `from` to `to`, ignoring time of day.
 * Uses the UTC date parts so a DST change in between (a 23- or 25-hour day) cannot
 * turn the count into a fraction that rounds the wrong way.
 */
export function calendarDaysBetween(from: Date, to: Date): number {
	const start = Date.UTC(from.getFullYear(), from.getMonth(), from.getDate());
	const end = Date.UTC(to.getFullYear(), to.getMonth(), to.getDate());
	return Math.round((end - start) / MS_PER_DAY);
}

/**
 * Get the number of days until a vacation ends
 * @param endDate - ISO date string (YYYY-MM-DD)
 * @returns Number of days (0 if ending today, negative if already ended)
 */
export function getDaysUntilEnd(endDate: string): number {
	return calendarDaysBetween(new Date(), parseISODate(endDate));
}

/**
 * Get the number of days until a vacation starts
 * @param startDate - ISO date string (YYYY-MM-DD)
 * @returns Number of days (0 if starting today, negative if already started)
 */
export function getDaysUntilStart(startDate: string): number {
	return calendarDaysBetween(new Date(), parseISODate(startDate));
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
 * Convert @internationalized/date DateValue to ISO format (YYYY-MM-DD)
 * @param dateValue - DateValue from Bits UI date picker
 */
export function dateValueToISO(dateValue: DateValue): string {
	return dateValue.toString(); // DateValue.toString() returns YYYY-MM-DD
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
