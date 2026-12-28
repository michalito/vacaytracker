import { resolve } from '$app/paths';

/**
 * Loads the login page from scratch. Unlike `goto` this empties the stores, which are module
 * singletons: the next person to sign in on this tab must not see this user's data.
 */
export function restartAtLogin(): void {
	window.location.assign(resolve('/'));
}
