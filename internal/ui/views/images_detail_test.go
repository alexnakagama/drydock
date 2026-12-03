package views

import (
	"slices"
	"strings"
	"testing"

	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

func TestImageDetailInUse(t *testing.T) {
	e := imagesEnv(t, imageSample(), 160, 30)
	e.selectImage("nginx:latest")

	title, secs, ok := detailOf(t, e.imagesView())
	if !ok || title != "nginx:latest" {
		t.Fatalf("Detail = %q, %v; want nginx:latest, true", title, ok)
	}
	if got, want := sectionTitles(secs), []string{"Image", "Used by"}; !slices.Equal(got, want) {
		t.Errorf("sections %q, want %q", got, want)
	}
	wantTexts(t, secs, "Image", "ID", store.ShortID(imgID('a')))
	// Every tag of the image, whichever row is selected.
	wantTexts(t, secs, "Image", "TAGS", "nginx:1.27", "nginx:latest")
	wantTexts(t, secs, "Image", "SIZE", "187MB")
	wantTexts(t, secs, "Image", "CREATED", "2 weeks ago")
	// Sorted by name, each with its state glyph and tone.
	wantTexts(t, secs, "Used by", "", "○ old", "● web")
	if got, want := detailTones(t, secs, "Used by", ""), []components.Tone{components.ToneDim, components.ToneGood}; !slices.Equal(got, want) {
		t.Errorf("Used by tones %v, want %v", got, want)
	}
}

func TestImageDetailUnused(t *testing.T) {
	e := imagesEnv(t, imageSample(), 160, 30)
	e.selectImage("app:1.0")

	_, secs, ok := detailOf(t, e.imagesView())
	if !ok {
		t.Fatal("no detail for the selected image")
	}
	wantTexts(t, secs, "Image", "TAGS", "app:latest", "app:1.0")
	wantTexts(t, secs, "Used by", "")
	if out := renderedDetail(secs); !containsLine(out, "-") {
		t.Errorf("the users of an unused image are not drawn as -:\n%s", out)
	}
}

func TestImageDetailDangling(t *testing.T) {
	e := imagesEnv(t, imageSample(), 160, 30)
	e.press("a")
	v := e.imagesView()
	var key string
	for k, r := range v.shown {
		if r.dangling && r.img.ID == imgID('f') {
			key = k
		}
	}
	if key == "" || !v.table.Select(key) {
		t.Fatalf("dangling image not listed; screen:\n%s", e.screen())
	}

	title, secs, ok := detailOf(t, v)
	if !ok || title != store.ShortID(imgID('f')) {
		t.Fatalf("Detail = %q, %v; want the short ID", title, ok)
	}
	wantTexts(t, secs, "Image", "TAGS", "<none>")
	wantTexts(t, secs, "Used by", "", "○ builder")
}

func TestImageDetailNoSelection(t *testing.T) {
	e := imagesEnv(t, imageSample(), 160, 30)
	e.press("/")
	e.typeText("nomatch")
	if _, _, ok := detailOf(t, e.imagesView()); ok {
		t.Error("Detail reports a selection while the filter matches nothing")
	}
}

// containsLine reports whether a line of out, trimmed, is exactly s.
func containsLine(out, s string) bool {
	for l := range strings.SplitSeq(out, "\n") {
		if strings.TrimSpace(l) == s {
			return true
		}
	}
	return false
}
