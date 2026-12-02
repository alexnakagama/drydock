package views

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/moby/moby/api/types/container"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

// styleMap returns the plain text of the screen line raw and, for each of
// its bytes, the last SGR sequence written before that byte ("" before
// any). Other escape sequences are skipped.
func styleMap(raw string) (plain string, sgr []string) {
	var b strings.Builder
	cur := ""
	for i := 0; i < len(raw); {
		if raw[i] != '\x1b' {
			b.WriteByte(raw[i])
			sgr = append(sgr, cur)
			i++
			continue
		}
		if i+1 < len(raw) && raw[i+1] == '[' {
			// A CSI sequence ends at its first byte in 0x40-0x7e.
			j := i + 2
			for j < len(raw) && (raw[j] < 0x40 || raw[j] > 0x7e) {
				j++
			}
			if j < len(raw) && raw[j] == 'm' {
				cur = raw[i : j+1]
			}
			i = j + 1
			continue
		}
		i += 2 // a two-byte escape; lines hold no other kinds
	}
	return b.String(), sgr
}

// styleOf returns the SGR sequence that part is drawn in, where part is
// looked up inside the first occurrence of within on the plain text of the
// screen line raw (within "" means part is looked up in the whole line).
// It fails the test if either is missing, or if part's bytes are not all
// drawn in one style.
func styleOf(t *testing.T, raw, within, part string) string {
	t.Helper()
	plain, sgr := styleMap(raw)
	if within == "" {
		within = part
	}
	i := strings.Index(plain, within)
	j := strings.Index(within, part)
	if i < 0 || j < 0 || part == "" {
		t.Fatalf("%q in %q not on the line %q", part, within, plain)
	}
	i += j
	for k := i + 1; k < i+len(part); k++ {
		if sgr[k] != sgr[i] {
			t.Fatalf("%q is drawn in several styles on %q: %q and %q", part, plain, sgr[i], sgr[k])
		}
	}
	return sgr[i]
}

// styleSeq returns the SGR sequence st draws its text in. Unlike styleOpen
// it ignores padding, so it also suits padded styles such as a keycap.
func styleSeq(t *testing.T, st lipgloss.Style) string {
	t.Helper()
	plain, sgr := styleMap(st.Render("x"))
	i := strings.Index(plain, "x")
	if i < 0 || sgr[i] == "" {
		t.Fatalf("style renders no escape sequence: %q", st.Render("x"))
	}
	return sgr[i]
}

// assertSelectedOnly fails the test unless every byte of the plain text of
// the screen line raw, from the start of first to the end of the last
// occurrence of last, is drawn in the selection highlight alone.
func assertSelectedOnly(t *testing.T, raw, first, last string) {
	t.Helper()
	sel := styleSeq(t, components.Styles.TableSelected)
	plain, sgr := styleMap(raw)
	i := strings.Index(plain, first)
	j := strings.LastIndex(plain, last)
	if i < 0 || j < i {
		t.Fatalf("%q ... %q not on the line %q", first, last, plain)
	}
	for k := i; k < j+len(last); k++ {
		if sgr[k] != sel {
			t.Fatalf("byte %d of %q is drawn in %q, want the selection highlight %q", k, plain, sgr[k], sel)
		}
	}
}

// rawLineWith returns the first unstripped screen line whose plain text
// holds text, failing the test if there is none.
func (e *env) rawLineWith(text string) string {
	e.t.Helper()
	for _, l := range strings.Split(e.m.View().Content, "\n") {
		if strings.Contains(ansi.Strip(l), text) {
			return l
		}
	}
	e.t.Fatalf("no line holds %q; screen:\n%s", text, e.screen())
	return ""
}

// selectedCells returns the cells of the row tbl selects after sel runs.
func selectedCells(t *testing.T, tbl *components.Table, sel func()) []string {
	t.Helper()
	sel()
	r, ok := tbl.Selected()
	if !ok {
		t.Fatal("no row selected")
	}
	return r.Cells
}

