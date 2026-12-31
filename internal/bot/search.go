package bot

import (
	"context"
	"strings"

	"ashveil/internal/search"
)

func (b *bot) handleCari(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	query := strings.TrimSpace(r.args)
	if query == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .cari <kata kunci>")
	}
	if b.searcher == nil {
		return b.replyText(ctx, chat, evt, "Fitur pencarian web belum dikonfigurasi. Isi SEARXNG_URL di .env.")
	}
	sctx, cancel := context.WithTimeout(ctx, search.DefaultTimeout)
	defer cancel()
	results, err := b.searcher.Search(sctx, query, search.DefaultLimit)
	if err != nil {
		return b.replyText(ctx, chat, evt, "Pencarian web gagal: "+err.Error())
	}
	if len(results) == 0 {
		return b.replyText(ctx, chat, evt, "Tidak ada hasil pencarian.")
	}
	return b.replyText(ctx, chat, evt, "Hasil pencarian:\n\n"+search.FormatResults(results))
}
