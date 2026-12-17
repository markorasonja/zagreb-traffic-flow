package server

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

func TestSession(t *testing.T) {
	c, err := city.Zagreb()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	handler, err := NewHandler(ctx, c, 0)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	conn, _, err := websocket.Dial(ctx, strings.Replace(server.URL, "http", "ws", 1)+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 22)

	send := func(m map[string]any) {
		t.Helper()
		if err := wsjson.Write(ctx, conn, m); err != nil {
			t.Fatal(err)
		}
	}
	send(map[string]any{"type": "view", "view": rectangle{MinX: -20000, MinY: -20000, MaxX: 20000, MaxY: 20000}})
	send(map[string]any{"type": "bridge", "bridge": 2, "closed": true})

	var vehicles uint32
	var flow, compared bool
	for vehicles == 0 || !flow || !compared {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case kind == websocket.MessageText:
			var state stateMessage
			if err := json.Unmarshal(data, &state); err != nil {
				t.Fatal(err)
			}
			compared = state.Twin != nil && len(state.Closed) == 1 && state.Closed[0] == 2
		case data[0] == frameMessage:
			vehicles = binary.LittleEndian.Uint32(data[32:])
			if want := 48 + int(vehicles)*12; len(data) < want {
				t.Fatalf("frame with %d vehicles has %d bytes", vehicles, len(data))
			}
		case data[0] == flowMessage:
			flow = true
			if edges := int(binary.LittleEndian.Uint32(data[4:])); edges != len(c.Edges) {
				t.Fatalf("flow has %d roads, want %d", edges, len(c.Edges))
			}
		}
	}
}
