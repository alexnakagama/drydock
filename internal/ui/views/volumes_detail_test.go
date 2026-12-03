package views

import (
	"slices"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/volume"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

// volumeDetailEnv starts the volumes view on f with its clock at testNow.
func volumeDetailEnv(t *testing.T, f *dockerfake.Service) *env {
	t.Helper()
	e := volumesEnv(t, f, 160, 30)
	e.volumesView().now = func() time.Time { return testNow }
	return e
}

func TestVolumeDetailInUse(t *testing.T) {
	f := volumeSample()
	f.AddVolume(volume.Volume{Name: "shared", CreatedAt: testNow.Add(-3 * day).Format(time.RFC3339)})
	e := volumeDetailEnv(t, f)
	e.selectVolume("shared")

	title, secs, ok := detailOf(t, e.volumesView())
	if !ok || title != "shared" {
		t.Fatalf("Detail = %q, %v; want shared, true", title, ok)
	}
	if got, want := sectionTitles(secs), []string{"Volume", "Used by"}; !slices.Equal(got, want) {
		t.Errorf("sections %q, want %q", got, want)
	}
	wantTexts(t, secs, "Volume", "DRIVER", "local")
	wantTexts(t, secs, "Volume", "SCOPE", "local")
	wantTexts(t, secs, "Volume", "MOUNTPOINT", "/var/lib/docker/volumes/shared/_data")
	wantTexts(t, secs, "Volume", "CREATED", "3 days ago")
	wantTexts(t, secs, "Used by", "", "○ db", "● web")
	if got, want := detailTones(t, secs, "Used by", ""), []components.Tone{components.ToneDim, components.ToneGood}; !slices.Equal(got, want) {
		t.Errorf("Used by tones %v, want %v", got, want)
	}
}

func TestVolumeDetailUnused(t *testing.T) {
	e := volumeDetailEnv(t, volumeSample())
	e.selectVolume("tmp1")

	_, secs, ok := detailOf(t, e.volumesView())
	if !ok {
		t.Fatal("no detail for the selected volume")
	}
	wantTexts(t, secs, "Used by", "")
}

func TestVolumeDetailUnparsableCreatedAt(t *testing.T) {
	f := dockerfake.New()
	f.AddVolume(volume.Volume{Name: "plugin-vol", Driver: "acme", CreatedAt: "last tuesday\x1b[2J"})
	f.AddContainer(mounting(0, "db", container.StateRunning, "plugin-vol"))
	e := volumeDetailEnv(t, f)
	e.selectVolume("plugin-vol")

	_, secs, _ := detailOf(t, e.volumesView())
	// Shown as the engine reports it, cleaned.
	wantTexts(t, secs, "Volume", "CREATED", "last tuesday�[2J")
	wantTexts(t, secs, "Volume", "MOUNTPOINT") // not reported by the plugin
	wantTexts(t, secs, "Used by", "", "● db")
}

func TestVolumeAge(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ in, want string }{
		{testNow.Add(-2 * time.Hour).Format(time.RFC3339), "2 hours ago"},
		{testNow.Add(-90 * time.Second).Format(time.RFC3339Nano), "About a minute ago"},
		{"2026-11-24T13:00:00+01:00", "Less than a second ago"}, // testNow, in another zone
		{"", ""},
		{"yesterday", "yesterday"},
		{"0001-01-01T00:00:00Z", ""}, // a zero time: not known
		{"1970-01-01T00:00:00Z", ""},
	} {
		if got := volumeAge(tt.in, testNow); got != tt.want {
			t.Errorf("volumeAge(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
