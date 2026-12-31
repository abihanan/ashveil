package commands

import (
	"fmt"
	"strings"
)

// ChangelogEntry adalah satu baris commit git untuk ringkasan update.
type ChangelogEntry struct {
	Hash    string
	Date    string
	Subject string
}

// ParseGitLog membaca output git log berformat %h|%ad|%s.
func ParseGitLog(out string) []ChangelogEntry {
	var entries []ChangelogEntry
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 3)
		if len(parts) < 3 {
			continue
		}
		e := ChangelogEntry{
			Hash:    strings.TrimSpace(parts[0]),
			Date:    strings.TrimSpace(parts[1]),
			Subject: strings.TrimSpace(parts[2]),
		}
		if e.Hash == "" || e.Subject == "" {
			continue
		}
		entries = append(entries, e)
	}
	return entries
}

// FormatChangelog menyusun ringkasan update yang ramah dibaca di chat.
func FormatChangelog(entries []ChangelogEntry, version string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "📋 *Update terbaru Ashveil* (%d commit)", len(entries))
	if strings.TrimSpace(version) != "" {
		b.WriteString("\nVersi: " + strings.TrimSpace(version))
	}
	if len(entries) == 0 {
		b.WriteString("\nBelum ada commit yang tercatat.")
		return b.String()
	}
	b.WriteString("\n")
	for _, e := range entries {
		if e.Date != "" {
			fmt.Fprintf(&b, "• %s (%s) %s\n", e.Hash, e.Date, e.Subject)
		} else {
			fmt.Fprintf(&b, "• %s %s\n", e.Hash, e.Subject)
		}
	}
	return strings.TrimSpace(b.String())
}
