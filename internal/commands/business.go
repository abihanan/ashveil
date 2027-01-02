package commands

import "strings"

const (
	MaxBusinessUnits = 10
	MaxBusinessHours = 24
)

type BusinessSpec struct {
	Code          string
	Name          string
	Price         int64
	IncomePerHour int64
	Maintenance   int64
}

var businessCatalog = []BusinessSpec{
	{Code: "warung", Name: "🏪 Warung Sembako", Price: 100000, IncomePerHour: 1500, Maintenance: 50},
	{Code: "kafe", Name: "☕ Kedai Kopi", Price: 250000, IncomePerHour: 4000, Maintenance: 120},
	{Code: "laundry", Name: "🧺 Usaha Laundry", Price: 500000, IncomePerHour: 8500, Maintenance: 250},
	{Code: "sawit", Name: "🌴 Kebun Sawit", Price: 1500000, IncomePerHour: 27000, Maintenance: 700},
	{Code: "properti", Name: "🏘️ Kontrakan & Kos", Price: 5000000, IncomePerHour: 95000, Maintenance: 2000},
}

func Businesses() []BusinessSpec {
	out := make([]BusinessSpec, len(businessCatalog))
	copy(out, businessCatalog)
	return out
}

func FindBusiness(raw string) (BusinessSpec, bool) {
	code := strings.ToLower(strings.TrimSpace(raw))
	for _, b := range businessCatalog {
		if b.Code == code {
			return b, true
		}
	}
	return BusinessSpec{}, false
}

func BusinessIncomeMap() map[string]int64 {
	out := make(map[string]int64, len(businessCatalog))
	for _, b := range businessCatalog {
		out[b.Code] = b.IncomePerHour
	}
	return out
}
