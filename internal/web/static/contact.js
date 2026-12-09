// When to warn that the panel cannot be reached: one slow answer is not a
// lost connection, two failures in a row are.
const IN_A_ROW = 2;

export function contact() {
	let failures = 0;
	return {
		// Each returns whether the warning should show.
		failed: () => ++failures >= IN_A_ROW,
		succeeded: () => ((failures = 0), false),
	};
}
