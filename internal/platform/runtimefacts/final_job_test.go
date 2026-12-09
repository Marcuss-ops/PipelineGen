package runtimefacts

import "testing"

func TestFinalJobHandoffWiredRoundTrip(t *testing.T) {
	t.Cleanup(func() { SetFinalJobHandoffWired(false) })

	SetFinalJobHandoffWired(true)
	if !FinalJobHandoffWired() {
		t.Fatal("FinalJobHandoffWired() = false after setting true")
	}
	SetFinalJobHandoffWired(false)
	if FinalJobHandoffWired() {
		t.Fatal("FinalJobHandoffWired() = true after setting false")
	}
}
