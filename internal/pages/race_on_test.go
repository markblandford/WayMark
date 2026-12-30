//go:build race

package pages

// raceEnabled is true when tests run with -race, which slows code down a lot;
// timing assertions are skipped then.
const raceEnabled = true
