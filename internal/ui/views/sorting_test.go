package views

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/alexnakagama/drydock/internal/ui/components"
)

// sortItem is a row of the table-driven sort tests.
type sortItem struct {
	name, id string
	size     float64
	hasSize  bool
}

func itemTie(a, b sortItem) int {
	return cmp.Or(cmp.Compare(a.name, b.name), cmp.Compare(a.id, b.id))
}

// itemCols is a name column (A→Z natural) and a SIZE column (largest first
// natural, with rows that have no size last), as the views declare them.
var itemCols = sortColumns[sortItem]{
	{title: "NAME", label: "name", setting: "name", less: func(a, b sortItem) int {
		return cmp.Compare(a.name, b.name)
	}},
	{title: "SIZE", label: "size", setting: "size", desc: true,
		less: func(a, b sortItem) int { return cmp.Compare(a.size, b.size) },
		has:  func(r sortItem) bool { return r.hasSize }},
}

func item(name string, size float64) sortItem {
	return sortItem{name: name, id: "id-" + name, size: size, hasSize: true}
}

func noSize(name string) sortItem {
	return sortItem{name: name, id: "id-" + name}
}

func itemNames(rows []sortItem) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.name
	}
	return out
}

func TestSortRows(t *testing.T) {
	tests := []struct {
		name string
		rows []sortItem
		st   sortState
		want []string
	}{
		{
			name: "name column natural direction is A to Z",
			rows: []sortItem{item("c", 1), item("a", 3), item("b", 2)},
			want: []string{"a", "b", "c"},
		},
		{
			name: "name column reversed is Z to A",
			rows: []sortItem{item("c", 1), item("a", 3), item("b", 2)},
			st:   sortState{reverse: true},
			want: []string{"c", "b", "a"},
		},
		{
			name: "size natural direction is largest first",
			rows: []sortItem{item("a", 8), item("b", 430), item("c", 117)},
			st:   sortState{col: 1},
			want: []string{"b", "c", "a"},
		},
		{
			name: "size reversed is smallest first",
			rows: []sortItem{item("a", 8), item("b", 430), item("c", 117)},
			st:   sortState{col: 1, reverse: true},
			want: []string{"a", "c", "b"},
		},
		{
			name: "ties keep name order in the natural direction",
			rows: []sortItem{item("d", 5), item("c", 5), item("b", 7), item("a", 5)},
			st:   sortState{col: 1},
			want: []string{"b", "a", "c", "d"},
		},
		{
			name: "ties keep name order when reversed",
			rows: []sortItem{item("d", 5), item("c", 5), item("b", 7), item("a", 5)},
			st:   sortState{col: 1, reverse: true},
			want: []string{"a", "c", "d", "b"},
		},
		{
			name: "rows without a value are last in the natural direction",
			rows: []sortItem{noSize("old"), item("web", 0), item("db", 9)},
			st:   sortState{col: 1},
			want: []string{"db", "web", "old"},
		},
		{
			name: "rows without a value are last when reversed",
			rows: []sortItem{noSize("old"), item("web", 0), item("db", 9)},
			st:   sortState{col: 1, reverse: true},
			want: []string{"web", "db", "old"},
		},
		{
			name: "rows without a value keep name order among themselves when reversed",
			rows: []sortItem{noSize("z"), item("m", 1), noSize("b")},
			st:   sortState{col: 1, reverse: true},
			want: []string{"m", "b", "z"},
		},
		{
			name: "an unknown column reads as the first",
			rows: []sortItem{item("b", 1), item("a", 2)},
			st:   sortState{col: 9, reverse: true},
			want: []string{"a", "b"},
		},
		{
			name: "a negative column reads as the first",
			rows: []sortItem{item("b", 1), item("a", 2)},
			st:   sortState{col: -1},
			want: []string{"a", "b"},
		},
		{
			name: "NaN sorts below every number and the order stays total",
			rows: []sortItem{item("a", 1), item("nan", math.NaN()), item("b", 2)},
			st:   sortState{col: 1},
			want: []string{"b", "a", "nan"},
		},
		{
			name: "NaN reversed sorts first and the order stays total",
			rows: []sortItem{item("a", 1), item("nan", math.NaN()), item("b", 2)},
			st:   sortState{col: 1, reverse: true},
			want: []string{"nan", "a", "b"},
		},
		{
			name: "empty list",
			st:   sortState{col: 1},
			want: []string{},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Every permutation must give the same order.
			rng := rand.New(rand.NewPCG(7, 11))
			for range 20 {
				rows := slices.Clone(tc.rows)
				rng.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
				sortRows(rows, itemCols, tc.st, itemTie)
				if got := itemNames(rows); !slices.Equal(got, tc.want) {
					t.Fatalf("sorted %v, want %v", got, tc.want)
				}
			}
		})
	}
}

// With the name column sorted, reversal applies to the name itself and the ID
// breaks the ties that remain, in ascending order.
func TestSortRowsNameColumnReversedKeepsIDOrder(t *testing.T) {
	rows := []sortItem{
		{name: "web", id: "2"}, {name: "web", id: "1"}, {name: "db", id: "9"}, {name: "web", id: "3"},
	}
	sortRows(rows, itemCols, sortState{reverse: true}, itemTie)
	var got []string
	for _, r := range rows {
		got = append(got, r.name+r.id)
	}
	if want := []string{"web1", "web2", "web3", "db9"}; !slices.Equal(got, want) {
		t.Errorf("sorted %v, want %v", got, want)
	}
}

