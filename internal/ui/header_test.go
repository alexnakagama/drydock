package ui

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

// headerCrumbs returns the brand mark or breadcrumb at the header's left.
func (h *harness) headerCrumbs() string { return uitest.HeaderCrumbs(h.header()) }

// pushDetail pushes a detail view with crumbs and indicators inds on the
// containers view, connected, at width x height, and returns its harness.
func pushDetail(t *testing.T, width, height int, crumbs, inds []string) *harness {
	t.Helper()
	h := newHarness(t)
	h.update(store.ConnectionMsg{State: store.StateConnected})
	h.send(Push(&detailView{crumbs: crumbs, inds: inds}))
	h.update(tea.WindowSizeMsg{Width: width, Height: height})
	return h
}

// Spec "Breadcrumb without a frame".
func TestHeaderBreadcrumbWithoutFrame(t *testing.T) {
	h := newHarness(t)
	h.update(tea.WindowSizeMsg{Width: 100, Height: 10})
	if h.m.showFrame() {
		t.Fatal("frame drawn at 100x10")
	}
	if got, want := h.headerCrumbs(), "drydock > containers"; got != want {
		t.Errorf("header breadcrumb %q, want %q", got, want)
	}
}

// Spec "Resize across the frame threshold": the header holds the brand
// mark and the pills while framed, the whole breadcrumb and the same pills
// without the frame, and the frame title goes with the frame.
func TestHeaderBreadcrumbAcrossFrameThreshold(t *testing.T) {
	h := pushDetail(t, 100, 30, []string{"web", "logs"}, []string{"following"})
	if got := h.headerCrumbs(); got != "drydock" {
		t.Errorf("framed: header breadcrumb %q, want only drydock", got)
	}
	if title, ok := uitest.FrameTitle(h.frameTopLine()); !ok || title != "containers > web > logs" {
		t.Errorf("framed: frame title %q (%v), want containers > web > logs", title, ok)
	}
	if p := h.pills(); !slices.Equal(p, []string{"following"}) {
		t.Errorf("framed: pills %q, want following", p)
	}

	h.update(tea.WindowSizeMsg{Width: 100, Height: 10})
	if got, want := h.headerCrumbs(), "drydock > containers > web > logs"; got != want {
		t.Errorf("unframed: header breadcrumb %q, want %q", got, want)
	}
	if p := h.pills(); !slices.Equal(p, []string{"following"}) {
		t.Errorf("unframed: pills %q, want following", p)
	}
	for i, l := range strings.Split(h.screen(), "\n") {
		if i == 0 {
			continue // the header shows the whole breadcrumb now
		}
		if _, ok := uitest.FrameTitle(l); ok || strings.Contains(l, "containers > web > logs") {
			t.Errorf("unframed: line %d %q still shows the frame title", i+1, l)
		}
	}
	if got, want := h.location(), "drydock > containers > web > logs"; got != want {
		t.Errorf("location %q, want %q", got, want)
	}
}

// Spec "Framed root view": the header's left side is the brand mark alone,
// bold in the accent color.
func TestHeaderBrandMarkFramed(t *testing.T) {
	h := newHarnessAt(t, "networks")
	st := components.Styles
	header, _, _ := strings.Cut(h.m.render(), "\n")
	if want := st.HeaderBar.Render(" ") + st.Crumb.Render("drydock"); !strings.HasPrefix(header, want) {
		t.Errorf("header %q, want it to start with the brand mark %q", header, want)
	}
	if !st.Crumb.GetBold() || st.Crumb.GetForeground() != st.FrameTitle.GetForeground() {
		t.Error("the brand mark's style is not bold in the accent color")
	}
	if got := h.headerCrumbs(); got != "drydock" {
		t.Errorf("header breadcrumb %q, want drydock and not drydock > networks", got)
	}
	if strings.Contains(h.header(), ">") {
		t.Errorf("header %q shows a breadcrumb separator", h.header())
	}
}