// TestContainersMutedPorts covers "Running container's ports" and the
// selected-row scenario of "Muted secondary columns".
func TestContainersMutedPorts(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 100, 12)
	e.selectRow("db") // web is unselected
	good, dim := styleOpen(t, components.Styles.RowGood), styleOpen(t, components.Styles.RowDim)

	raw := e.rawRowOf("web")
	for _, cell := range []string{"web", "nginx:1.27", "Up 5 minutes"} {
		if got := styleOf(t, raw, "", cell); got != good {
			t.Errorf("web %s in %q, want the success color %q", cell, got, good)
		}
	}
	if got := styleOf(t, raw, "", "8080->80/tcp"); got != dim {
		t.Errorf("web PORTS in %q, want the muted color %q", got, dim)
	}

	e.selectRow("web")
	raw = e.rawRowOf("web")
	if !strings.Contains(raw, "8080->80/tcp") {
		t.Fatalf("web PORTS not on the selected line %q", raw)
	}
	assertSelectedOnly(t, raw, "web", "8080->80/tcp")
}

// TestContainerColumnsMuted checks the Muted and MuteUnits flags in all four
// containers layouts: PORTS is muted, CPU and MEM mute their units, and no
// other column is either.
func TestContainerColumnsMuted(t *testing.T) {
	t.Parallel()
	for _, stats := range []bool{false, true} {
		for _, compose := range []bool{false, true} {
			cols := columnsFor(stats, compose, composeProject)
			var muted, units []string
			for _, c := range cols {
				if c.Muted {
					muted = append(muted, c.Title)
				}
				if c.MuteUnits {
					units = append(units, c.Title)
				}
			}
			wantMuted, wantUnits := []string{"PORTS"}, []string(nil)
			if stats {
				wantMuted, wantUnits = nil, []string{"CPU", "MEM"}
			}
			if !slices.Equal(muted, wantMuted) || !slices.Equal(units, wantUnits) {
				t.Errorf("stats %v compose %v: Muted %q MuteUnits %q, want %q and %q",
					stats, compose, muted, units, wantMuted, wantUnits)
			}
		}
	}
}

// TestContainersEmptyHintKeycap covers the keycap of "Centered empty-list
// message": the key is drawn as a footer keycap, the words around it in the
// empty-message style.
func TestContainersEmptyHintKeycap(t *testing.T) {
	f := dockerfake.New()
	f.AddContainer(ctr(cid(0), "old", "alpine", container.StateExited, "Exited (0)"))
	e := newEnv(t, f, 100, 8)
	raw := e.rawLineWith("press  a  to show all")
	if got, want := styleOf(t, raw, "press  a  to", "a"), styleSeq(t, components.Styles.FooterKey); got != want {
		t.Errorf("hint key in %q, want the keycap %q", got, want)
	}
	empty := styleSeq(t, components.Styles.Empty)
	for _, words := range []string{"No running containers (1 stopped; press", "to show all)."} {
		if got := styleOf(t, raw, "", words); got != empty {
			t.Errorf("%q in %q, want the empty-message style %q", words, got, empty)
		}
	}
}

// TestContainersMutedPortsLightPalette covers the "Light palette" scenario
// of "Table styling keeps text unchanged".
func TestContainersMutedPortsLightPalette(t *testing.T) {
	saved := components.Styles
	t.Cleanup(func() { components.Styles = saved })

	f, _ := sample()
	e := newEnv(t, f, 100, 12)
	e.selectRow("db")
	dark, light := components.NewStyles(true), components.NewStyles(false)
	e.deliver(tea.BackgroundColorMsg{Color: color.White})
	lightDim := styleOpen(t, light.RowDim)
	if lightDim == styleOpen(t, dark.RowDim) {
		t.Fatal("light and dark palettes share the muted color")
	}
	if got := styleOf(t, e.rawRowOf("web"), "", "8080->80/tcp"); got != lightDim {
		t.Errorf("web PORTS in %q, want the light muted color %q", got, lightDim)
	}
}

