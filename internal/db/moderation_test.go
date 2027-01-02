package db

import "testing"

func TestModerationSanctionsAndWarnings(t *testing.T) {
	d := openTest(t)

	if _, ok, err := d.GetSanction("u1", 100); err != nil || ok {
		t.Fatalf("awal: ok=%v err=%v", ok, err)
	}
	if err := d.SetSanction("u1", SanctionBan, "spam", 0, 100); err != nil {
		t.Fatal(err)
	}
	s, ok, err := d.GetSanction("u1", 999999)
	if err != nil || !ok || s.Kind != SanctionBan || s.Reason != "spam" || s.Until != 0 {
		t.Fatalf("ban = %+v ok=%v err=%v", s, ok, err)
	}
	if err := d.SetSanction("u2", SanctionTimeout, "ribut", 500, 100); err != nil {
		t.Fatal(err)
	}
	s, ok, err = d.GetSanction("u2", 400)
	if err != nil || !ok || s.Kind != SanctionTimeout || s.Until != 500 {
		t.Fatalf("timeout aktif = %+v ok=%v err=%v", s, ok, err)
	}
	if _, ok, err := d.GetSanction("u2", 500); err != nil || ok {
		t.Fatalf("timeout kedaluwarsa harus hilang: ok=%v err=%v", ok, err)
	}
	if err := d.SetSanction("u3", SanctionTimeout, "expired", 500, 100); err != nil {
		t.Fatal(err)
	}
	list, err := d.ListSanctions(600)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].UserID != "u1" {
		t.Fatalf("list = %+v", list)
	}
	if cleared, err := d.ClearSanction("u1"); err != nil || !cleared {
		t.Fatalf("clear = %v, %v", cleared, err)
	}
	if cleared, err := d.ClearSanction("u1"); err != nil || cleared {
		t.Fatalf("clear kedua = %v, %v", cleared, err)
	}

	count, err := d.AddWarning("u4", "kasar", 100)
	if err != nil || count != 1 {
		t.Fatalf("warn 1 = %d, %v", count, err)
	}
	count, err = d.AddWarning("u4", "spam", 200)
	if err != nil || count != 2 {
		t.Fatalf("warn 2 = %d, %v", count, err)
	}
	warnings, err := d.ListWarnings("u4")
	if err != nil || len(warnings) != 2 || warnings[0].Reason != "spam" || warnings[1].Reason != "kasar" {
		t.Fatalf("warnings = %+v, %v", warnings, err)
	}
	n, err := d.ClearWarnings("u4")
	if err != nil || n != 2 {
		t.Fatalf("clear warnings = %d, %v", n, err)
	}
}