// Spec "Unframed drill-down": the brand mark and the last segment bold in
// the accent color, the segments between them muted.
func TestHeaderBrandMarkUnframedDrillDown(t *testing.T) {
	h := newHarnessAt(t, "volumes")
	h.send(Push(&detailView{crumbs: []string{"pgdata", "inspect"}}))
	h.update(tea.WindowSizeMsg{Width: 100, Height: 10})
	st := components.Styles
	header, _, _ := strings.Cut(h.m.render(), "\n")
	want := st.HeaderBar.Render(" ") + st.Crumb.Render("drydock") + st.Breadcrumb.Render(" > volumes > pgdata > ") + st.Crumb.Render("inspect")
	if !strings.HasPrefix(header, want) {
		t.Errorf("header %q, want it to start with %q", header, want)
	}
}

// Spec "Following logs": framed, the header reads drydock and the pill.
func TestHeaderPillFollowing(t *testing.T) {
	h := pushDetail(t, 100, 30, []string{"web", "logs"}, []string{"following"})
	want := " drydock  following " + strings.Repeat(" ", 68) + "● connected "
	if got := h.headerAt(100); got != want {
		t.Errorf("header %q, want %q", got, want)
	}
	if strings.ContainsAny(h.header(), "[]") {
		t.Errorf("header %q has brackets", h.header())
	}
}

// Spec "Header mode pills": each indicator is a HeaderPill, without
// brackets, in order, on a background other than the bar's.
func TestHeaderPillsStyled(t *testing.T) {
	h := pushDetail(t, 100, 30, []string{"web"}, []string{"all", "stats", "sort mem"})
	if p := h.pills(); !slices.Equal(p, []string{"all", "stats", "sort mem"}) {
		t.Errorf("pills %q, want all, stats, sort mem", p)
	}
	st := components.Styles
	header, _, _ := strings.Cut(h.m.render(), "\n")
	sp := st.HeaderBar.Render(" ")
	want := sp + st.Crumb.Render("drydock") + sp + st.HeaderPill.Render("all") + sp + st.HeaderPill.Render("stats") + sp + st.HeaderPill.Render("sort mem")
	if !strings.HasPrefix(header, want) {
		t.Errorf("header %q, want it to start with %q", header, want)
	}
	if st.HeaderPill.GetBackground() == st.HeaderBar.GetBackground() {
		t.Error("HeaderPill is on the bar's background")
	}
	if strings.ContainsAny(h.header(), "[]") {
		t.Errorf("header %q has brackets", h.header())
	}
}

// Spec "Without color" (Header mode pills): the padding keeps the words
// apart once the color is gone.
func TestHeaderPillsNoColor(t *testing.T) {
	env := []string{"NO_COLOR=1", "TERM=xterm-256color"}
	prof := colorprofile.Env(env)
	if prof > colorprofile.Ascii {
		t.Fatalf("NO_COLOR gives profile %v, want Ascii or less", prof)
	}
	h := pushDetail(t, 100, 30, []string{"web"}, []string{"running", "stats"})
	header, _, _ := strings.Cut(h.m.render(), "\n")
	var buf bytes.Buffer
	w := &colorprofile.Writer{Forward: &buf, Profile: prof}
	if _, err := w.Write([]byte(header)); err != nil {
		t.Fatal(err)
	}
	got := ansi.Strip(buf.String())
	if want := " drydock  running   stats  "; !strings.HasPrefix(got, want) {
		t.Errorf("no-color header %q, want it to start with %q", got, want)
	}
}

