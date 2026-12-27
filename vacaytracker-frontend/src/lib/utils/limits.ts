// Limits the API enforces (vacaytracker-api/internal/dto/request.go), checked in forms first

export const MAX_REASON_LENGTH = 200;
export const MAX_VACATION_BALANCE = 365;

export const INVALID_BALANCE_MESSAGE = `Enter a whole number between 0 and ${MAX_VACATION_BALANCE}`;

/** Number inputs bind an empty field as null or undefined, hence `unknown` */
export function isValidBalance(value: unknown): value is number {
	return Number.isInteger(value) && Number(value) >= 0 && Number(value) <= MAX_VACATION_BALANCE;
}
