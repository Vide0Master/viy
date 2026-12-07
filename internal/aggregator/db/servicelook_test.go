package db

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"testing"
)

func TestServiceTranslationsAndLogos(t *testing.T) {
	ctx := context.Background()
	d, err := Open(filepath.Join(t.TempDir(), "viy.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := Service{Name: "Shop", Rule: "all", Translations: map[string]string{"de": "Laden"}}
	var invalid Invalid
	if err := d.SaveService(ctx, &s); !errors.As(err, &invalid) || invalid.Field != "translations" {
		t.Fatal(err)
	}
	s.Translations = map[string]string{"ru": " Магазин ", "uk": ""}
	if err := d.SaveService(ctx, &s); err != nil {
		t.Fatal(err)
	}
	logo := "service-" + strconv.FormatInt(s.ID, 10)
	if err := d.SaveImage(ctx, "service-999", png); !errors.Is(err, ErrNotFound) {
		t.Fatal("a logo of no service", err)
	}
	if err := d.SaveImage(ctx, logo, png); err != nil {
		t.Fatal(err)
	}
	list, err := d.Services(ctx)
	if err != nil || list[0].Translations["ru"] != "Магазин" || len(list[0].Translations) != 1 || list[0].Logo == "" || list[0].LogoDark != "" {
		t.Fatal(list, err)
	}
	// Service logos are no part of the site's own look.
	if a, err := d.Appearance(ctx); err != nil || len(a.Images) != 0 {
		t.Fatal(a, err)
	}

	e, err := d.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteService(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.Image(ctx, logo); !errors.Is(err, ErrNotFound) {
		t.Fatal("the logo outlived its service", err)
	}
	// The service comes back under a new number, and its logo with it.
	if _, err := d.Restore(ctx, e); err != nil {
		t.Fatal(err)
	}
	list, err = d.Services(ctx)
	if err != nil || len(list) != 1 || list[0].ID == s.ID || list[0].Logo == "" || list[0].Translations["ru"] != "Магазин" {
		t.Fatal(list, err)
	}
}
