package history

import "testing"

func TestCombine(t *testing.T) {
	got := Combine([][]Point{
		{{T: 2, Min: 10, Avg: 10, Max: 10, N: 1}, {T: 1, Fails: 1}},
		{{T: 2, Min: 30, Avg: 30, Max: 30, N: 3}, {T: 1, Min: 5, Avg: 5, Max: 5, N: 1}},
	})
	want := []Point{{T: 1, Min: 5, Avg: 5, Max: 5, N: 1, Fails: 1}, {T: 2, Min: 10, Avg: 25, Max: 30, N: 4}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("%+v", got)
	}
	if got := Combine(nil); got == nil || len(got) != 0 {
		t.Fatal(got)
	}
}
