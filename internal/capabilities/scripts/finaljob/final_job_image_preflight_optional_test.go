package finaljob

import (
	"context"
	"testing"
)

func TestFinalJobImagePreflightAllowsEmptyOptionalSurface(t *testing.T) {
	if err := finalJobImagePreflightContext(context.Background(), nil, nil, true, false); err != nil {
		t.Fatalf("optional image surface should allow an empty plan: %v", err)
	}
}

func TestFinalJobImagePreflightRejectsEmptyRequiredSurface(t *testing.T) {
	if err := finalJobImagePreflightContext(context.Background(), nil, nil, true, true); err == nil {
		t.Fatal("required image surface must reject an empty plan")
	}
}
