import { describe, it, expect, beforeEach, vi } from 'vitest';
import type { User, LoginResponse } from '#lib/types/index.js';

// Mock the API module -- this persists across resetModules because vi.mock is hoisted
vi.mock('#lib/api/auth.js', () => ({
	authApi: {
		login: vi.fn(),
		logout: vi.fn(),
		me: vi.fn(),
		changePassword: vi.fn(),
		updateEmailPreferences: vi.fn()
	}
}));

vi.mock('#lib/api/client.js', () => ({ onSessionEnd: vi.fn() }));
vi.mock('#lib/utils/restart.js', () => ({ restartAtLogin: vi.fn() }));

const mockUser: User = {
	id: '1',
	email: 'test@example.com',
	name: 'Test User',
	role: 'employee',
	vacationBalance: 20,
	emailPreferences: {
		vacationUpdates: true,
		weeklyDigest: true,
		teamNotifications: true
	}
};

const mockAdmin: User = {
	...mockUser,
	id: '2',
	email: 'admin@example.com',
	name: 'Admin User',
	role: 'admin'
};

describe('auth store', () => {
	let auth: (typeof import('#lib/stores/auth.svelte.js'))['auth'];
	let authApi: (typeof import('#lib/api/auth.js'))['authApi'];
	let restartAtLogin: (typeof import('#lib/utils/restart.js'))['restartAtLogin'];
	/** What the API client does when the server refuses the token */
	let refuseToken: () => void;

	beforeEach(async () => {
		vi.resetModules();
		vi.clearAllMocks();
		localStorage.clear();

		const storeModule = await import('#lib/stores/auth.svelte.js');
		const apiModule = await import('#lib/api/auth.js');
		auth = storeModule.auth;
		authApi = apiModule.authApi;
		restartAtLogin = (await import('#lib/utils/restart.js')).restartAtLogin;
		const { onSessionEnd } = await import('#lib/api/client.js');
		refuseToken = () => {
			localStorage.removeItem('auth_token');
			vi.mocked(onSessionEnd).mock.lastCall![0]();
		};
	});

	describe('initial state', () => {
		it('has correct defaults before any actions', () => {
			expect(auth.user).toBeNull();
			expect(auth.isLoading).toBe(true);
			expect(auth.error).toBeNull();
			expect(auth.isAuthenticated).toBe(false);
			expect(auth.isAdmin).toBe(false);
			expect(auth.isEmployee).toBe(false);
		});
	});

	describe('initialize', () => {
		it('sets isLoading to false when no token is in localStorage', async () => {
			await auth.initialize();

			expect(auth.isLoading).toBe(false);
			expect(auth.user).toBeNull();
			expect(auth.isAuthenticated).toBe(false);
		});

		it('fetches user when a valid token exists in localStorage', async () => {
			localStorage.setItem('auth_token', 'valid-jwt-token');
			vi.mocked(authApi.me).mockResolvedValue(mockUser);

			await auth.initialize();

			expect(authApi.me).toHaveBeenCalled();
			expect(auth.user).toEqual(mockUser);
			expect(auth.isAuthenticated).toBe(true);
			expect(auth.isLoading).toBe(false);
		});

		it('shows the login page when the token is refused', async () => {
			localStorage.setItem('auth_token', 'expired-token');
			vi.mocked(authApi.me).mockImplementation(async () => {
				refuseToken();
				throw new Error('Token has expired');
			});

			await auth.initialize();

			expect(auth.user).toBeNull();
			expect(auth.error).toBeNull();
			expect(auth.isLoading).toBe(false);
			expect(restartAtLogin).not.toHaveBeenCalled();
		});

		it('keeps the session when the server cannot be reached', async () => {
			localStorage.setItem('auth_token', 'valid-jwt-token');
			vi.mocked(authApi.me).mockRejectedValueOnce(new TypeError('Failed to fetch'));

			await auth.initialize();

			expect(auth.error).toBe('Failed to fetch');
			expect(auth.isLoading).toBe(false);
			expect(localStorage.getItem('auth_token')).toBe('valid-jwt-token');

			vi.mocked(authApi.me).mockResolvedValue(mockUser);
			await auth.initialize();

			expect(auth.error).toBeNull();
			expect(auth.user).toEqual(mockUser);
		});
	});

	describe('a refused token', () => {
		it('starts the app again, because the stores still hold the data of the user', async () => {
			vi.mocked(authApi.login).mockResolvedValue({ token: 'token', user: mockUser });
			await auth.login('test@example.com', 'password123');

			refuseToken();

			expect(restartAtLogin).toHaveBeenCalledOnce();
		});
	});

	describe('login', () => {
		it('sets user and derived state on successful login', async () => {
			const loginResponse: LoginResponse = { token: 'new-token', user: mockUser };
			vi.mocked(authApi.login).mockResolvedValue(loginResponse);

			await auth.login('test@example.com', 'password123');

			expect(authApi.login).toHaveBeenCalledWith('test@example.com', 'password123');
			expect(auth.user).toEqual(mockUser);
			expect(auth.isAuthenticated).toBe(true);
		});

		it('sets isAdmin true when logging in as admin', async () => {
			const loginResponse: LoginResponse = { token: 'admin-token', user: mockAdmin };
			vi.mocked(authApi.login).mockResolvedValue(loginResponse);

			await auth.login('admin@example.com', 'adminpass');

			expect(auth.isAdmin).toBe(true);
			expect(auth.isEmployee).toBe(false);
		});

		it('passes a refusal on and stays signed out', async () => {
			vi.mocked(authApi.login).mockRejectedValue(new Error('Invalid credentials'));

			await expect(auth.login('bad@example.com', 'wrong')).rejects.toThrow('Invalid credentials');

			expect(auth.user).toBeNull();
			expect(auth.isAuthenticated).toBe(false);
		});

		it('does not replace the login page by the loading screen, which would empty its form', async () => {
			await auth.initialize();
			vi.mocked(authApi.login).mockReturnValue(new Promise(() => {}));

			auth.login('test@example.com', 'password123');

			expect(auth.isLoading).toBe(false);
		});
	});

	describe('logout', () => {
		it('forgets the token and starts the app again', async () => {
			vi.mocked(authApi.login).mockResolvedValue({ token: 'token', user: mockUser });
			await auth.login('test@example.com', 'password123');

			auth.logout();

			expect(authApi.logout).toHaveBeenCalledOnce();
			expect(restartAtLogin).toHaveBeenCalledOnce();
		});
	});

	describe('updateUser', () => {
		it('merges partial updates into the current user', async () => {
			const loginResponse: LoginResponse = { token: 'token', user: mockUser };
			vi.mocked(authApi.login).mockResolvedValue(loginResponse);
			await auth.login('test@example.com', 'password123');

			auth.updateUser({ name: 'Updated Name', vacationBalance: 15 });

			expect(auth.user).toMatchObject({
				id: '1',
				email: 'test@example.com',
				name: 'Updated Name',
				vacationBalance: 15
			});
		});

		it('does nothing when no user is set', () => {
			expect(auth.user).toBeNull();

			// Should not throw
			auth.updateUser({ name: 'Ghost' });

			expect(auth.user).toBeNull();
		});
	});

	describe('derived properties', () => {
		it('isAuthenticated is true when user is set, false when null', async () => {
			expect(auth.isAuthenticated).toBe(false);

			const loginResponse: LoginResponse = { token: 'token', user: mockUser };
			vi.mocked(authApi.login).mockResolvedValue(loginResponse);
			await auth.login('test@example.com', 'password123');

			expect(auth.isAuthenticated).toBe(true);
		});

		it('isAdmin is true only for admin role', async () => {
			const loginResponse: LoginResponse = { token: 'token', user: mockAdmin };
			vi.mocked(authApi.login).mockResolvedValue(loginResponse);
			await auth.login('admin@example.com', 'adminpass');

			expect(auth.isAdmin).toBe(true);
			expect(auth.isEmployee).toBe(false);
		});

		it('isEmployee is true only for employee role', async () => {
			const loginResponse: LoginResponse = { token: 'token', user: mockUser };
			vi.mocked(authApi.login).mockResolvedValue(loginResponse);
			await auth.login('test@example.com', 'password123');

			expect(auth.isEmployee).toBe(true);
			expect(auth.isAdmin).toBe(false);
		});
	});
});
