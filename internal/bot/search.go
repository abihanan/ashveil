package bot

import (
	"context"
	"strings"

	"ashveil/internal/search"
)

func (b *bot) handleCari(r *cmdRequest) error {
	ctx, evt, chat, info := r.ctx, r.evt, r.chat, r.info
	query := strings.TrimSpace(r.args)
	if query == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .cari <kata kunci>")
	}
	if b.searcher == nil {
		return b.replyText(ctx, chat, evt, "Fitur pencarian web belum dikonfigurasi. Isi SEARXNG_URL di .env.")
	}
	if wait, ok := b.allowHeavy(walletID(info), "cari"); !ok {
		return b.replyText(ctx, chat, evt, cooldownText("cari", wait))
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
