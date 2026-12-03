package core

import (
	"fmt"
	"time"

	"github.com/wowsims/classic/sim/core/proto"
	"github.com/wowsims/classic/sim/core/stats"
)

type TargetDummy struct {
	Character

	// Damage taken per second, so healers have something to heal (0 = none).
	dtps float64
}

// Default health of a target dummy: roughly a buffed level 60 raider in pre-raid gear.
const TargetDummyDefaultHealth = 4000

// Average time between hits on a target dummy.
const targetDummyHitInterval = time.Second * 2

func NewTargetDummy(dummyIndex int, party *Party, partyIndex int, raidConfig *proto.Raid) *TargetDummy {
	name := fmt.Sprintf("Target Dummy %d", dummyIndex+1)
	td := &TargetDummy{
		Character: Character{
			Unit: Unit{
				Type:        PlayerUnit,
				Index:       int32(party.Index*5 + partyIndex),
				Level:       CharacterMaxLevel,
				PseudoStats: stats.NewPseudoStats(),
				auraTracker: newAuraTracker(),
				Metrics:     NewUnitMetrics(),

				StatDependencyManager: stats.NewStatDependencyManager(),
			},
			Name:       name,
			Party:      party,
			PartyIndex: partyIndex,
			baseStats: stats.Stats{
				stats.Health: TernaryFloat64(raidConfig.TargetDummyHealth > 0, raidConfig.TargetDummyHealth, TargetDummyDefaultHealth),
			},
		},
		dtps: raidConfig.TargetDummyDtps,
	}

	td.Label = fmt.Sprintf("%s (#%d)", td.Name, td.Index+1)
	td.GCD = td.NewTimer()

	return td
}

func (td *TargetDummy) GetCharacter() *Character {
	return &td.Character
}
func (td *TargetDummy) AddRaidBuffs(raidBuffs *proto.RaidBuffs)    {}
func (td *TargetDummy) AddPartyBuffs(partyBuffs *proto.PartyBuffs) {}
func (td *TargetDummy) ApplyTalents()                              {}

// Gives the dummy a health bar and, when it takes damage, hits it at random times
// (on average every 2 seconds) for random amounts (50% to 150% of the average hit),
// so the damage per second averages dtps.
func (td *TargetDummy) Initialize() {
	td.AddStats(td.baseStats)
	td.EnableHealthBar()
	if td.dtps <= 0 {
		return
	}

	avgHit := td.dtps * targetDummyHitInterval.Seconds()
	td.RegisterResetEffect(func(sim *Simulation) {
		var hit func(sim *Simulation)
		hit = func(sim *Simulation) {
			td.RemoveHealth(sim, avgHit*sim.RollWithLabel(0.5, 1.5, "Target Dummy Damage"))
			StartDelayedAction(sim, DelayedActionOptions{
				DoAt:     sim.CurrentTime + DurationFromSeconds(targetDummyHitInterval.Seconds()*sim.RandomExpFloat("Target Dummy Damage Timing")),
				OnAction: hit,
			})
		}
		StartDelayedAction(sim, DelayedActionOptions{
			DoAt:     DurationFromSeconds(targetDummyHitInterval.Seconds() * sim.RandomExpFloat("Target Dummy Damage Timing")),
			OnAction: hit,
		})
	})
}
func (td *TargetDummy) Reset(sim *Simulation)                 {}
func (td *TargetDummy) ExecuteCustomRotation(sim *Simulation) {}
