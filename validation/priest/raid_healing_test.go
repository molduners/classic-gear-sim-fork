package priestvalidation

import (
	"fmt"
	"testing"

	"github.com/wowsims/classic/sim/core"
	"github.com/wowsims/classic/sim/core/proto"
	"github.com/wowsims/classic/sim/core/simsignals"
)

// Checks for the simulated raid a healer looks after: allies with health that take damage,
// overhealing, and the "Most Injured Ally" target.

const (
	greaterHealR1 = 2060
	flashHealR7   = 10917
)

// The holy request with `allies` fake allies, each with `health` max health taking `dtps`.
func raidRequest(t *testing.T, apl string, allies int32, health, dtps, duration float64, iterations int32) *proto.RaidSimRequest {
	t.Helper()
	req := holyRequest(t, apl, duration, iterations)
	// The fake allies fill parties after the player's, so the raid needs all eight.
	for len(req.Raid.Parties) < 8 {
		req.Raid.Parties = append(req.Raid.Parties, &proto.Party{})
	}
	req.Raid.TargetDummies = allies
	req.Raid.TargetDummyHealth = health
	req.Raid.TargetDummyDtps = dtps
	return req
}

func castOnMostInjured(spellID int32) string {
	return fmt.Sprintf(`{"type":"TypeAPL","priorityList":[{"action":{"castSpell":{"spellId":{"spellId":%d},"target":{"type":"MostInjuredAlly"}}}}]}`, spellID)
}

// Every unit's metrics in the raid, the healer first and then the fake allies.
func allUnits(t *testing.T, req *proto.RaidSimRequest) (*proto.RaidSimResult, []*proto.UnitMetrics) {
	t.Helper()
	res := core.RunRaidSim(req)
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	var units []*proto.UnitMetrics
	for _, p := range res.RaidMetrics.Parties {
		units = append(units, p.Players...)
	}
	return res, units
}

// Health lost (the raw hit sizes) and health actually restored by heals, summed over all
// iterations (like every metric total in the results).
func healthFlows(unit *proto.UnitMetrics) (damage, restored float64) {
	for _, r := range unit.Resources {
		if r.Type != proto.ResourceType_ResourceTypeHealth {
			continue
		}
		if r.Gain < 0 {
			damage -= r.Gain
		} else {
			restored += r.ActualGain
		}
	}
	return
}

// The fake allies take, on average, the damage per second they are set to.
func TestAllyIncomingDamage(t *testing.T) {
	const allies, dtps, duration, iterations = 9, 30.0, 300.0, 400
	req := raidRequest(t, `{"type":"TypeAPL","priorityList":[]}`, allies, 4000, dtps, duration, iterations)
	_, units := allUnits(t, req)

	var damage float64
	for _, u := range units[1:] {
		d, _ := healthFlows(u)
		damage += d
	}
	// 9 allies x 300s x 400 iterations ~ 54,000 hits: the average lands well within 2%.
	within(t, "damage per ally per second", damage/allies/duration/iterations, dtps, 0.02)
}

// With nobody hurt, every point of healing is overhealing and HPS is zero.
func TestOverhealingAtFullHealth(t *testing.T) {
	req := raidRequest(t, castOnMostInjured(greaterHealR1), 1, 4000, 0, 60, 20)
	res, units := allUnits(t, req)
	heal := healTotals(units[0], greaterHealR1)
	var overheal float64
	for _, a := range units[0].Actions {
		if isSpell(a.Id, greaterHealR1) {
			for _, tg := range a.Targets {
				overheal += tg.Overhealing
			}
		}
	}
	if heal.Healing <= 0 {
		t.Fatal("the priest never healed")
	}
	within(t, "overhealing at full health", overheal, heal.Healing, 1e-9)
	if hps := res.RaidMetrics.Hps.Avg; hps > 1e-9 {
		t.Errorf("HPS should be 0 when every heal overheals, got %.2f", hps)
	}
}

// Overhealing is the part of each heal above the target's missing health. So healing minus
// overhealing must equal the health the allies actually gained, which the health bar
// records on its own, and HPS must be that useful healing over the fight length.
func TestOverhealingMatchesHealthGained(t *testing.T) {
	const duration, iterations = 180.0, 50
	req := raidRequest(t, castOnMostInjured(flashHealR7), 9, 4000, 60, duration, iterations)
	res, units := allUnits(t, req)

	var healing, overheal float64
	for _, a := range units[0].Actions {
		for _, tg := range a.Targets {
			healing += tg.Healing
			overheal += tg.Overhealing
		}
	}
	var restored float64
	for _, u := range units {
		_, r := healthFlows(u)
		restored += r
	}
	if overheal <= 0 || overheal >= healing {
		t.Fatalf("expected some but not all healing to overheal: healing %.0f, overheal %.0f", healing, overheal)
	}
	t.Logf("overheal %.1f%% of %.0f healing per fight", overheal/healing*100, healing/iterations)
	within(t, "healing minus overhealing", healing-overheal, restored, 1e-6)
	within(t, "HPS", res.RaidMetrics.Hps.Avg, (healing-overheal)/iterations/duration, 1e-6)
}

// "Most Injured Ally" picks the ally missing the most health, and the first in raid
// order when nobody is hurt.
func TestMostInjuredAlly(t *testing.T) {
	req := raidRequest(t, castOnly(greaterHealR1), 3, 4000, 0, 60, 1)
	sim := core.NewSim(req, simsignals.CreateSignals())
	sim.Reset()

	priest := &sim.Raid.Parties[0].Players[0].GetCharacter().Unit
	var allies []*core.Unit
	for _, p := range sim.Raid.Parties {
		for _, a := range p.Players {
			if unit := &a.GetCharacter().Unit; unit != priest {
				allies = append(allies, unit)
			}
		}
	}
	if len(allies) != 3 {
		t.Fatalf("expected 3 allies, got %d", len(allies))
	}
	ref := &proto.UnitReference{Type: proto.UnitReference_MostInjuredAlly}
	pick := func() *core.Unit { return sim.Environment.GetUnit(ref, priest) }

	if got := pick(); got != priest {
		t.Errorf("nobody hurt: picked %s, want the first unit in the raid (%s)", got.Label, priest.Label)
	}
	allies[0].RemoveHealth(sim, 500)
	allies[1].RemoveHealth(sim, 1500)
	if got := pick(); got != allies[1] {
		t.Errorf("picked %s, want %s (missing 1500 health)", got.Label, allies[1].Label)
	}
	priest.RemoveHealth(sim, 2000)
	if got := pick(); got != priest {
		t.Errorf("picked %s, want the priest (missing 2000 health)", got.Label)
	}
}