// TestContainersMutedStatsUnits covers "Muted units in number columns" for
// the CPU and MEM cells, and that a usage color keeps the units loud.
func TestContainersMutedStatsUnits(t *testing.T) {
	f, ids := sample()
	e := newEnv(t, f, 130, 12)
	e.press("t")
	e.waitStreams(2)
	e.selectRow("frozen") // web and db are unselected

	f.SetStats(ids["web"], statsSample(12.5, 512*mib, 2*gib)) // MEM 25%: row color
	f.SetStats(ids["db"], statsSample(380, 100*mib, gib))     // CPU 95% of 4 cores: bad
	e.until("values", func() bool {
		web, _ := e.statsCellsOf("web")
		db, _ := e.statsCellsOf("db")
		return web == "12.5%" && db == "380.0%"
	})
	good, dim, bad := styleOpen(t, components.Styles.RowGood), styleOpen(t, components.Styles.RowDim),
		styleOpen(t, components.Styles.RowBad)

	raw := e.rawRowOf("web")
	for _, tt := range []struct{ within, part, want string }{
		{"12.5%", "12.5", good},
		{"12.5%", "%", dim},
		{"512MiB / 2GiB", "512", good},
		{"512MiB / 2GiB", "MiB / ", dim},
		{"/ 2GiB", "2", good},
		{"/ 2GiB", "GiB", dim},
	} {
		if got := styleOf(t, raw, tt.within, tt.part); got != tt.want {
			t.Errorf("web %q of %q in %q, want %q", tt.part, tt.within, got, tt.want)
		}
	}

	// The memory bar, after the MEM text, keeps the row's color.
	plain, sgr := styleMap(raw)
	bars := 0
	for i, r := range plain {
		if i > strings.Index(plain, "2GiB") && strings.ContainsRune("█░▏▎▍▌▋▊▉", r) {
			bars++
			if sgr[i] != good {
				t.Errorf("bar glyph %q at byte %d in %q, want the row color %q", r, i, sgr[i], good)
			}
		}
	}
	if bars == 0 {
		t.Fatalf("web MEM has no bar: %q", plain)
	}

	if got := styleOf(t, e.rawRowOf("db"), "", "380.0%"); got != bad {
		t.Errorf("db CPU in %q, want the whole cell in the error color %q", got, bad)
	}

	// The selected row is drawn with the selection highlight alone, units
	// and usage colors included.
	e.selectRow("db")
	assertSelectedOnly(t, e.rawRowOf("db"), "db", "380.0%")
	e.selectRow("web")
	assertSelectedOnly(t, e.rawRowOf("web"), "web", "2GiB")

	// A placeholder cell keeps its row's color.
	e.press("a")
	e.selectRow("frozen")
	raw = e.rawRowOf("old")
	row := styleOf(t, raw, "", "old")
	if cpu, mem := e.statsCellsOf("old"); cpu != "-" || mem != "-" {
		t.Fatalf("old stats cells %q %q, want - and -", cpu, mem)
	}
	plain, sgr = styleMap(raw)
	dashes := 0
	for i := strings.Index(plain, "Exited"); i < len(plain); i++ {
		if plain[i] == '-' {
			dashes++
			if sgr[i] != row {
				t.Errorf("old placeholder at byte %d in %q, want the row color %q", i, sgr[i], row)
			}
		}
	}
	if dashes != 2 {
		t.Errorf("old line holds %d placeholders after STATUS, want 2: %q", dashes, plain)
	}
}

// TestImagesMutedColumns covers "Image ID and age", "Image size" and the
// dimmed and selected rows of "Muted secondary columns".
func TestImagesMutedColumns(t *testing.T) {
	e := imagesEnv(t, imageSample(), 100, 14)
	v := e.imagesView()
	cells := selectedCells(t, &v.table, func() { e.selectImage("nginx:1.27") })
	id, size, created := cells[1], cells[2], cells[3]
	if size != "187MB" {
		t.Fatalf("nginx:1.27 SIZE %q, want 187MB", size)
	}
	e.selectImage("alpine:3.20")
	dim, good := styleOpen(t, components.Styles.RowDim), styleOpen(t, components.Styles.RowGood)

	raw := e.rawRowOf("nginx:1.27")
	row := styleOf(t, raw, "", "nginx:1.27")
	if row == dim || row == good {
		t.Errorf("REPOSITORY:TAG in %q, want the default color", row)
	}
	for _, cell := range []string{id, created} {
		if got := styleOf(t, raw, "", cell); got != dim {
			t.Errorf("cell %q in %q, want the muted color %q", cell, got, dim)
		}
	}
	if got := styleOf(t, raw, "187MB", "187"); got != row {
		t.Errorf("SIZE digits in %q, want the row's color %q", got, row)
	}
	if got := styleOf(t, raw, "187MB", "MB"); got != dim {
		t.Errorf("SIZE unit in %q, want the muted color %q", got, dim)
	}

	// A dangling row is muted as a whole, as before. alpine:3.20 sits above
	// the dangling rows, so "<none>" first appears on one of them.
	e.press("a")
	e.selectImage("alpine:3.20")
	if raw := e.rawRowOf("<none>:<none>"); styleOf(t, raw, "", "<none>:<none>") != dim {
		t.Errorf("dangling row not muted: %q", raw)
	}

	e.selectImage("nginx:1.27")
	assertSelectedOnly(t, e.rawRowOf("nginx:1.27"), "nginx:1.27", created)
}

