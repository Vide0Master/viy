package notify

import (
	"context"
	"testing"
)

func TestInternalStatusIsToldAndMarked(t *testing.T) {
	e := bound(t)
	statuses, err := e.db.Statuses(context.Background())
	e.check(err)
	for _, s := range statuses {
		if s.Builtin == "slow" {
			s.Internal = true
			e.check(e.db.SaveStatus(context.Background(), &s))
		}
	}
	e.load()
	e.report(true, 900, 4)
	e.sent(isSlow + " (внутреннее)")
	e.report(true, 10, 3)
	e.sent(isSlow+" (внутреннее)", isUp)
}
