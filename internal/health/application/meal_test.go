package application

import (
	"github.com/shuichiro-hayafuji/kavalan/internal/health/domain"
	"testing"
)

func TestLink(t *testing.T) {
	const date = "2032-02-29"
	lot := domain.Lot{ID: "lot", Bought: date, Items: []domain.Food{{ID: "item", Name: "パン", Unit: "個", Units: 1000}}}
	lots := []domain.Lot{lot}
	purchases := map[string]string{"one": date, "other": "2032-03-01"}
	if i, err := Link(lots, nil, purchases, lot.ID, "", "one", false); err != nil || i != 0 || lots[0].PurchaseID != "" {
		t.Fatal(i, err)
	}
	if _, err := Link(lots, nil, purchases, lot.ID, "", "other", false); err == nil {
		t.Fatal("wrong day")
	}
	lots = append(lots, domain.Lot{ID: "another", Bought: date, PurchaseID: "one", Items: []domain.Food{{ID: "b", Name: "パン", Unit: "個", Units: 1000}}})
	if _, err := Link(lots, nil, purchases, lot.ID, "", "one", false); err == nil || lots[0].PurchaseID != "" {
		t.Fatal("duplicate")
	}
}
