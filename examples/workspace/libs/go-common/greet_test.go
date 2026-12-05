package common

import "testing"

func TestGreet(t *testing.T) {
	if got := Greet("polyrep"); got != "hello, polyrep" {
		t.Fatalf("got %q", got)
	}
	if got := Greet(""); got != "hello, world" {
		t.Fatalf("default = %q", got)
	}
}
