package bot

import (
	"testing"

	"ashveil/internal/commands"
)

func TestParseGameStartArgs(t *testing.T) {
	cases := []struct {
		args  string
		stake int64
		diff  commands.Difficulty
	}{
		{"", 0, commands.DifficultySedang},
		{"sulit", 0, commands.DifficultySulit},
		{"mudah", 0, commands.DifficultyMudah},
		{"50", 50, commands.DifficultySedang},
		{"50 sulit", 50, commands.DifficultySulit},
		{"sulit 50", 50, commands.DifficultySulit},
		{"200 mudah", 200, commands.DifficultyMudah},
		{"abc", 0, commands.DifficultySedang},
		{"25 noob", 25, commands.DifficultyMudah},
		{"75 impossible2", 75, commands.DifficultySulit},
	}
	for _, c := range cases {
		stake, diff := parseGameStartArgs(c.args)
		if stake != c.stake || diff != c.diff {
			t.Errorf("parseGameStartArgs(%q) = (%d, %s), mau (%d, %s)", c.args, stake, diff, c.stake, c.diff)
		}
	}
}
