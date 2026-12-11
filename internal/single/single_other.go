//go:build !windows && (!unix || android || ios)

package single

// On phones the system itself runs one copy of the app.
func acquire(string) (bool, <-chan struct{}) { return true, nil }
