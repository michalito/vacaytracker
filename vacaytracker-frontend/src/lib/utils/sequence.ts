/**
 * Puts overlapping fetches of the same data in order, so that a slow, outdated answer can be told
 * apart from the latest one. Call `next()` when a fetch starts; the returned function says whether
 * it is still the last one that was started.
 */
export function createSequence() {
	let latest = 0;

	return {
		next(): () => boolean {
			const own = ++latest;
			return () => own === latest;
		}
	};
}
