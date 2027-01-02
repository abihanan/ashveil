package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"

	"ashveil/internal/ai"
	"ashveil/internal/commands"
	"ashveil/internal/logx"
)

const (
	modeUniversal = "universal"
	modeMinecraft = "minecraft"
)

// coreCommands selalu dikenali di semua mode.
var coreCommands = map[string]bool{
	"ping":    true,
	"menu":    true,
	"help":    true,
	"setmode": true,
}

// modeDef adalah satu modul mode isi grup: nama, deskripsi, dan perintah
// khususnya. Perintah inti, Owner, dan Admin Grup selalu ikut aktif.
type modeDef struct {
	Name        string
	Description string
	Entries     []cmdEntry
}

// resolvedMode adalah registry perintah satu mode yang sudah siap dipakai
// routing, menu, help, dan prompt AI.
type resolvedMode struct {
	def    *modeDef
	infos  []commands.CommandInfo
	lookup map[string]*cmdEntry
}

var (
	modeRegistry []*modeDef
	modeLookup   map[string]*resolvedMode
)

// initModes membangun registry tiap mode; dipanggil dari init registry
// perintah supaya commandLookup sudah siap.
func initModes() {
	modeRegistry = []*modeDef{
		{Name: modeUniversal, Description: "semua perintah umum seperti biasa"},
		{Name: modeMinecraft, Description: "khusus grup Minecraft: perintah .mc dan notifikasi server", Entries: minecraftEntries()},
	}
	modeLookup = make(map[string]*resolvedMode, len(modeRegistry))
	for _, def := range modeRegistry {
		rm := &resolvedMode{def: def, lookup: map[string]*cmdEntry{}}
		if def.Name == modeUniversal {
			rm.infos = commandInfoList
			rm.lookup = commandLookup
		} else {
			add := func(e *cmdEntry) {
				if _, dup := rm.lookup[e.Info.Name]; dup {
					return
				}
				rm.infos = append(rm.infos, e.Info)
				rm.lookup[e.Info.Name] = e
				for _, a := range e.Info.Aliases {
					rm.lookup[a] = e
				}
			}
			for i := range commandRegistry {
				e := &commandRegistry[i]
				if coreCommands[e.Info.Name] || alwaysActiveCategory(e.Info.Category) {
					add(e)
				}
			}
			for i := range def.Entries {
				add(&def.Entries[i])
			}
		}
		modeLookup[def.Name] = rm
	}
}

func alwaysActiveCategory(category string) bool {
	return category == "Owner" || category == "Admin Grup"
}

func normalizeModeName(raw string) string {
	name := strings.ToLower(strings.TrimSpace(raw))
	if name == "" {
		return modeUniversal
	}
	return name
}

// modeNames mengembalikan daftar nama mode untuk pesan bantuan.
func modeNames() string {
	names := make([]string, 0, len(modeRegistry))
	for _, def := range modeRegistry {
		names = append(names, def.Name)
	}
	return strings.Join(names, ", ")
}

// modeInfos mengembalikan metadata perintah yang aktif di satu mode.
func modeInfos(name string) []commands.CommandInfo {
	if rm, ok := modeLookup[normalizeModeName(name)]; ok {
		return rm.infos
	}
	return commandInfoList
}

func lookupModeCommand(mode, cmd string) (*cmdEntry, bool) {
	rm, ok := modeLookup[normalizeModeName(mode)]
	if !ok {
		rm = modeLookup[modeUniversal]
	}
	e, ok := rm.lookup[cmd]
	return e, ok
}

// groupMode membaca mode isi grup; grup tanpa mode atau dengan nilai tak
// dikenal memakai universal. Chat pribadi selalu universal.
func (b *bot) groupMode(chat types.JID, isGroup bool) string {
	if !isGroup || b.settings == nil {
		return modeUniversal
	}
	raw, err := b.settings.GetGroupMode(chat.ToNonAD().String())
	if err != nil {
		logx.Errorf("baca mode grup: %v", err)
		return modeUniversal
	}
	name := normalizeModeName(raw)
	if _, ok := modeLookup[name]; !ok {
		return modeUniversal
	}
	return name
}

// menuTextFor merender menu mode tertentu dengan informasi versi build.
func (b *bot) menuTextFor(mode string, args ...string) string {
	return commands.MenuTextVersion(modeInfos(mode), buildVersion(), args...)
}

// aiMenuFor menyusun menu dan ringkasan menu mode untuk satu permintaan AI,
// supaya AI di grup mode tertentu hanya tahu perintah mode itu.
func (b *bot) aiMenuFor(mode string) *ai.MenuOverride {
	return &ai.MenuOverride{
		Menu:        b.menuTextFor(mode, "lengkap"),
		MenuSummary: b.menuTextFor(mode),
	}
}

func (b *bot) handleSetMode(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, _, ok, err := b.cekAdminGrup(gctx, evt, chat); !ok {
		return err
	}
	current := b.groupMode(chat, true)
	fields := strings.Fields(strings.ToLower(args))
	if len(fields) == 0 {
		var sb strings.Builder
		fmt.Fprintf(&sb, "Mode grup ini: %s\n\nMode tersedia:\n", current)
		for _, def := range modeRegistry {
			fmt.Fprintf(&sb, "- %s: %s\n", def.Name, def.Description)
		}
		sb.WriteString("\nGanti dengan .setmode <nama>.")
		return b.replyText(ctx, chat, evt, sb.String())
	}
	target := normalizeModeName(fields[0])
	if _, ok := modeLookup[target]; !ok {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Mode tidak dikenal: %s. Pilihan: %s", fields[0], modeNames()))
	}
	if target == current {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Grup ini sudah memakai mode %s.", target))
	}
	if err := b.settings.SetGroupMode(chat.ToNonAD().String(), target); err != nil {
		return err
	}
	logx.Infof("mode grup diganti: %s -> %s chat=%s %s", current, target, chatKind(true, chat), senderInfo(r.info))
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Mode grup ini sekarang: %s. Ketik .menu untuk lihat perintah mode ini.", target))
}
