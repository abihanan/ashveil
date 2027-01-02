package commands

import "testing"

func TestBusinessCatalog(t *testing.T) {
	list := Businesses()
	if len(list) != 5 {
		t.Fatalf("len(Businesses) = %d, mau 5", len(list))
	}
	if b, ok := FindBusiness("SAWIT"); !ok || b.Price != 1500000 || b.IncomePerHour != 27000 {
		t.Errorf("FindBusiness('SAWIT') = %+v ok=%v", b, ok)
	}
	if _, ok := FindBusiness("fiktif"); ok {
		t.Error("FindBusiness('fiktif') seharusnya false")
	}
	m := BusinessIncomeMap()
	if m["warung"] != 1500 || m["properti"] != 95000 {
		t.Errorf("BusinessIncomeMap = %+v", m)
	}
}
