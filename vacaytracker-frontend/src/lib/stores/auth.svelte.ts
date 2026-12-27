import { authApi } from '#lib/api/auth.js';
import type { User } from '#lib/types/index.js';
import { createSequence } from '#lib/utils/sequence.js';

function createAuthStore() {
	let user = $state<User | null>(null);
	let isLoading = $state(true);
	let error = $state<string | null>(null);

	const balanceSequence = createSequence();

	const isAuthenticated = $derived(user !== null);
	const isAdmin = $derived(user?.role === 'admin');
	const isEmployee = $derived(user?.role === 'employee');

	async function initialize(): Promise<void> {
		if (typeof window === 'undefined') return;

		const token = localStorage.getItem('auth_token');
		if (!token) {
			isLoading = false;
			return;
		}

		try {
			user = await authApi.me();
		} catch {
			localStorage.removeItem('auth_token');
			user = null;
		} finally {
			isLoading = false;
		}
	}

	async function login(email: string, password: string): Promise<void> {
		error = null;
		isLoading = true;

		try {
			const response = await authApi.login(email, password);
			user = response.user;
		} catch (e) {
			error = e instanceof Error ? e.message : 'Login failed';
			throw e;
		} finally {
			isLoading = false;
		}
	}

	function logout(): void {
		authApi.logout();
		user = null;
	}

	function updateUser(updates: Partial<User>): void {
		if (!user) return;
		user = { ...user, ...updates };
		if (updates.vacationBalance !== undefined) balanceSequence.next();
	}

	// The balance changes on the server when a request is reviewed; the rest of the user does not
	async function refreshBalance(): Promise<void> {
		const isLatest = balanceSequence.next();
		try {
			const { vacationBalance } = await authApi.me();
			if (isLatest()) updateUser({ vacationBalance });
		} catch (e) {
			if (isLatest()) throw e;
		}
	}

	return {
		get user() {
			return user;
		},
		get isAuthenticated() {
			return isAuthenticated;
		},
		get isAdmin() {
			return isAdmin;
		},
		get isEmployee() {
			return isEmployee;
		},
		get isLoading() {
			return isLoading;
		},
		get error() {
			return error;
		},
		initialize,
		login,
		logout,
		updateUser,
		refreshBalance
	};
}

export const auth = createAuthStore();
