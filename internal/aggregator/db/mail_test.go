package db

import "testing"

func mailSettings() Mail {
	return Mail{Server: "smtp.example.com", Port: 587, Security: "starttls", Login: "viy@example.com", Password: "secret",
		From: "viy@example.com", PageURL: "https://status.example.com/"}
}

func TestMailSettings(t *testing.T) {
	d := temp(t)
	if m, err := d.Mail(ctx); err != nil || m.Server != "" {
		t.Fatal(m, err)
	}
	if err := d.SaveMail(ctx, mailSettings()); err != nil {
		t.Fatal(err)
	}
	// An empty password keeps the stored one, but never hands it to another server or login.
	m := mailSettings()
	m.Password, m.Port = "", 465
	if err := d.SaveMail(ctx, m); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Mail(ctx); got.Password != "secret" || got.PageURL != "https://status.example.com" {
		t.Fatalf("%+v", got)
	}
	for _, change := range []func(*Mail){func(m *Mail) { m.Server = "evil.example.net" }, func(m *Mail) { m.Login = "other" }, func(m *Mail) { m.Security = "none" }} {
		m := mailSettings()
		m.Password = ""
		change(&m)
		invalid(t, d.SaveMail(ctx, m), "password")
	}
	for field, change := range map[string]func(*Mail){
		"server":   func(m *Mail) { m.Server = "smtp example" },
		"port":     func(m *Mail) { m.Port = 0 },
		"security": func(m *Mail) { m.Security = "ssl" },
		"from":     func(m *Mail) { m.From = "viy@example.com\r\nBcc: a@b.cd" },
		"pageUrl":  func(m *Mail) { m.PageURL = "http://status.example.com" },
	} {
		m := mailSettings()
		change(&m)
		invalid(t, d.SaveMail(ctx, m), field)
	}
	local := mailSettings()
	local.Login, local.Password, local.PageURL = "", "", "http://localhost:8080"
	if err := d.SaveMail(ctx, local); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Mail(ctx); got.Password != "" {
		t.Fatal("a password without a login is kept")
	}
	if err := d.DeleteMail(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Mail(ctx); got.Server != "" {
		t.Fatal(got)
	}
}
