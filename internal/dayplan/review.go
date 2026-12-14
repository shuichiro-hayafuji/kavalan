package dayplan

import "errors"

var ErrSelection = errors.New("元のタスクか、中優先度の活動をタスクに残すかを確認してください")

// Source は本人が指定した元タスクの候補。件名だけで自動選択しない。
type Source struct{ ListID, TaskID, Title, Revision string }

type Review struct {
	Events  []Decision
	Delete  []Source
	Create  []Activity
	History Outcome
}

// ReviewChanges は確定前の表示専用。途中の変更は参照せず、最初の案と最終案を比べる。
func ReviewChanges(initial, final Plan, sources map[string][]Source, keep map[string]bool) (Review, error) {
	var review Review
	original := map[string]Decision{}
	for _, v := range initial.Decisions {
		original[v.ID] = v
	}
	accepted := map[string]Activity{}
	for _, a := range initial.Suggestions {
		accepted[a.ID] = a
	}
	refs := map[[2]string]int{}
	for _, tasks := range sources {
		for _, task := range tasks {
			refs[[2]string{task.ListID, task.TaskID}]++
		}
	}
	choices := 0
	for _, v := range final.Decisions {
		prev, known := original[v.ID]
		if a, ok := accepted[v.ID]; !known && (!ok || a.Title != v.Title || a.Priority != v.Priority) {
			return Review{}, ErrPlan
		}
		if known {
			if prev.Priority != v.Priority || prev.Title != v.Title {
				return Review{}, ErrPlan
			}
			if prev.Priority == High && (prev.When == nil || v.When == nil || *prev.When != *v.When) {
				return Review{}, ErrPlan
			}
			delete(original, v.ID)
		} else {
			delete(accepted, v.ID)
		}
		if v.When != nil {
			review.Events = append(review.Events, v)
			continue
		}
		if !known || prev.When == nil {
			continue
		}
		tasks, linked := sources[v.ID]
		if linked {
			if len(tasks) != 1 {
				return Review{}, ErrSelection
			}
			s := tasks[0]
			key := [2]string{s.ListID, s.TaskID}
			if s.ListID == "" || s.TaskID == "" || s.Title == "" || s.Revision == "" || refs[key] != 1 {
				return Review{}, ErrSelection
			}

		}
		if v.Priority == Medium {
			retain, explicit := keep[v.ID]
			if !explicit {
				return Review{}, ErrSelection
			}
			choices++
			if retain && !linked {
				review.Create = append(review.Create, v.Activity)
			}
			// 元タスクの削除を許すのは入れ替えで外した低優先度だけ。
		} else if v.Priority == Low && linked {
			review.Delete = append(review.Delete, tasks[0])
		}
	}
	if len(original) > 0 || choices != len(keep) || len(review.Events) == 0 {
		return Review{}, ErrPlan
	}
	review.History = final.Outcome()
	return review, nil
}
