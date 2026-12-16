package insights

// CheckCount 以检查名和原始任务归并全周回执，人工质疑另列。
type CheckCount struct {
	// Name 为原始检查名。
	Name string `json:"name"`
	// Total 有有效检查回执的独立任务数。
	Total int `json:"total"`
	// Failed 有未排除失败的任务数。
	Failed int `json:"failed"`
	// Questioned 人工提出反例的独立任务数。
	Questioned int `json:"questioned"`
}

// SummarizeChecks 在分页之前按同一检查和任务去重，按首次出现排序。
func SummarizeChecks(rows []Check) []CheckCount {
	var out []CheckCount
	indices := map[string]int{}
	seen := map[[2]string]bool{}
	for _, c := range rows {
		key := [2]string{c.Name, c.Origin}
		if seen[key] {
			continue
		}
		seen[key] = true
		i, ok := indices[c.Name]
		if !ok {
			i = len(out)
			indices[c.Name] = i
			out = append(out, CheckCount{Name: c.Name})
		}
		out[i].Total++
		if c.Failed {
			out[i].Failed++
		}
		if c.Questioned {
			out[i].Questioned++
		}
	}
	return out
}
