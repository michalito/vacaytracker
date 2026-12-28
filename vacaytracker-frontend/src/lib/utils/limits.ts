// Limits the API enforces (vacaytracker-api/internal/dto/request.go), checked in forms first

export const MAX_REASON_LENGTH = 200;
export const MAX_VACATION_BALANCE = 365;
const MIN_PASSWORD_LENGTH = 8;
const MAX_PASSWORD_BYTES = 72;

/** What is wrong with a new password. Signing in takes older ones that are shorter. */
export function getPasswordError(password: string): string | undefined {
	// Counted like the API does: an emoji is one character, but several bytes
	if ([...password].length < MIN_PASSWORD_LENGTH) {
		return `Password must be at least ${MIN_PASSWORD_LENGTH} characters`;
	}
	if (new TextEncoder().encode(password).length > MAX_PASSWORD_BYTES) {
		return 'Password is too long';
	}
}

export const INVALID_BALANCE_MESSAGE = `Enter a whole number between 0 and ${MAX_VACATION_BALANCE}`;

/** Number inputs bind an empty field as null or undefined, hence `unknown` */
export function isValidBalance(value: unknown): value is number {
	return Number.isInteger(value) && Number(value) >= 0 && Number(value) <= MAX_VACATION_BALANCE;
}
