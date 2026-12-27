/**
 * Puts overlapping work on the same data in order, so that a slow, outdated answer can be told
 * apart from the latest one. Call `next()` when a fetch starts or when the data changes; the
 * returned function says whether that is still the last thing that happened.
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
