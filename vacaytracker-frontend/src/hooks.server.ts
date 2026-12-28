import type { Handle } from '@sveltejs/kit/hooks';

// The content security policy is in vite.config.ts, because SvelteKit has to add its own scripts
export const handle: Handle = async ({ event, resolve }) => {
	const response = await resolve(event);
	response.headers.set('X-Content-Type-Options', 'nosniff');
	response.headers.set('X-Frame-Options', 'DENY');
	response.headers.set('Referrer-Policy', 'same-origin');
	return response;
};
