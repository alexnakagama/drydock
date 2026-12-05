package views

import (
	"slices"
	"strings"
	"testing"

	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

// Tests of the header's brand mark, breadcrumb and mode pills, driven by
// the real resource views.

// headerCrumbs returns the brand mark or breadcrumb at the header's left.
func (e *env) headerCrumbs() string { return uitest.HeaderCrumbs(e.header()) }

// Spec "Containers view with stats sorted by memory": the pills all and
// stats, in that order, with no brackets and no sort pill, and the MEM title
// carrying the marker.
func TestHeaderPillsContainersStatsSortedByMem(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 200, 30)
	e.press("a") // all
	e.press("o") // stats on
	e.press("o") // sorted by MEM
	e.until("pills", func() bool { return slices.Contains(e.headerTitles(), "MEM") && len(e.pills()) == 2 })
	if p := e.pills(); !slices.Equal(p, []string{"all", "stats"}) {
		t.Errorf("pills %q, want all, stats", p)
	}
	e.wantMarker("sorted by memory", "MEM", markerDesc)
	if hd := e.header(); strings.ContainsAny(hd, "[]") {
		t.Errorf("header %q has brackets", hd)
	}
	if got := e.headerCrumbs(); got != "drydock" {
		t.Errorf("framed header breadcrumb %q, want drydock", got)
	}
}

// Spec "Application starts on the containers view" and "Breadcrumb without
// a frame": framed, the brand mark in the header and containers in the
// frame title; unframed, the whole breadcrumb in the header.
func TestHeaderBreadcrumbContainers(t *testing.T) {
	e := newEnv(t, mixedContainers(), 100, 30)
	if got := e.headerCrumbs(); got != "drydock" {
		t.Errorf("100x30: header breadcrumb %q, want drydock", got)
	}
	if title, ok := uitest.FrameTitle(e.lines()[2]); !ok || title != "containers" {
		t.Errorf("100x30: frame title %q (%v), want containers", title, ok)
	}
	if got := e.location(); got != "drydock > containers" {
		t.Errorf("100x30: location %q, want drydock > containers", got)
	}
	e.resize(100, 10)
	if got := e.headerCrumbs(); got != "drydock > containers" {
		t.Errorf("100x10: header breadcrumb %q, want drydock > containers", got)
	}
	if p := e.pills(); !slices.Equal(p, []string{"running"}) {
		t.Errorf("100x10: pills %q, want running", p)
	}
}

// Spec "Following logs" and "Resize across the frame threshold", on the
// logs view.
func TestHeaderLogsAcrossFrameThreshold(t *testing.T) {
	e, _, _ := logEnv(t, 30, nil)
	e.resize(100, 30)
	e.openLogs()
	e.until("following", func() bool { return slices.Equal(e.pills(), []string{"following"}) })
	if got := e.headerCrumbs(); got != "drydock" {
		t.Errorf("100x30: header breadcrumb %q, want drydock", got)
	}
	if title, ok := uitest.FrameTitle(e.lines()[2]); !ok || title != "containers > web > logs" {
		t.Errorf("100x30: frame title %q (%v), want containers > web > logs", title, ok)
	}

	e.resize(100, 10)
	if got, want := e.headerCrumbs(), "drydock > containers > web > logs"; got != want {
		t.Errorf("100x10: header breadcrumb %q, want %q", got, want)
	}
	if p := e.pills(); !slices.Equal(p, []string{"following"}) {
		t.Errorf("100x10: pills %q, want following", p)
	}
	if framed(e.lines()) {
		t.Error("100x10: frame still drawn")
	}
	for i, l := range e.lines()[1:] {
		if strings.Contains(l, "containers > web > logs") {
			t.Errorf("100x10: line %d %q still shows the frame title", i+2, l)
		}
	}
}
