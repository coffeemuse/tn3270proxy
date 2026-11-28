/*
 * Copyright 2026 by CoffeeMuse.
 *
 * This file is part of tn3270proxy.
 *
 * tn3270proxy is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * tn3270proxy is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with tn3270proxy. If not, see <https://www.gnu.org/licenses/>.
 */

package screens

import (
	"fmt"
	"strings"
	"testing"

	"github.com/racingmars/go3270"
)

// helpTestLines yields n distinct lines; zero-padded so "LINE01" can never
// substring-match "LINE10".
func helpTestLines(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("LINE%02d CONTENT", i+1)
	}
	return out
}

func TestHelpPageBounds(t *testing.T) {
	g := DefaultGeometry // HelpPageSize 20 on MOD 2
	tests := []struct {
		name                         string
		total, page                  int
		wantPage, wantStart, wantEnd int
		wantInd                      string
	}{
		{"empty", 0, 0, 0, 0, 0, "PAGE 1 OF 1"},
		{"single page", 5, 0, 0, 0, 5, "PAGE 1 OF 1"},
		{"negative clamps", 5, -3, 0, 0, 5, "PAGE 1 OF 1"},
		{"second page", 26, 1, 1, 20, 26, "PAGE 2 OF 2"},
		{"beyond end clamps", 26, 9, 1, 20, 26, "PAGE 2 OF 2"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			page, start, end, ind := HelpPageBounds(g, tc.total, tc.page)
			if page != tc.wantPage || start != tc.wantStart || end != tc.wantEnd || ind != tc.wantInd {
				t.Errorf("got (%d,%d,%d,%q), want (%d,%d,%d,%q)",
					page, start, end, ind, tc.wantPage, tc.wantStart, tc.wantEnd, tc.wantInd)
			}
		})
	}
}

func TestHelpScreenTitleIndicatorAndHelpRow(t *testing.T) {
	screen, _ := HelpScreen(DefaultGeometry, "SERVICE MENU HELP", helpTestLines(3), 0)
	for _, want := range []string{"SERVICE MENU HELP", "PAGE 1 OF 1", "PF3=Return", "PF7=PgUp", "PF8=PgDn"} {
		if !screenContains(screen, want) {
			t.Errorf("help screen missing %q", want)
		}
	}
}

func TestHelpScreenPagesWindowAndColor(t *testing.T) {
	lines := helpTestLines(26) // 2 pages at MOD 2's 20-line page size
	p1, _ := HelpScreen(DefaultGeometry, "T", lines, 0)
	if !screenContains(p1, "LINE01 CONTENT") || screenContains(p1, "LINE21 CONTENT") {
		t.Error("page 1 should show lines 1..20 only")
	}
	if !screenContains(p1, "PAGE 1 OF 2") {
		t.Error("page 1 indicator wrong")
	}
	p2, _ := HelpScreen(DefaultGeometry, "T", lines, 1)
	if !screenContains(p2, "LINE21 CONTENT") || screenContains(p2, "LINE01 CONTENT") {
		t.Error("page 2 should show lines 21..26 only")
	}
	f, ok := fieldByContent(p2, "LINE21 CONTENT")
	if !ok || f.Color != go3270.Green {
		t.Errorf("body line field = %+v, want green protected text", f)
	}
}

func TestHelpScreenCursorHomes(t *testing.T) {
	_, cur := HelpScreen(DefaultGeometry, "T", helpTestLines(2), 0)
	if cur != (Cursor{}) {
		t.Errorf("cursor = %+v, want home {0,0} (no input field)", cur)
	}
}

func TestHelpScreenTruncatesWideLines(t *testing.T) {
	wide := []string{fmt.Sprintf("%080d", 1)} // 80 runes, must cut to 79
	screen, _ := HelpScreen(DefaultGeometry, "T", wide, 0)
	f, ok := fieldByContent(screen, wide[0][:79])
	if !ok {
		t.Fatal("missing truncated body line")
	}
	if len(f.Content) != 79 {
		t.Errorf("line length = %d, want 79", len(f.Content))
	}
}

// TestHelpScreenIndicatorClearsTitle guards against the PAGE indicator's field
// attribute byte landing inside the centered title on the title row. The title
// centers on the FULL negotiated width (CenterCol uses geom.Cols), but the
// indicator is right-anchored to the 80-column margin. On a wide (132-col)
// geometry the title therefore reaches past the indicator's start column, and
// the indicator's attribute byte lands inside the title text and corrupts it.
// The indicator must start strictly right of the title's last content column at
// every supported geometry. Mirrors TestMenuScreenIndicatorClearsTitle.
func TestHelpScreenIndicatorClearsTitle(t *testing.T) {
	const title = "SERVICE MENU HELP"
	// Enough lines to span multiple pages so the indicator actually renders.
	lines := helpTestLines(80)
	geoms := []Geometry{
		{Rows: 24, Cols: 80},  // MOD 2
		{Rows: 32, Cols: 80},  // MOD 3
		{Rows: 43, Cols: 80},  // MOD 4
		{Rows: 27, Cols: 132}, // MOD 5
	}
	for _, g := range geoms {
		screen, _ := HelpScreen(g, title, lines, 0)

		titleF, ok := fieldByContent(screen, title)
		if !ok {
			t.Fatalf("%dx%d: title field %q not found", g.Rows, g.Cols, title)
		}
		// A Field's Col holds the attribute byte and content starts at Col+1,
		// so the title's last content column is Col+len(title).
		titleEndCol := titleF.Col + len(title)

		indCol, indContent := -1, ""
		for _, f := range screen {
			if strings.HasPrefix(f.Content, "PAGE ") {
				indCol, indContent = f.Col, f.Content
				break
			}
		}
		if indCol < 0 {
			t.Fatalf("%dx%d: page indicator field (PAGE ...) not found", g.Rows, g.Cols)
		}
		if indCol <= titleEndCol {
			t.Errorf("%dx%d: indicator %q starts at col %d, but title %q ends at col %d; indicator must start strictly right of the title",
				g.Rows, g.Cols, indContent, indCol, title, titleEndCol)
		}
	}
}
