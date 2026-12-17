package netcode

import (
	"io"
	"net"
	"testing"
	"time"

	"github.com/mike-moseley/redoubt/internal/core"
	"github.com/mike-moseley/redoubt/internal/protocol"
)

func TestHandleConnClose(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()

	inbound := make(chan core.Event, 1)
	go handleConn(serverConn, inbound)

	clientConn.Write([]byte(`{"Type":"connect", "Payload":{"Name":"alice"}}`))
	<-inbound

	clientConn.Write([]byte("wrong"))
	clientConn.SetReadDeadline(time.Now().Add(1 * time.Second))
	_, err := clientConn.Read(make([]byte, 1))
	if err != io.EOF {
		t.Fatalf("have %v, want %v", err, io.EOF)
	}
}

func TestSessionRegression(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()

	inbound := make(chan core.Event, 1)
	go handleConn(serverConn, inbound)

	clientConn.Write([]byte(`{"Type":"connect", "Payload":{"Name":"alice"}}`))
	event := <-inbound
	connEvent, ok := event.(core.ConnectEvent)
	if !ok {
		t.Fatalf("have %T, want core.ConnectEvent", event)
	}

	session := connEvent.Session
	aliceID := session.ID
	alice := *session.Player
	aliceLoc := *session.Player.Location

	forged := `{
		"Type":"move",
		"Payload":{"Delta":{"X":1, "Y":0}},
		"Session":{
			"ID":"deadbeef-dead-beef-dead-beefdeadbeef",
			"Player":{
				"Name":"evil_alice",
				"Location": {"X":1, "Y":1}
			}
		}
	}`
	var forgedEvent core.Event
	for range 2 {
		clientConn.Write([]byte(forged))
		forgedEvent = <-inbound
	}

	env, ok := forgedEvent.(protocol.ClientEnvelope)
	if !ok {
		t.Fatalf("have %T, want protocol.ClientEnvelope", forgedEvent)
	}
	if env.Session != session {
		t.Fatalf("Session mismatch: have %p, want %p", env.Session, session)
	}
	if env.Session.ID != aliceID {
		t.Errorf("ID mismatch: have %v, want %v", env.Session.ID, aliceID)
	}
	if *env.Session.Player.Location != aliceLoc {
		t.Errorf("Location mismatch: have %v want %v", *env.Session.Player.Location, aliceLoc)
	}
	if env.Session.Player.Name != alice.Name {
		t.Errorf("Name mismatch: have %v, want %v", env.Session.Player.Name, alice.Name)
	}
}
