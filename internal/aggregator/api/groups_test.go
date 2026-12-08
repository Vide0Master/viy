package api

import (
	"strconv"
	"strings"
	"testing"
)

func TestGroupsOpenByTheirSettings(t *testing.T) {
	e := setup(t)
	s, check, id := e.withService(t)
	group := e.create(t, "groups", `{"name":"Web"}`)
	nextList(t, s)
	fail(t, s, check, 3)
	e.expect(t, "POST", "/api/services/"+strconv.FormatInt(id, 10)+"/move", `{"group":`+strconv.FormatInt(group, 10)+`,"ids":[`+strconv.FormatInt(id, 10)+`]}`, 204, "")
	nextList(t, s)
	p, body := e.page(t)
	if len(p.Groups) != 1 || p.Groups[0].Name != "Web" || p.Groups[0].ID != group || !p.Groups[0].Open || p.builtinOf(p.Groups[0].Worst) != "down" {
		t.Fatal(body)
	}
	number := func(builtin string) int64 {
		t.Helper()
		_, config := e.do(t, "GET", "/api/config", "")
		at := strings.Index(config, `"builtin":"`+builtin+`"`)
		head := config[:at]
		head = head[strings.LastIndex(head, `"id":`)+5:]
		n, err := strconv.ParseInt(strings.TrimRight(head, ", "), 10, 64)
		if err != nil {
			t.Fatal(config)
		}
		return n
	}
	up, down := number("up"), number("down")
	for look, open := range map[string]bool{
		`"display":"collapsed"`: false,
		`"display":"expanded"`:  true,
		// Down is worse than operational, and nothing is worse than down itself.
		`"display":"worse","worseThan":` + strconv.FormatInt(up, 10):   true,
		`"display":"worse","worseThan":` + strconv.FormatInt(down, 10): false,
	} {
		e.expect(t, "PUT", "/api/groups/"+strconv.FormatInt(group, 10), `{"name":"Web",`+look+`}`, 200, `"id"`)
		nextList(t, s)
		if p, body := e.page(t); p.Groups[0].Open != open {
			t.Fatal(look, body)
		}
	}
	e.expect(t, "POST", "/api/logout", "", 204, "")
	e.expect(t, "POST", "/api/services/"+strconv.FormatInt(id, 10)+"/move", `{"group":0,"ids":[1]}`, 401, "")
}
