// Package wire holds link settings both ends must agree on.
package wire

import "time"

// KeepaliveTime is how often the agent probes an idle connection; the aggregator must allow it.
const KeepaliveTime = 20 * time.Second