func TestSortRowsDegenerateInput(t *testing.T) {
	rows := []sortItem{item("b", 1), item("a", 1)}
	sortRows(rows, nil, sortState{}, itemTie) // no columns: tie alone
	if got := itemNames(rows); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("no columns sorted %v, want [a b]", got)
	}
	rows = []sortItem{item("b", 1), item("a", 1)}
	sortRows(rows, itemCols, sortState{col: 1}, nil) // no tie: equal rows keep their order
	if got := itemNames(rows); !slices.Equal(got, []string{"b", "a"}) {
		t.Errorf("nil tie sorted %v, want [b a]", got)
	}
}

func TestSortStateNext(t *testing.T) {
	tests := []struct {
		st   sortState
		n    int
		want sortState
	}{
		{sortState{}, 3, sortState{col: 1}},
		{sortState{col: 1}, 3, sortState{col: 2}},
		{sortState{col: 2}, 3, sortState{}},                      // wraps
		{sortState{col: 1, reverse: true}, 3, sortState{col: 2}}, // resets the direction
		{sortState{col: 2, reverse: true}, 3, sortState{}},       // also when wrapping
		{sortState{col: 7}, 3, sortState{col: 1}},                // unknown reads as the first
		{sortState{col: -4}, 3, sortState{col: 1}},
		{sortState{}, 1, sortState{}}, // a single column stays
		{sortState{reverse: true}, 1, sortState{}},
		{sortState{col: 1, reverse: true}, 0, sortState{}}, // no columns
		{sortState{col: 3}, 4, sortState{}},
	}
	for _, tc := range tests {
		if got := tc.st.next(tc.n); got != tc.want {
			t.Errorf("%+v.next(%d) = %+v, want %+v", tc.st, tc.n, got, tc.want)
		}
	}
}

func TestSortStateToggleReverse(t *testing.T) {
	st := sortState{col: 2}
	if got := st.toggleReverse(); got != (sortState{col: 2, reverse: true}) {
		t.Errorf("toggleReverse = %+v, want col 2 reversed", got)
	}
	if got := st.toggleReverse().toggleReverse(); got != st {
		t.Errorf("toggleReverse twice = %+v, want %+v", got, st)
	}
}

func TestSortColumnsLabels(t *testing.T) {
	tests := []struct {
		st        sortState
		label     string
		nextLabel string
	}{
		{sortState{}, "name", "size"},
		{sortState{col: 1}, "size", "name"},
		{sortState{col: 1, reverse: true}, "size", "name"},
		{sortState{col: 5}, "name", "size"},
	}
	for _, tc := range tests {
		if got := itemCols.label(tc.st); got != tc.label {
			t.Errorf("label(%+v) = %q, want %q", tc.st, got, tc.label)
		}
		if got := itemCols.nextLabel(tc.st); got != tc.nextLabel {
			t.Errorf("nextLabel(%+v) = %q, want %q", tc.st, got, tc.nextLabel)
		}
	}
	if got := itemCols.next(sortState{col: 1, reverse: true}); got != (sortState{}) {
		t.Errorf("next from SIZE reversed = %+v, want name A→Z", got)
	}
}

func TestSortColumnsMarker(t *testing.T) {
	tests := []struct {
		name string
		st   sortState
		want string
	}{
		{"name A to Z", sortState{}, "▲"},
		{"name Z to A", sortState{reverse: true}, "▼"},
		{"size natural", sortState{col: 1}, "▼"},
		{"size reversed", sortState{col: 1, reverse: true}, "▲"},
		{"unknown column reads as name", sortState{col: 8}, "▲"},
		{"unknown column is not reversed", sortState{col: 8, reverse: true}, "▲"},
	}
	for _, tc := range tests {
		if got := itemCols.marker(tc.st); got != tc.want {
			t.Errorf("%s: marker = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestSortColumnsTitleWith(t *testing.T) {
	cols := []components.Column{
		{Title: "NAME", Width: 10, Flex: true, Filter: true},
		{Title: "SIZE", Width: 9, Align: components.AlignRight},
		{Title: "DRIVER", Width: 8},
	}
	orig := slices.Clone(cols)
	titles := func(cs []components.Column) string {
		var s []string
		for _, c := range cs {
			s = append(s, c.Title)
		}
		return strings.Join(s, "|")
	}

	tests := []struct {
		st   sortState
		want string
	}{
		{sortState{}, "NAME ▲|SIZE|DRIVER"},
		{sortState{reverse: true}, "NAME ▼|SIZE|DRIVER"},
		{sortState{col: 1}, "NAME|SIZE ▼|DRIVER"},
		{sortState{col: 1, reverse: true}, "NAME|SIZE ▲|DRIVER"},
	}
	for _, tc := range tests {
		got := itemCols.titleWith(cols, tc.st)
		if titles(got) != tc.want {
			t.Errorf("titleWith(%+v) = %s, want %s", tc.st, titles(got), tc.want)
		}
		// Only the title changes.
		for i := range got {
			g, o := got[i], cols[i]
			g.Title, o.Title = "", ""
			if g != o {
				t.Errorf("titleWith(%+v) changed column %d beyond its title: %+v", tc.st, i, got[i])
			}
		}
	}
	if !slices.Equal(cols, orig) {
		t.Errorf("titleWith modified its input: %+v", cols)
	}

	// A sorted column the table does not have leaves every title alone.
	other := []components.Column{{Title: "ID"}, {Title: "STATE"}}
	if got := titles(itemCols.titleWith(other, sortState{})); got != "ID|STATE" {
		t.Errorf("titleWith without the sorted column = %s, want unchanged", got)
	}
}
