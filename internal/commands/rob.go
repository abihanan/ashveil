package commands

import "time"

const (
	RobSuccessChance    = 40 // 40%
	RobCooldown         = 30 * time.Minute
	RobTargetGrace      = 15 * time.Minute
	MinRobTargetBalance = 50
	MinRobAttackerBal   = 25
)

type RobOutcome struct {
	Success bool
	Amount  int64 // jumlah dicuri jika Success, atau denda jika !Success
}

func RobPenalty(attackerBalance int64) int64 {
	p := attackerBalance * 15 / 100
	if p < MinRobAttackerBal {
		p = MinRobAttackerBal
	}
	if p > 250 {
		p = 250
	}
	if p > attackerBalance {
		p = attackerBalance
	}
	return p
}

// RollRob menentukan hasil rampok:
// chance0to99 di [0, 99], pct10to25 di [10, 25].
func RollRob(targetBalance, attackerBalance int64, chance0to99, pct10to25 int) RobOutcome {
	if chance0to99 < RobSuccessChance {
		if pct10to25 < 10 {
			pct10to25 = 10
		}
		if pct10to25 > 25 {
			pct10to25 = 25
		}
		stolen := targetBalance * int64(pct10to25) / 100
		if stolen < 10 {
			stolen = 10
		}
		if stolen > targetBalance {
			stolen = targetBalance
		}
		return RobOutcome{Success: true, Amount: stolen}
	}
	return RobOutcome{Success: false, Amount: RobPenalty(attackerBalance)}
}
