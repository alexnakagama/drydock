package views

import (
	"slices"
	"testing"

	"github.com/moby/moby/api/types/container"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

func TestProjectDetailPartial(t *testing.T) {
	f := dockerfake.New()
	shop := func(svc string) dockerfake.Compose {
		return dockerfake.Compose{Project: "shop", Service: svc, WorkingDir: testHome + "/src/shop"}
	}
	f.AddContainer(composeCtr(0, "web", "nginx:1.27", container.StateRunning, "Up 5 minutes", shop("web")))
	f.AddContainer(composeCtr(1, "db", "postgres:16", container.StateExited, "Exited (0) 1 hour ago", shop("database")))
	e := projectsEnv(t, f, 160, 30)
	e.selectProject("shop")

	title, secs, ok := detailOf(t, e.projectsView())
	if !ok || title != "shop" {
		t.Fatalf("Detail = %q, %v; want shop, true", title, ok)
	}
	if got, want := sectionTitles(secs), []string{"Project", "Services"}; !slices.Equal(got, want) {
		t.Errorf("sections %q, want %q (no One-off section without one-off containers)", got, want)
	}
	wantTexts(t, secs, "Project", "STATE", "◐ partial")
	if got := detailTones(t, secs, "Project", "STATE"); !slices.Equal(got, []components.Tone{components.ToneWarn}) {
		t.Errorf("STATE tone %v, want the partial tone", got)
	}
	wantTexts(t, secs, "Project", "RUNNING", "1/2")
	wantTexts(t, secs, "Project", "WORKING DIR", "~/src/shop")
	// In name order; the services line up after the names.
	wantTexts(t, secs, "Services", "", "○ db  database", "● web web")
	if got, want := detailTones(t, secs, "Services", ""), []components.Tone{components.ToneDim, components.ToneGood}; !slices.Equal(got, want) {
		t.Errorf("Services tones %v, want %v", got, want)
	}
}

func TestProjectDetailOneOff(t *testing.T) {
	e := projectsEnv(t, projectSample(), 160, 30)
	e.selectProject("myapp")

	_, secs, _ := detailOf(t, e.projectsView())
	if got, want := sectionTitles(secs), []string{"Project", "Services", "One-off"}; !slices.Equal(got, want) {
		t.Fatalf("sections %q, want %q", got, want)
	}
	wantTexts(t, secs, "Project", "RUNNING", "2/3")
	wantTexts(t, secs, "Services", "", "● myapp-db-1     db", "● myapp-web-1    web", "○ myapp-worker-1 worker")
	wantTexts(t, secs, "One-off", "", "● myapp-web-run-1a2b web")

	// A project with nothing but a one-off container and no working dir.
	e.selectProject("tools")
	_, secs, _ = detailOf(t, e.projectsView())
	wantTexts(t, secs, "Project", "RUNNING", "0/0")
	wantTexts(t, secs, "Project", "WORKING DIR", noWorkingDir)
	wantTexts(t, secs, "Services", "")
	wantTexts(t, secs, "One-off", "", "○ tools-cli-run-9f8e cli")
}

func TestProjectDetailUsesCachedSummaries(t *testing.T) {
	e := projectsEnv(t, projectSample(), 160, 30)
	v := e.projectsView()
	e.selectProject("blog")
	// Detail reads the summaries refresh cached: replacing the cached one
	// shows in the pane, which a rebuild from the snapshot would not.
	p := v.shown["blog"]
	p.WorkingDir = "/cached"
	v.shown["blog"] = p
	_, secs, _ := detailOf(t, v)
	wantTexts(t, secs, "Project", "WORKING DIR", "/cached")
}
