package warriorvalidation

import (
	"math"
	"testing"

	"github.com/wowsims/classic/sim/core"
	"github.com/wowsims/classic/sim/core/proto"
	goproto "google.golang.org/protobuf/proto"
)

// Top Gear on the Protection Warrior, ranked by threat and by survival (TMI).
// Bag: Force Reactive Disk (shield), Onslaught Girdle (belt), Onyxia Tooth Pendant (neck).
var tankTopGearBag = []int32{18168, 19137, 18404}

func TestTankTopGear(t *testing.T) {
	const iterations = 200
	base := tankRequest(t, protAPL(t), iterations)
	// TMI needs a burst window; the tank page sets 6 seconds.
	base.Raid.Parties[0].Players[0].HealingModel = &proto.HealingModel{BurstWindow: 6}
	var items []*proto.ItemSpec
	for _, id := range tankTopGearBag {
		items = append(items, &proto.ItemSpec{Id: id})
	}

	cases := []struct {
		name   string
		metric proto.BulkRankingMetric
		// The metric for one sim, signed so that higher is better.
		value func(*proto.UnitMetrics) float64
	}{
		{"threat per second", proto.BulkRankingMetric_BulkRankTps, func(u *proto.UnitMetrics) float64 { return u.Threat.Avg }},
		{"TMI reduction", proto.BulkRankingMetric_BulkRankTmi, func(u *proto.UnitMetrics) float64 { return -u.Tmi.Avg }},
	}
	for _, c := range cases {
		t.Run(c.metric.String(), func(t *testing.T) {
			res := core.RunBulkSim(&proto.BulkSimRequest{
				BaseSettings: goproto.Clone(base).(*proto.RaidSimRequest),
				BulkSettings: &proto.BulkSettings{Items: items, Combinations: true, IterationsPerCombo: iterations, RankingMetric: c.metric},
			})
			if res.Error != nil {
				t.Fatal(res.Error.Message)
			}
			if len(res.Results) < 4 {
				t.Fatalf("only %d results; is the bag item already equipped?", len(res.Results))
			}
			equipped := c.value(res.EquippedGearResult.UnitMetrics)
			if equipped == 0 {
				t.Fatal("the equipped gear scored 0; the metric isn't being measured")
			}
			for rank, r := range res.Results {
				if rank > 0 && r.DpsDelta > res.Results[rank-1].DpsDelta {
					t.Errorf("result %d (%+.2f) ranks below result %d (%+.2f)", rank, r.DpsDelta, rank-1, res.Results[rank-1].DpsDelta)
				}
				single := goproto.Clone(base).(*proto.RaidSimRequest)
				for _, added := range r.ItemsAdded {
					single.Raid.Parties[0].Players[0].Equipment.Items[added.Slot] = added.Item
				}
				got := c.value(core.RunRaidSim(single).RaidMetrics.Parties[0].Players[0])
				if want := c.value(r.UnitMetrics); math.Abs(got-want) > 1e-6 {
					t.Errorf("result %d: Top Gear says %.3f, a normal sim of that gear says %.3f", rank, want, got)
				}
				if want := c.value(r.UnitMetrics) - equipped; math.Abs(r.DpsDelta-want) > 1e-6 {
					t.Errorf("result %d: gain %.3f, want %.3f", rank, r.DpsDelta, want)
				}
				t.Logf("#%d %+8.2f ± %.2f %s (%d items swapped)", rank+1, r.DpsDelta, r.DpsDeltaStderr, c.name, len(r.ItemsAdded))
			}
		})
	}
}
