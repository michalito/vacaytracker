import type { ApiError, SeenBalance } from '#lib/types/index.js';

const API_BASE = '/api';

export class ApiException extends Error {
	constructor(
		public code: string,
		message: string,
		public status: number,
		public details?: Record<string, unknown>
	) {
		super(message);
		this.name = 'ApiException';
	}
}

/** The server refused because of its current state, so the data shown here is probably out of date */
export function isStateConflict(error: unknown): boolean {
	return error instanceof ApiException && [404, 409, 422].includes(error.status);
}

/** The current balance, if the server refused to replace one that has changed in the meantime */
export function getChangedBalance(error: unknown): SeenBalance | undefined {
	if (!(error instanceof ApiException) || error.code !== 'BALANCE_CHANGED') return undefined;
	return error.details as SeenBalance;
}

function getAuthToken(): string | null {
	if (typeof window === 'undefined') return null;
	return localStorage.getItem('auth_token');
}

export function setAuthToken(token: string): void {
	localStorage.setItem('auth_token', token);
}

export function clearAuthToken(): void {
	localStorage.removeItem('auth_token');
}

let sessionEnded: () => void = () => {};

/** Sets what happens when the server no longer accepts the token of a request */
export function onSessionEnd(handler: () => void): void {
	sessionEnded = handler;
}

let replacement: Promise<void> | null = null;

/**
 * Takes the new token from the answer. The server already refuses the old one before the answer
 * arrives, so until then a refusal does not end the session.
 */
export async function replaceAuthToken(answer: Promise<{ token: string }>): Promise<void> {
	replacement = answer.then(({ token }) => setAuthToken(token));
	try {
		await replacement;
	} finally {
		replacement = null;
	}
}

/**
 * Forgets a token the server refused. Requests overlap: only the first refusal of a token
 * counts, and none does once another token has taken its place.
 */
async function endSession(refusedToken: string | null): Promise<void> {
	if (replacement) await replacement.catch(() => {});
	if (getAuthToken() !== refusedToken) return;
	clearAuthToken();
	sessionEnded();
}

export async function request<T>(endpoint: string, options: RequestInit = {}): Promise<T> {
	const token = getAuthToken();

	const headers: HeadersInit = {
		'Content-Type': 'application/json',
		...options.headers
	};

	if (token) {
		(headers as Record<string, string>)['Authorization'] = `Bearer ${token}`;
	}

	const response = await fetch(`${API_BASE}${endpoint}`, {
		...options,
		headers
	});

	if (!response.ok) {
		let error: ApiError;
		try {
			error = await response.json();
		} catch {
			error = {
				code: 'UNKNOWN_ERROR',
				message: 'An unknown error occurred'
			};
		}
		if (error.code.startsWith('AUTH_TOKEN_')) endSession(token);
		throw new ApiException(error.code, error.message, response.status, error.details);
	}

	// Handle 204 No Content
	if (response.status === 204) {
		return undefined as T;
	}

	return response.json();
}
