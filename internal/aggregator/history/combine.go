package history

import "slices"

// Combine draws several checks of a service as one line: points of the same
// moment are added together.
func Combine(series [][]Point) []Point {
	if len(series) == 1 {
		return series[0]
	}
	at := map[int64]Point{}
	for _, list := range series {
		for _, p := range list {
			sum, seen := at[p.T]
			if !seen {
				at[p.T] = p
				continue
			}
			if p.N > 0 {
				if sum.N == 0 {
					sum.Min, sum.Max = p.Min, p.Max
				}
				sum.Min, sum.Max = min(sum.Min, p.Min), max(sum.Max, p.Max)
				sum.Avg = (sum.Avg*float64(sum.N) + p.Avg*float64(p.N)) / float64(sum.N+p.N)
				sum.N += p.N
			}
			sum.Fails += p.Fails
			at[p.T] = sum
		}
	}
	out := []Point{}
	for _, p := range at {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Point) int { return int(a.T - b.T) })
	return out
}
