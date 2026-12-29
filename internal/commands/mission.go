package commands

import "ashveil/internal/db"

type MissionInfo struct {
	Key    string
	Title  string
	Target int
	Reward int64
}

var dailyMissions = []MissionInfo{
	{Key: "daily", Title: "Klaim .daily hari ini", Target: 1, Reward: 30},
	{Key: "game", Title: "Selesaikan 3 game (.tebak, .kuis, .suit, dll.)", Target: 3, Reward: 75},
	{Key: "bet", Title: "Main 3 ronde judi / PvP (.slot, .bj, .tanding, dll.)", Target: 3, Reward: 60},
}

func DailyMissions() []MissionInfo {
	out := make([]MissionInfo, len(dailyMissions))
	copy(out, dailyMissions)
	return out
}

func DailyMissionRewards() map[string]db.MissionReward {
	out := make(map[string]db.MissionReward, len(dailyMissions))
	for _, m := range dailyMissions {
		out[m.Key] = db.MissionReward{Target: m.Target, Reward: m.Reward}
	}
	return out
}

func MissionTitle(key string) string {
	for _, m := range dailyMissions {
		if m.Key == key {
			return m.Title
		}
	}
	return key
}
