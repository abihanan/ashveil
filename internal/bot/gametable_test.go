package bot

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"ashveil/internal/commands"
)

// TestGameHandlersMatchGameTable memastikan setiap game di tabel commands punya
// spek handler bot dan entri registry yang menunjuk ke handler yang sama.
func TestGameHandlersMatchGameTable(t *testing.T) {
	tableKeys := commands.GameKeys()
	specKeys := make([]string, 0, len(gameStartSpecs))
	for k := range gameStartSpecs {
		specKeys = append(specKeys, k)
	}
	sort.Strings(specKeys)
	if !reflect.DeepEqual(tableKeys, specKeys) {
		t.Errorf("kunci tabel commands = %v, spec bot = %v", tableKeys, specKeys)
	}
	for k, spec := range gameStartSpecs {
		if strings.TrimSpace(spec.activeMsg) == "" {
			t.Errorf("spec %q tanpa activeMsg", k)
		}
	}

	registryTokens := map[string]string{}
	for _, e := range commandRegistry {
		registryTokens[e.Info.Name] = e.Info.Name
		for _, a := range e.Info.Aliases {
			registryTokens[a] = e.Info.Name
		}
	}
	for _, gameKey := range tableKeys {
		name, ok := registryTokens[gameKey]
		if !ok {
			t.Errorf("game %q tidak punya entri registry", gameKey)
			continue
		}
		// Alias (mis. tebaklirik -> tebaklagu) dan nama utama harus memakai
		// entri registry yang sama.
		if name != gameKey {
			t.Errorf("game %q terdaftar sebagai %q", gameKey, name)
		}
	}
}
