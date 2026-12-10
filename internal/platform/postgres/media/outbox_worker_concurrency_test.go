package media

import "testing"

func claimFor(aggregateID string) *OutboxClaim {
	return &OutboxClaim{Event: OutboxEvent{AggregateID: aggregateID}}
}

func TestPartitionOutboxClaimsKeepsSameAggregateInOneLane(t *testing.T) {
	claims := []*OutboxClaim{
		claimFor("clip-a"),
		claimFor("clip-b"),
		nil,
		claimFor("clip-a"),
		claimFor("clip-c"),
	}

	buckets := partitionOutboxClaims(claims, 2)

	if len(buckets) != 2 {
		t.Fatalf("buckets = %d, want 2", len(buckets))
	}
	laneOf := make(map[int]int)
	seen := make(map[int]bool)
	for lane, positions := range buckets {
		for _, position := range positions {
			if seen[position] {
				t.Fatalf("position %d assigned to more than one lane", position)
			}
			seen[position] = true
			laneOf[position] = lane
		}
	}
	if seen[2] {
		t.Fatal("nil claim was assigned to a lane")
	}
	if laneOf[0] != laneOf[3] {
		t.Fatalf("same aggregate split across lanes %d and %d", laneOf[0], laneOf[3])
	}
	if len(seen) != 4 {
		t.Fatalf("assigned %d claims, want 4", len(seen))
	}
}

func TestPartitionOutboxClaimsPreservesOrderInsideLane(t *testing.T) {
	claims := []*OutboxClaim{
		claimFor("clip-a"),
		claimFor("clip-a"),
		claimFor("clip-a"),
	}

	buckets := partitionOutboxClaims(claims, 4)

	var positions []int
	for _, bucket := range buckets {
		positions = append(positions, bucket...)
	}
	want := []int{0, 1, 2}
	if len(positions) != len(want) {
		t.Fatalf("positions = %v, want %v", positions, want)
	}
	for i := range want {
		if positions[i] != want[i] {
			t.Fatalf("positions = %v, want %v", positions, want)
		}
	}
}

func TestPartitionOutboxClaimsEmptyAggregateSpreadsByEventKey(t *testing.T) {
	claims := []*OutboxClaim{
		{Event: OutboxEvent{AggregateID: "", EventKey: "asset-1"}},
		{Event: OutboxEvent{AggregateID: "", EventKey: "asset-2"}},
		{Event: OutboxEvent{AggregateID: "", EventKey: "asset-3"}},
		{Event: OutboxEvent{AggregateID: "", EventKey: "asset-4"}},
	}

	buckets := partitionOutboxClaims(claims, 2)
	if len(buckets[0]) == 0 || len(buckets[1]) == 0 {
		t.Fatalf("buckets = %v, want both lanes used", buckets)
	}
}

func TestPartitionOutboxClaimsSingleLane(t *testing.T) {
	claims := []*OutboxClaim{claimFor("a"), claimFor("b"), claimFor("c")}
	buckets := partitionOutboxClaims(claims, 1)
	if len(buckets) != 1 || len(buckets[0]) != 3 {
		t.Fatalf("buckets = %v, want one lane with three claims", buckets)
	}
}
