package db

import "testing"

func TestHowAServiceShowsItsPicture(t *testing.T) {
	d := temp(t)
	s := service(httpCheck())
	save(t, d, &s)
	if got := services(t, d)[0]; got.Art != "logo" || got.Side != "left" {
		t.Fatal(got.Art, got.Side)
	}
	s.Art, s.Side = "banner", "center"
	save(t, d, &s)
	if got := services(t, d)[0]; got.Art != "banner" || got.Side != "center" {
		t.Fatal(got.Art, got.Side)
	}
	for _, bad := range [][2]string{{"icon", "left"}, {"banner", "top"}, {"logo", "center"}} {
		next := s
		next.Art, next.Side = bad[0], bad[1]
		if d.SaveService(ctx, &next) == nil {
			t.Fatal("accepted", bad)
		}
	}
}
