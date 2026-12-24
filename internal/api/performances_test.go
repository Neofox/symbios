package api_test

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

const performancesPath = "/v1/worlds/wld_island/performances"

// A single note is enough to exercise the whole command lifecycle.
func performance(n int) contracts.ActionCommand {
	return contracts.ActionCommand{
		CommandID: contracts.CommandID(fmt.Sprintf("cmd_test%04d", n)), WorldID: "wld_island",
		CreatureID: "ent_000001", Issuer: contracts.CommandIssuerMind, ExpiresAtTick: 1000,
		Action: contracts.ActionParams{PlayParams: &contracts.PlayParams{ItemType: "tool.flute",
			Tune: contracts.Tune{Title: new("Test"), EighthMillis: 200, Notes: []contracts.Note{{Pitch: new(int64(60)), Eighths: 1}}}}},
	}
}

func performer(t *testing.T) *island {
	t.Helper()
	data, err := installed()
	if err != nil {
		t.Fatal(err)
	}
	data.Entities = slices.Clone(data.Entities)
	data.Entities[0].Inventory = &contracts.Inventory{Capacity: 16, Items: []contracts.ItemStack{{ItemType: "tool.flute", Quantity: 1}}}
	w := &island{t: t, data: data, log: runtime.NewMemoryEventLog()}
	w.start()
	if err := w.rt.SetMindPresence(t.Context(), "ent_000001", contracts.MindPresenceConnected); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *island) performances(query string, want ...int) {
	w.t.Helper()
	resp, err := http.Get(w.srv.URL + performancesPath + query)
	if err != nil {
		w.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/x-ndjson" {
		w.t.Fatalf("read performances %q: status %d, type %q, error %v", query, resp.StatusCode, resp.Header.Get("Content-Type"), err)
	}
	for _, n := range want {
		line, rest, ok := bytes.Cut(body, []byte("\n"))
		encoded, err := contracts.Encode(performance(n))
		if !ok || err != nil || !bytes.Equal(line, encoded) {
			w.t.Fatalf("performance %d missing, out of order or altered: %v", n, err)
		}
		body = rest
	}
	if len(body) > 0 {
		w.t.Fatalf("unexpected data after %d performances", len(want))
	}
}

func TestPerformancesOnlyAfterCompletion(t *testing.T) {
	w := performer(t)
	submit := func(c contracts.ActionCommand, want contracts.ActionStatus) {
		t.Helper()
		out, err := w.rt.SubmitAction(t.Context(), c)
		if err != nil || out.Status != want {
			t.Fatalf("%s: got %s, want %s: %v", c.CommandID, out.Status, want, err)
		}
	}
	w.performances("")
	first := performance(1)
	submit(first, contracts.ActionStatusAccepted)
	w.ticks(1)
	w.performances("")
	wait := performance(2)
	wait.Action = contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 1000}}
	wait.SupersedesCommandID = &first.CommandID
	submit(wait, contracts.ActionStatusAccepted)
	submit(performance(3), contracts.ActionStatusRejected)
	w.ticks(10)
	submit(performance(4), contracts.ActionStatusAccepted)
	w.ticks(2)
	submit(performance(4), contracts.ActionStatusCompleted) // a duplicate
	w.performances("", 4)
	w.performances("?commandId=cmd_test0004", 4)
	for _, query := range []string{"?commandId=cmd_test0001", "?commandId=cmd_test0002", "?commandId=cmd_test0003", "?commandId=cmd_test0005", "?before=cmd_test0002"} {
		code, raw := get(t, w.srv.URL+performancesPath+query, "")
		mustContract[contracts.APIError](t, code, 404, raw)
	}
	w.crash()
	w.start()
	w.performances("", 4)
	w.performances("?commandId=cmd_test0004", 4)
}

func TestPerformancesPageByCompletion(t *testing.T) {
	w := performer(t)
	for i := range 34 {
		out, err := w.rt.SubmitAction(t.Context(), performance(i))
		if err != nil || out.Status != contracts.ActionStatusAccepted {
			t.Fatalf("%d: %s, %v", i, out.Status, err)
		}
		w.ticks(2)
	}
	var want []int
	for i := range 32 {
		want = append(want, 33-i)
	}
	w.performances("", want...)
	w.performances("?before=cmd_test0002", 1, 0)
	w.performances("?before=cmd_test0000")
	w.performances("?commandId=cmd_test0000", 0)
}

func TestPerformancesCheckQueryAndWorld(t *testing.T) {
	w := newIsland(t)
	for _, query := range []string{"?commandId=", "?before=cmd_bad", "?before=%ff", "?before=%zz", "?other=x", "?commandId=cmd_test0000&commandId=cmd_test0001", "?before=cmd_test0001&commandId=cmd_test0001"} {
		code, raw := get(t, w.srv.URL+performancesPath+query, "")
		mustContract[contracts.APIError](t, code, 400, raw)
	}
	code, raw := get(t, w.srv.URL+"/v1/worlds/wld_other/performances", "")
	mustContract[contracts.APIError](t, code, 404, raw)
}

// The store looks up commands by global ID. A real performance on a different
// island must be indistinguishable from a missing command.
func TestPerformancesStayOnTheirIsland(t *testing.T) {
	w := newIsland(t)
	c := performance(8)
	c.WorldID = "wld_other"
	event := contracts.ActionStatusChangedEvent{CommandID: c.CommandID, Kind: contracts.ActionKindPlay, Status: contracts.ActionStatusCompleted, Issuer: c.Issuer}
	result := contracts.ActionOutcome{CommandID: c.CommandID, WorldID: c.WorldID, CreatureID: c.CreatureID, Kind: event.Kind, Status: event.Status, EventSeqs: []contracts.EventSeq{1}}
	err := w.log.Commit(t.Context(), runtime.Commit{
		WorldID:  c.WorldID,
		Events:   []contracts.WorldEvent{{WorldID: c.WorldID, Seq: 1, Payload: contracts.WorldEventPayload{ActionStatusChangedEvent: &event}}},
		Commands: []runtime.CommandRow{{Command: c, Outcome: result, FirstSeq: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	w.performances("")
	for _, query := range []string{"?commandId=cmd_test0008", "?before=cmd_test0008"} {
		code, raw := get(t, w.srv.URL+performancesPath+query, "")
		mustContract[contracts.APIError](t, code, 404, raw)
	}
}
