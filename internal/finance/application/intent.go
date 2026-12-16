package application

// ForecastWindow は明細や残高を含まない、取り込み対象の版と予測期間。
type ForecastWindow struct {
	Version, Start, End string
}

// FactIntent は説明から抽出した一件の入力意図。本人が対象を選ぶまでIDは付けない。
type FactIntent struct {
	// 元の日付を省いた翌月指定。0なら変更前と同じ日を使う。
	NextMonthDay                 *int
	NetIncome, DebitOnly         bool
	Category, OriginalDate, Date string
	Yen                          *int64
	Update, Confirm              bool
}
