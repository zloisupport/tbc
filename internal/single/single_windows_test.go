package single

import (
	"testing"
	"time"
)

func TestSecondCopyAsksFirstToShow(t *testing.T) {
	k := key(t.Name() + time.Now().String())
	first, show := acquire(k)
	if !first || show == nil {
		t.Fatal("first copy not accepted")
	}
	if again, _ := acquire(k); again {
		t.Fatal("second copy accepted")
	}
	select {
	case <-show:
	case <-time.After(3 * time.Second):
		t.Fatal("no show request")
	}
}
