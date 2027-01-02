package commands

import "testing"

func TestKimiaConceptBankMin50(t *testing.T) {
	if len(kimiaConceptBank) < 50 {
		t.Fatalf("len(kimiaConceptBank) = %d, minimal 50 soal", len(kimiaConceptBank))
	}
	for i, e := range kimiaConceptBank {
		if e.question == "" || e.answer == "" || len(e.wrong) != 3 {
			t.Fatalf("entri kimia #%d tidak valid: %+v", i, e)
		}
	}
}
