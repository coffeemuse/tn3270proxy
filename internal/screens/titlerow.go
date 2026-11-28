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

import "github.com/racingmars/go3270"

// titleRowIndicatorCol returns the Col for a title-row page indicator that sits
// to the right of the centered panel title (the menu's "ITEMS x TO y OF z" and
// the help viewer's "PAGE x OF y").
//
// The indicator right-aligns so its content ends at the 80-column right margin
// (col 79); this guarantees the full text never clips and keeps it inside the
// 80-column body band (docs/dev/ispf-style-guide.md §2 "Width adaptation").
//
// The title, however, centers on the FULL negotiated width (CenterCol uses
// geom.Cols), so on a wide (132-col) geometry it reaches past col 79 and the
// indicator's attribute byte would land inside the title text and blank a
// character. In that case the indicator moves to the first free column right of
// the title, which does push it past col 79 — the title is already out there.
//
// A Field's Col is its attribute byte and content starts at Col+1, so the
// title's last content column is titleCol+len(title). The indicator's own
// attribute byte needs the column after that, hence the +1.
func titleRowIndicatorCol(geom Geometry, title, indicator string) int {
	col := max(79-len(indicator), 0)
	if titleEnd := geom.CenterCol(len(title)) + len(title) + 1; titleEnd > col {
		return titleEnd
	}
	return col
}

// titleField builds the centered, intense-white panel-title field on the title
// row. It exists so a screen that also carries an indicator places its title
// through the same CenterCol call titleRowIndicatorCol measures against — if
// the two drift apart, the collision comes back. Screens with no title-row
// indicator build their title field inline.
func titleField(geom Geometry, title string) go3270.Field {
	return go3270.Field{
		Row: geom.TitleRow(), Col: geom.CenterCol(len(title)),
		Color: go3270.White, Intense: true, Content: title,
	}
}
