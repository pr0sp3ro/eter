package mpv

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"testing"
)

func TestWindowMergesAdjacentRanges(t *testing.T) {
	state := CacheState{Ranges: []Range{
		{Start: 1175, End: 1625},
		{Start: 0, End: 1175},
		{Start: 1700, End: 1800},
	}}

	window, ok := state.Window(1200)
	if !ok || window.Start != 0 || window.End != 1625 {
		t.Fatalf("got %+v, %v", window, ok)
	}

	_, ok = state.Window(1650)
	if ok {
		t.Fatal("a position in a gap must not have a window")
	}
}

// TestCommandRepliesWhileEventsQueue checks that unread events never block
// replies, which would deadlock the interface while it waits for a reply.
func TestCommandRepliesWhileEventsQueue(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "mpv.sock")

	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	defer listener.Close()

	go fakeMpv(listener, 1000)

	client, err := Dial(socket)
	if err != nil {
		t.Fatal(err)
	}

	defer client.Close()

	var volume float64

	err = client.Get("volume", &volume)
	if err != nil || volume != 42 {
		t.Fatalf("Get = %v, %v", volume, err)
	}

	_, err = client.Command("bad")
	if err == nil {
		t.Fatal("expected an error reply")
	}

	event, ok := client.NextEvent()
	if !ok || event.Event != "property-change" || event.Name != "pause" {
		t.Fatalf("unexpected event %+v", event)
	}
}

// fakeMpv answers each request after flooding the connection with events.
func fakeMpv(listener net.Listener, events int) {
	conn, err := listener.Accept()
	if err != nil {
		return
	}

	defer conn.Close()

	scanner := bufio.NewScanner(conn)

	for scanner.Scan() {
		var request struct {
			Command   []any `json:"command"`
			RequestID int64 `json:"request_id"`
		}

		json.Unmarshal(scanner.Bytes(), &request)

		for range events {
			fmt.Fprintln(conn, `{"event":"property-change","id":1,"name":"pause","data":false}`)
		}

		events = 0

		if request.Command[0] == "bad" {
			fmt.Fprintf(conn, `{"request_id":%d,"error":"invalid parameter"}`+"\n", request.RequestID)
			continue
		}

		fmt.Fprintf(conn, `{"request_id":%d,"error":"success","data":42}`+"\n", request.RequestID)
	}
}
