package instaeditpublishing

import (
	"strings"
	"testing"
)

func TestCompositeIdempotencyKey_DistinguishesRetryFromIntentionalRepublish(t *testing.T) {
	sha := strings.Repeat("a", 64)
	first, err := compositeIdempotencyKey("destination-1", sha, 42, "upload-job-1")
	if err != nil {
		t.Fatal(err)
	}
	retry, err := compositeIdempotencyKey("destination-1", sha, 42, "upload-job-1")
	if err != nil {
		t.Fatal(err)
	}
	republish, err := compositeIdempotencyKey("destination-1", sha, 42, "upload-job-2")
	if err != nil {
		t.Fatal(err)
	}
	if first != retry {
		t.Fatalf("retry key changed: %q != %q", retry, first)
	}
	if first == republish {
		t.Fatal("new publish intent reused the prior idempotency key")
	}
}

func TestCompositeIdempotencyKey_ChangesForDestinationContentAndAccount(t *testing.T) {
	sha := strings.Repeat("a", 64)
	base, err := compositeIdempotencyKey("destination-1", sha, 42, "intent")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		destination string
		sha         string
		account     int64
	}{
		{name: "destination", destination: "destination-2", sha: sha, account: 42},
		{name: "content", destination: "destination-1", sha: strings.Repeat("b", 64), account: 42},
		{name: "account", destination: "destination-1", sha: sha, account: 43},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := compositeIdempotencyKey(tc.destination, tc.sha, tc.account, "intent")
			if err != nil {
				t.Fatal(err)
			}
			if got == base {
				t.Fatal("changed semantic identity reused the same idempotency key")
			}
		})
	}
}
