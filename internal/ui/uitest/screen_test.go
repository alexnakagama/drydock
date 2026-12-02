package uitest

import (
	"slices"
	"strings"
	"testing"
)

func TestLocation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		screen []string
		want   string
	}{
		{
			name: "unframed",
			screen: []string{
				" drydock > containers > web > logs [following]      ● connected ",
				" 1 containers  2 images",
				"line 1",
			},
			want: "drydock > containers > web > logs",
		},
		{
			name: "framed, whole breadcrumb in the header",
			screen: []string{
				" drydock > containers > web > logs [following]      ● connected ",
				" 1 containers  2 images",
				"╭─ web > logs ─────────────── 1-8/40 · 20% ─╮",
			},
			want: "drydock > containers > web > logs",
		},
		{
			name: "framed, brand mark and pills in the header",
			screen: []string{
				" drydock  following                           ● connected ",
				" 1 containers  2 images",
				"╭─ containers > web > logs ────── 1-8/40 · 20% ─╮",
			},
			want: "drydock > containers > web > logs",
		},
		{
			name: "framed, brand mark alone",
			screen: []string{
				" drydock                                      ● connected ",
				" 1 containers  2 images",
				"╭─ networks ────────────────────────────── 3/12 ─╮",
			},
			want: "drydock > networks",
		},
		{
			name: "framed, title shortened from the front",
			screen: []string{
				" drydock  following       ● connected ",
				" 1 containers  2 images",
				"╭─ … > web > logs ─── 1-8/40 · 20% ─╮",
			},
			want: "drydock > … > web > logs",
		},
		{
			name: "framed, title left out",
			screen: []string{
				" drydock    ● connected ",
				" 1 containers",
				"╭──────── 1-8/40 · 20% ─╮",
			},
			want: "drydock",
		},
		{
			name: "rule, not a frame",
			screen: []string{
				" drydock > volumes [/DATA]    ● connected ",
				" 1 containers",
				"──────────────────────────",
			},
			want: "drydock > volumes",
		},
		{
			name: "unframed, breadcrumb cut against the right side",
			screen: []string{
				" drydock > containers > we…◌ connecting ",
				" 1 containers",
				"──────────────────────────",
			},
			want: "drydock > containers > we…",
		},
		{
			name: "unframed, shortened segments",
			screen: []string{
				" drydock > containers > aaaa… > logs  following   ● connected ",
				" 1 containers",
				"line",
			},
			want: "drydock > containers > aaaa… > logs",
		},
		{
			name:   "header only",
			screen: []string{" drydock > images    ● connected "},
			want:   "drydock > images",
		},
	} {
		if got := Location(strings.Join(tc.screen, "\n")); got != tc.want {
			t.Errorf("%s: Location = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestFrameTitle(t *testing.T) {
	for _, tc := range []struct {
		line  string
		title string
		ok    bool
	}{
		{"╭─ containers > web > logs ─── 3/12 ─╮", "containers > web > logs", true},
		{"╭─ images ───────────╮", "images", true},
		{"╭─ cont… ─ 3/12 ─╮", "cont…", true},
		{"╭───────── 3/12 ─╮", "", true},
		{"╭─ 3/12 ─╮", "", true},
		{"╭─ ab ──╮", "ab", true},
		{"╭──╮", "", true},
		// A line merely starting with a corner, such as one a dialog
		// covers, is not a top edge.
		{"╭─ help ─╮ ──────── 3/12 ─│", "", false},
		{"╭─ images", "", false},
		{"───────────", "", false},
		{" drydock > containers", "", false},
	} {
		title, ok := FrameTitle(tc.line)
		if title != tc.title || ok != tc.ok {
			t.Errorf("FrameTitle(%q) = %q, %v; want %q, %v", tc.line, title, ok, tc.title, tc.ok)
		}
	}
}

func TestPills(t *testing.T) {
	const (
		reset = "\x1b[m"
		bar   = "\x1b[48;5;235m"
		ind   = "\x1b[38;5;214;48;5;235m" // an indicator on the bar
		pill  = "\x1b[38;5;214;48;5;238m" // a pill, off the bar
		crumb = "\x1b[1;38;5;75;48;5;235m"
	)
	span := func(sgr, text string) string { return sgr + text + reset }
	barSample := span(bar, " ")
	for _, tc := range []struct {
		name   string
		header string
		want   []string
	}{
		{
			name: "bracketed indicators on the bar",
			header: span(bar, " ") + span(crumb, "drydock > containers") +
				span(bar, " ") + span(ind, "[all]") + span(bar, " ") + span(ind, "[sort mem]") +
				span(bar, "      ") + span(crumb, "● connected") + span(bar, " "),
			want: []string{"all", "sort mem"},
		},
		{
			name: "pills",
			header: span(bar, " ") + span(crumb, "drydock") +
				span(bar, " ") + span(pill, " all ") + span(bar, " ") + span(pill, " sort mem ") + span(bar, " ") + span(pill, " /pos ") +
				span(bar, "      ") + span(ind, "ctx:colima") + span(bar, " ") + span(crumb, "● connected") + span(bar, " "),
			want: []string{"all", "sort mem", "/pos"},
		},
		{
			name: "no indicator",
			header: span(bar, " ") + span(crumb, "drydock > images") +
				span(bar, "      ") + span(crumb, "● connected") + span(bar, " "),
			want: nil,
		},
	} {
		if got := Pills(tc.header, barSample); !slices.Equal(got, tc.want) {
			t.Errorf("%s: Pills = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestHasPills(t *testing.T) {
	got := []string{"stats", "sort cpu", "/web"}
	for _, tc := range []struct {
		want []string
		ok   bool
	}{
		{nil, true},
		{[]string{"stats"}, true},
		{[]string{"stats", "sort cpu"}, true},
		{[]string{"sort cpu", "/web"}, true},
		{[]string{"stats", "sort cpu", "/web"}, true},
		{[]string{"stats", "/web"}, false},
		{[]string{"sort cpu", "stats"}, false},
		{[]string{"stats", "sort cpu", "/web", "x"}, false},
	} {
		if ok := HasPills(got, tc.want...); ok != tc.ok {
			t.Errorf("HasPills(%q, %q) = %v, want %v", got, tc.want, ok, tc.ok)
		}
	}
	if HasPills(nil, "all") {
		t.Error("HasPills(nil, all) = true")
	}
}
