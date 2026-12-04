package priestvalidation

import (
	"math"
	"testing"

	"github.com/wowsims/classic/sim/core"
	"github.com/wowsims/classic/sim/core/proto"
	goproto "google.golang.org/protobuf/proto"
)

// Top Gear on the Holy Priest ranks by HPS. Bag: Circlet, Robes and Pants of Prophecy (tier 1).
var holyTopGearBag = []int32{16813, 16815, 16814}

func TestHolyTopGearRanksByHps(t *testing.T) {
	const iterations = 200
	base := raidRequest(t, castOnMostInjured(flashHealR7), 9, 4000, 30, 180, iterations)
	var items []*proto.ItemSpec
	for _, id := range holyTopGearBag {
		items = append(items, &proto.ItemSpec{Id: id})
	}
	req := &proto.BulkSimRequest{
		BaseSettings: goproto.Clone(base).(*proto.RaidSimRequest),
		BulkSettings: &proto.BulkSettings{
			Items:              items,
			Combinations:       true,
			IterationsPerCombo: iterations,
			RankingMetric:      proto.BulkRankingMetric_BulkRankHps,
		},
	}
	res := core.RunBulkSim(req)
	if res.Error != nil {
		t.Fatal(res.Error.Message)
	}
	equipped := res.EquippedGearResult
	// 2^3 combos, the equipped gear among them.
	if len(res.Results) != 8 {
		t.Fatalf("got %d results, want 8", len(res.Results))
	}

	for rank, r := range res.Results {
		if rank > 0 && r.DpsDelta > res.Results[rank-1].DpsDelta {
			t.Errorf("result %d gains %.2f HPS, more than result %d above it (%.2f)", rank, r.DpsDelta, rank-1, res.Results[rank-1].DpsDelta)
		}
		// Each result must match a normal sim of the same gear and seed, and its gain must be the
		// HPS difference from the equipped gear.
		single := goproto.Clone(base).(*proto.RaidSimRequest)
		for _, added := range r.ItemsAdded {
			single.Raid.Parties[0].Players[0].Equipment.Items[added.Slot] = added.Item
		}
		got := core.RunRaidSim(single).RaidMetrics.Parties[0].Players[0].Hps.Avg
		if math.Abs(got-r.UnitMetrics.Hps.Avg) > 1e-6 {
			t.Errorf("result %d: Top Gear says %.3f HPS, a normal sim of that gear says %.3f", rank, r.UnitMetrics.Hps.Avg, got)
		}
		want := r.UnitMetrics.Hps.Avg - equipped.UnitMetrics.Hps.Avg
		if math.Abs(r.DpsDelta-want) > 1e-6 {
			t.Errorf("result %d: gain %.3f HPS, want %.3f", rank, r.DpsDelta, want)
		}
		t.Logf("#%d %+7.2f ± %.2f HPS  (%d items swapped)", rank+1, r.DpsDelta, r.DpsDeltaStderr, len(r.ItemsAdded))
	}
}