// headerPills drops whole pills from the last one, the filter's last of
// all, and never cuts one.
func TestHeaderPillsFit(t *testing.T) {
	// Widths, each with its leading space: " all " 6, " stats " 8,
	// " sort mem " 11, " running " 10, " /pos " 7.
	for _, tc := range []struct {
		name string
		inds []string
		room int
		want string
	}{
		{"all fit", []string{"all", "stats", "sort mem"}, 25, "  all   stats   sort mem "},
		{"last dropped", []string{"all", "stats", "sort mem"}, 24, "  all   stats "},
		{"two dropped", []string{"all", "stats", "sort mem"}, 13, "  all "},
		{"none fit", []string{"all", "stats", "sort mem"}, 5, ""},
		{"no room", []string{"all"}, -3, ""},
		// Spec "Filter pill kept longest".
		{"filter kept", []string{"running", "stats", "/pos"}, 24, "  running   /pos "},
		{"filter alone", []string{"running", "stats", "/pos"}, 16, "  /pos "},
		{"filter dropped last", []string{"running", "stats", "/pos"}, 6, ""},
		{"filter first", []string{"/pos", "running", "stats"}, 17, "  /pos   running "},
		{"empty indicator", []string{"", "all", "\x1b[31m", "  "}, 6, "  all "},
		{"spaces trimmed", []string{" /foo "}, 7, "  /foo "},
		{"long indicator", []string{strings.Repeat("x", 40)}, 33, "  " + strings.Repeat("x", maxPillWidth-1) + "… "},
		{"no indicators", nil, 50, ""},
	} {
		got := headerPills(tc.inds, tc.room)
		if plain := ansi.Strip(got); plain != tc.want {
			t.Errorf("%s: headerPills(%q, %d) = %q, want %q", tc.name, tc.inds, tc.room, plain, tc.want)
		}
		if w := ansi.StringWidth(got); w > max(tc.room, 0) {
			t.Errorf("%s: %d cells for a room of %d", tc.name, w, tc.room)
		}
	}
}

// Spec "Header fits the terminal width", on the header itself: framed at
// 40 columns, the gap is 28 cells after `● connected` and its spaces, and
// the brand mark takes 8 of them.
func TestHeaderPillsDropped(t *testing.T) {
	t.Run("pills dropped from the end", func(t *testing.T) {
		h := pushDetail(t, 40, 30, []string{"web"}, []string{"all", "stats", "sort mem"})
		hd := h.headerAt(40)
		if p := h.pills(); !slices.Equal(p, []string{"all", "stats"}) {
			t.Errorf("pills %q, want all and stats", p)
		}
		if strings.Contains(hd, "sort") || strings.Contains(hd, "mem") {
			t.Errorf("header %q shows part of sort mem", hd)
		}
	})
	t.Run("filter pill kept longest", func(t *testing.T) {
		h := pushDetail(t, 40, 30, []string{"web"}, []string{"running", "stats", "/pos"})
		hd := h.headerAt(40)
		if p := h.pills(); !slices.Equal(p, []string{"running", "/pos"}) {
			t.Errorf("pills %q, want running and /pos", p)
		}
		if strings.Contains(hd, "stats") {
			t.Errorf("header %q shows stats", hd)
		}
	})
	// Spec "Breadcrumb shortened last": unframed at 39 columns the gap is
	// 27 cells, too few for ` drydock > containers > web > logs` (34).
	t.Run("breadcrumb shortened last", func(t *testing.T) {
		h := pushDetail(t, 39, 30, []string{"web", "logs"}, []string{"following"})
		if h.m.showFrame() {
			t.Fatal("frame drawn at 39 columns")
		}
		hd := h.headerAt(39)
		if p := h.pills(); len(p) != 0 {
			t.Errorf("pills %q, want none", p)
		}
		if strings.Contains(hd, "following") {
			t.Errorf("header %q shows part of the pill", hd)
		}
		if crumbs := h.headerCrumbs(); !strings.HasPrefix(crumbs, "drydock > containers > ") || !strings.HasSuffix(crumbs, "…") {
			t.Errorf("header breadcrumb %q, want drydock > containers > … cut with an ellipsis", crumbs)
		}
	})
}
