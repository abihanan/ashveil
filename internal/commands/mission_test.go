package commands

import "testing"

func TestDailyMissions(t *testing.T) {
	list := DailyMissions()
	if len(list) != 3 {
		t.Fatalf("len(DailyMissions) = %d, mau 3", len(list))
	}
	rewards := DailyMissionRewards()
	for _, m := range list {
		r, ok := rewards[m.Key]
		if !ok || r.Target != m.Target || r.Reward != m.Reward {
			t.Errorf("reward %s tidak cocok: %+v vs %+v", m.Key, r, m)
		}
		if MissionTitle(m.Key) != m.Title {
			t.Errorf("MissionTitle(%s) = %q", m.Key, MissionTitle(m.Key))
		}
	}
}
