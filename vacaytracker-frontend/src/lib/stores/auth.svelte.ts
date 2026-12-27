import { authApi } from '#lib/api/auth.js';
import { onSessionEnd } from '#lib/api/client.js';
import { restartAtLogin } from '#lib/utils/restart.js';
import type { User } from '#lib/types/index.js';

function createAuthStore() {
	let user = $state<User | null>(null);
	let isLoading = $state(true);
	/** Why the session could not be restored although there is a token for it */
	let error = $state<string | null>(null);

	const isAuthenticated = $derived(user !== null);
	const isAdmin = $derived(user?.role === 'admin');
	const isEmployee = $derived(user?.role === 'employee');

	onSessionEnd(() => {
		// While the session is being restored there is nothing to clean up
		if (user) restartAtLogin();
	});

	/** Restores the session after a page load */
	async function initialize(): Promise<void> {
		error = null;
		if (!localStorage.getItem('auth_token')) {
			isLoading = false;
			return;
		}

		isLoading = true;
		try {
			user = await authApi.me();
		} catch (e) {
			// The client has removed a refused token. After any other failure it may still be good.
			if (localStorage.getItem('auth_token')) {
				error = e instanceof Error ? e.message : 'Unknown error';
			}
		} finally {
			isLoading = false;
		}
	}

	async function login(email: string, password: string): Promise<void> {
		const response = await authApi.login(email, password);
		user = response.user;
	}

	function logout(): void {
		authApi.logout();
		restartAtLogin();
	}

	function updateUser(updates: Partial<User>): void {
		if (user) {
			user = { ...user, ...updates };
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
		updateUser
	};
}

export const auth = createAuthStore();
