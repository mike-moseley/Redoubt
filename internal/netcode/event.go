package netcode

import (
	"github.com/mike-moseley/redoubt/internal/core"
	"github.com/mike-moseley/redoubt/internal/protocol"
)

type ClientEvent struct {
	Session *core.Session
	protocol.ClientEnvelope
}

func (c ClientEvent) IsEvent() {
}
