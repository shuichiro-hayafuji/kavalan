package dayplan

// TaskOption は本人が選択できる元タスクの照合に必要な情報。
type TaskOption struct{ ID, Title, Due, Revision string }

// LinkSources は指定されたタスクを全件照合する。タイトルが同じでも別のIDは補完しない。
func (d Day) LinkSources(list string, links map[string]string, options []TaskOption) (map[string][]Source, error) {
	sources := map[string][]Source{}
	if len(links) == 0 {
		return sources, nil
	}
	if list == "" {
		return nil, ErrSelection
	}
	byID := map[string]TaskOption{}
	repeated := map[string]bool{}
	for _, o := range options {
		if _, ok := byID[o.ID]; ok {
			repeated[o.ID] = true
		}
		byID[o.ID] = o
	}
	for _, a := range d.Activities {
		id, ok := links[a.Title]
		if !ok {
			continue
		}
		o, found := byID[id]
		if !found || id == "" || repeated[id] || o.Revision == "" || o.Title != a.Title || o.Due != a.Due {
			return nil, ErrSelection
		}
		if a.ID == "" || sources[a.ID] != nil {
			return nil, ErrPlan
		}
		repeated[id] = true
		sources[a.ID] = []Source{{ListID: list, TaskID: id, Title: o.Title, Revision: o.Revision}}
	}
	if len(sources) != len(links) {
		return nil, ErrPlan
	}
	return sources, nil
}

func (r Review) MatchesDeletion(ids []string) bool {
	if len(ids) != len(r.Delete) {
		return false
	}
	for i, src := range r.Delete {
		if src.TaskID == "" || src.TaskID != ids[i] {
			return false
		}
	}
	return true
}

// ConfirmationSources は今回の予定または削除に関わる元タスクだけを選ぶ。
// 休止や見送りで操作しないタスクの変更は、ほかの予定の確定を妨げない。
func (r Review) ConfirmationSources(sources map[string][]Source) []Source {
	selected := append([]Source(nil), r.Delete...)
	for _, event := range r.Events {
		selected = append(selected, sources[event.ID]...)
	}
	return selected
}

// SourcesCurrent は提案時の元タスクと未完了一覧を照合する。
func (d Day) SourcesCurrent(list string, selected []Source, options []TaskOption) bool {
	links := map[string]string{}
	expected := map[string]Source{}
	for _, s := range selected {
		if s.ListID != list || links[s.Title] != "" {
			return false
		}
		links[s.Title] = s.TaskID
		expected[s.TaskID] = s
	}
	current, err := d.LinkSources(list, links, options)
	if err != nil {
		return false
	}
	for _, tasks := range current {
		if len(tasks) != 1 || expected[tasks[0].TaskID] != tasks[0] {
			return false
		}
	}
	return true
}
