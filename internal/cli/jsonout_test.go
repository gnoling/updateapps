package cli

import (
	"bytes"
	"testing"
	"time"

	"github.com/gnoling/updateapps/internal/def"
	"github.com/gnoling/updateapps/internal/engine"
)

func TestJSONOutput(t *testing.T) {
	apps := []*def.App{{ID: "gearboy", Category: "emulators",
		Source:  def.Source{Type: def.SourceGitHubRelease, Repo: "drhelius/Gearboy"},
		Install: def.Install{Type: def.InstallFile}}}
	ch := make(chan engine.Event, 8)
	ch <- engine.Event{Kind: engine.Checking, AppID: "gearboy"}
	ch <- engine.Event{Kind: engine.Downloading, AppID: "gearboy", Name: "Gearboy", Bytes: 10, Total: 100}
	ch <- engine.Event{Kind: engine.Downloading, AppID: "gearboy", Name: "Gearboy", Bytes: 50, Total: 100} // throttled
	ch <- engine.Event{Kind: engine.Downloading, AppID: "gearboy", Name: "Gearboy", Bytes: 100, Total: 100}
	ch <- engine.Event{Kind: engine.NewVersion, Final: true, AppID: "gearboy", Name: "Gearboy", Version: "3.8.16", Previous: "3.8.15"}
	ch <- engine.Event{Kind: engine.Failed, Final: true, AppID: "gone", Name: "Gone", Message: "404"}
	ch <- engine.Event{Kind: engine.RunFinished, Summary: &engine.Summary{Total: 2, Updated: 1, Failed: 1, Elapsed: 1500 * time.Millisecond}}
	close(ch)
	var buf bytes.Buffer
	sum := newJSONRenderer(&buf, apps).Drain(ch)
	want := `{"event":"Downloading","id":"gearboy","name":"Gearboy","bytes":10,"total":100}
{"event":"Downloading","id":"gearboy","name":"Gearboy","bytes":100,"total":100}
{"event":"NewVersion","final":true,"id":"gearboy","name":"Gearboy","version":"3.8.16","previous":"3.8.15","homepage":"https://github.com/drhelius/Gearboy","install":"file","category":"emulators"}
{"event":"Failed","final":true,"id":"gone","name":"Gone","message":"404"}
{"event":"RunFinished","summary":{"total":2,"updated":1,"up_to_date":0,"failed":1,"skipped":0,"action_needed":0,"cancelled":false,"seconds":1.5}}
`
	if buf.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", buf.String(), want)
	}
	if sum.Failed != 1 {
		t.Errorf("summary: %+v", sum)
	}
}
