package application

import "github.com/shuichiro-hayafuji/kavalan/internal/finance/domain"

type FactLink struct{ Scheduled, CSV string }
type FactSelection struct {
	Facts    []domain.Fact
	Excluded map[string]string
	Links    []FactLink
}

// SelectFacts は日付未定の行も残し、照会範囲外の照合先は存在だけを示す。
func SelectFacts(entries []domain.Entry, linked map[string]string, since, start, end, category string) FactSelection {
	result := FactSelection{Facts: []domain.Fact{}, Excluded: map[string]string{}}
	visible := make(map[string]bool)
	for _, row := range entries {
		if category != "" && row.Category != category || row.Date != "" && (row.Date < start || row.Date > end) {
			continue
		}
		visible[row.ID] = true
		result.Facts = append(result.Facts, row.Fact)
		switch {
		case linked[row.ID] != "":
			result.Excluded[row.ID] = "CSVの入出金と照合済み"
		case row.Included:
			result.Excluded[row.ID] = "基準残高に反映済み"
		case row.Confidence == "unknown" || row.Date == "" || row.Yen == nil:
			result.Excluded[row.ID] = "確認待ち"
		case row.Date < since:
			result.Excluded[row.ID] = "予測期間外"
		}
	}
	for _, row := range entries {
		id := linked[row.ID]
		if id == "" || (!visible[row.ID] && !visible[id]) {
			continue
		}
		var link FactLink
		if visible[row.ID] {
			link.Scheduled = row.ID
		}
		if visible[id] {
			link.CSV = id
		}
		result.Links = append(result.Links, link)
	}
	return result
}
