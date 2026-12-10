//go:build !(windows && embed_web)

package main

func isStandaloneTrayMode() bool {
	return false
}

func acquireSingleInstanceLock(url string) (func(), bool) {
	return func() {}, false
}

func showStandaloneError(title, message string) {}

func runStandaloneTray(opts standaloneTrayOptions) error {
	return nil
}