// TestVolumesMutedColumns covers "Volume mount point".
func TestVolumesMutedColumns(t *testing.T) {
	e := volumesEnv(t, volumeSample(), 120, 14)
	v := e.volumesView()
	cells := selectedCells(t, &v.table, func() { e.selectVolume("shared") })
	driver, mountpoint := cells[1], cells[2]
	if driver == "" || mountpoint == "" {
		t.Fatalf("shared has no DRIVER or MOUNTPOINT: %q", cells)
	}
	e.selectVolume("pgdata")
	dim := styleOpen(t, components.Styles.RowDim)

	raw := e.rawRowOf("shared")
	if got := styleOf(t, raw, "", "shared"); got == dim {
		t.Errorf("NAME in the muted color %q", got)
	}
	// MOUNTPOINT holds the name too, so it is looked up after DRIVER.
	if got := styleOf(t, raw, driver+" ", driver); got != dim {
		t.Errorf("DRIVER in %q, want the muted color %q", got, dim)
	}
	if got := styleOf(t, raw, mountpoint, mountpoint); got != dim {
		t.Errorf("MOUNTPOINT in %q, want the muted color %q", got, dim)
	}
}

// TestNetworksMutedColumns covers "Network details".
func TestNetworksMutedColumns(t *testing.T) {
	e := networksEnv(t, networkSample(t), 100, 14)
	v := e.networksView()
	cells := selectedCells(t, &v.table, func() { e.selectNetwork("myapp_default") })
	driver, scope, subnet, inUse := cells[1], cells[2], cells[3], cells[4]
	e.selectNetwork("dual")
	dim := styleOpen(t, components.Styles.RowDim)

	raw := e.rawRowOf("myapp_default")
	plain, sgr := styleMap(raw)
	name := styleOf(t, raw, "", "myapp_default")
	if name == dim {
		t.Errorf("NAME in the muted color %q", name)
	}
	for _, cell := range []string{driver, scope, subnet} {
		if got := styleOf(t, raw, "", cell); got != dim {
			t.Errorf("cell %q in %q, want the muted color %q", cell, got, dim)
		}
	}
	// IN USE is the last cell; look it up at the end of the line's text.
	trimmed := strings.TrimRight(plain, " │")
	if !strings.HasSuffix(trimmed, inUse) {
		t.Fatalf("IN USE %q does not end %q", inUse, plain)
	}
	for i := len(trimmed) - len(inUse); i < len(trimmed); i++ {
		if sgr[i] != name {
			t.Errorf("IN USE byte %d in %q, want the NAME cell's color %q", i, sgr[i], name)
		}
	}
}

// TestProjectsMutedWorkingDir covers "Project working directory" and the
// compose-projects scenario "Exited project dimmed".
func TestProjectsMutedWorkingDir(t *testing.T) {
	f := dockerfake.New()
	f.AddContainer(composeCtr(0, "myapp-web-1", "nginx:1.27", container.StateRunning, "Up 5 minutes",
		dockerfake.Compose{Project: "myapp", Service: "web", WorkingDir: testHome + "/src/myapp"}))
	f.AddContainer(composeCtr(1, "blog-web-1", "nginx:1.27", container.StateExited, "Exited (0) 2 days ago",
		dockerfake.Compose{Project: "blog", Service: "web", WorkingDir: "/srv/blog"}))
	e := projectsEnv(t, f, 100, 12)
	e.selectProject("blog") // myapp is unselected
	good, dim := styleOpen(t, components.Styles.RowGood), styleOpen(t, components.Styles.RowDim)

	raw := e.rawRowOf("myapp")
	for _, cell := range []string{"myapp", "1/1", "running"} {
		if got := styleOf(t, raw, "", cell); got != good {
			t.Errorf("myapp %s in %q, want the success color %q", cell, got, good)
		}
	}
	if got := styleOf(t, raw, "", "~/src/myapp"); got != dim {
		t.Errorf("myapp WORKING DIR in %q, want the muted color %q", got, dim)
	}

	e.selectProject("myapp")
	if raw := e.rawRowOf("blog"); styleOf(t, raw, "", "blog") != dim || styleOf(t, raw, "", "/srv/blog") != dim {
		t.Errorf("exited blog row not muted: %q", raw)
	}
	assertSelectedOnly(t, e.rawRowOf("myapp"), "myapp", "~/src/myapp")
}
