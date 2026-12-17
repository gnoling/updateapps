package cli

import (
	"encoding/json"
	"io"
	"time"

	"github.com/gnoling/updateapps/internal/def"
	"github.com/gnoling/updateapps/internal/engine"
)

// jsonEvent is one line of --json output: an app's progress or result, or the
// run summary. Other front ends (the mintupdate source in contrib/) read it.
type jsonEvent struct {
	Event       string `json:"event"`           // engine kind name, e.g. Downloading, NewVersion, Installed, Failed, RunFinished
	Final       bool   `json:"final,omitempty"` // the app's last event
	ID          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Version     string `json:"version,omitempty"`
	Previous    string `json:"previous,omitempty"`
	Message     string `json:"message,omitempty"`
	Setup       string `json:"setup,omitempty"` // what a first install still needs from the user
	Homepage    string `json:"homepage,omitempty"`
	Install     string `json:"install,omitempty"` // install type, e.g. file, deb, flatpak
	Category    string `json:"category,omitempty"`
	Bytes       int64  `json:"bytes,omitempty"` // Downloading
	Total       int64  `json:"total,omitempty"` // Downloading; -1 if unknown

	Summary *jsonSummary `json:"summary,omitempty"`
}

type jsonSummary struct {
	Total     int     `json:"total"`
	Updated   int     `json:"updated"`
	UpToDate  int     `json:"up_to_date"`
	Failed    int     `json:"failed"`
	Skipped   int     `json:"skipped"`
	Action    int     `json:"action_needed"`
	Cancelled bool    `json:"cancelled"`
	Seconds   float64 `json:"seconds"`
}

// jsonRenderer writes one JSON object per line: progress worth showing, each
// finished job, and the summary. Queued and Checking are left out, so a check
// prints only results.
type jsonRenderer struct {
	enc       *json.Encoder
	apps      map[string]*def.App
	lastBytes map[string]time.Time
}

// progressEvery throttles Downloading lines per app.
const progressEvery = time.Second

func newJSONRenderer(w io.Writer, apps []*def.App) *jsonRenderer {
	m := make(map[string]*def.App, len(apps))
	for _, a := range apps {
		m[a.ID] = a
	}
	return &jsonRenderer{enc: json.NewEncoder(w), apps: m, lastBytes: map[string]time.Time{}}
}

func (r *jsonRenderer) Drain(events <-chan engine.Event) engine.Summary {
	var sum engine.Summary
	for ev := range events {
		switch {
		case ev.Kind == engine.RunFinished:
			sum = *ev.Summary
			r.enc.Encode(jsonEvent{Event: ev.Kind.String(), Summary: &jsonSummary{
				Total: sum.Total, Updated: sum.Updated, UpToDate: sum.UpToDate, Failed: sum.Failed,
				Skipped: sum.Skipped, Action: sum.Action, Cancelled: sum.Cancelled,
				Seconds: sum.Elapsed.Seconds(),
			}})
		case ev.Kind == engine.Finalizing:
			r.enc.Encode(jsonEvent{Event: ev.Kind.String(), Message: ev.Message})
		case ev.Final:
			out := jsonEvent{
				Event: ev.Kind.String(), Final: true, ID: ev.AppID, Name: ev.Name, Description: ev.Description,
				Version: ev.Version, Previous: ev.Previous, Message: ev.Message, Setup: ev.Setup,
			}
			if a := r.apps[ev.AppID]; a != nil {
				out.Homepage = a.HomepageURL()
				out.Install = a.Install.Type
				out.Category = a.Category
			}
			r.enc.Encode(out)
		case ev.Kind == engine.Downloading:
			now := time.Now()
			if now.Sub(r.lastBytes[ev.AppID]) < progressEvery && ev.Bytes != ev.Total {
				continue
			}
			r.lastBytes[ev.AppID] = now
			r.progress(ev)
		case ev.Kind == engine.Extracting || ev.Kind == engine.Building || ev.Kind == engine.Pending || ev.Kind == engine.PostHooks:
			r.progress(ev)
		}
	}
	return sum
}

func (r *jsonRenderer) progress(ev engine.Event) {
	r.enc.Encode(jsonEvent{Event: ev.Kind.String(), ID: ev.AppID, Name: ev.Name, Version: ev.Version,
		Message: ev.Message, Bytes: ev.Bytes, Total: ev.Total})
}
