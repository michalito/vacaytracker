import { createSubscriber } from 'svelte/reactivity';
import { formatDateISO } from '#lib/utils/date.js';

const CHECK_INTERVAL = 60 * 1000; // 1 minute

// Checked at an interval instead of once at midnight: a timer that long fires late when the
// computer was asleep
const subscribe = createSubscriber((update) => {
	const timer = setInterval(update, CHECK_INTERVAL);
	return () => clearInterval(timer);
});

export const clock = {
	/** The local date as YYYY-MM-DD. Whatever renders it moves on when a new day starts. */
	get today(): string {
		subscribe();
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- `subscribe` makes this reactive
		return formatDateISO(new Date());
	}
};
