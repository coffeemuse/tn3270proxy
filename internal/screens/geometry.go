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

// Geometry is the client terminal's screen size in rows × columns. The zero
// value — and anything smaller than the 24×80 MOD 2 default in either
// dimension — normalizes to 24×80, so callers may pass an unknown geometry
// safely. Body content stays within columns 0–79 regardless of width; the title
// row is the one element that follows a wider screen (see the larger-terminals
// design spec and docs/dev/ispf-style-guide.md §2 "Width adaptation").
type Geometry struct{ Rows, Cols int }

// DefaultGeometry is the 24×80 MOD 2 screen every 3270 client supports.
// It is the safe fallback value; callers must not mutate it.
var DefaultGeometry = Geometry{Rows: 24, Cols: 80}

// norm clamps zero/unknown/sub-MOD 2 dimensions to the 24×80 default.
func (g Geometry) norm() Geometry {
	if g.Rows < 24 || g.Cols < 80 {
		return DefaultGeometry
	}
	return g
}

// Bottom-anchored layout rows (CLAUDE.md layout convention: title on row 0,
// PF help on the last row, error line just above the action line). Every
// formula reproduces the historical fixed layout at 24 rows.

// HelpRow is the PF-key help line (last row; 23 on MOD 2).
func (g Geometry) HelpRow() int { return g.norm().Rows - 1 }

// LegendRow is the admin-list line-command legend (20 on MOD 2).
func (g Geometry) LegendRow() int { return g.norm().Rows - 4 }

// ListPageSize is how many data rows fit on an admin list screen
// (rows 4 .. Rows-7; 14 on MOD 2).
func (g Geometry) ListPageSize() int { return g.norm().Rows - 10 }

// FormMaxFields is how many labeled inputs fit on an admin form
// (rows 3, 5, 7, …, two apart, ending at Rows-5 or Rows-6 by parity;
// 9 on MOD 2).
func (g Geometry) FormMaxFields() int { return (g.norm().Rows-8)/2 + 1 }

// menuBottomRow is the menu page window's row-budget floor used by
// MenuCapacity: one above BodyBottomRow, reserving the blank separator row
// between the service list and the meta band (GH #133). It no longer anchors
// the band — MenuScreen flows the band below the list, so on a full page the
// band ends exactly on BodyBottomRow (menu-only; other screens use
// BodyBottomRow directly).
func (g Geometry) menuBottomRow() int { return g.BodyBottomRow() - 1 }

// MenuCapacity is how many service lines fit on one menu page: body rows
// BodyTopRow .. menuBottomRow (the list starts at BodyTopRow — the instruction
// line was removed, GH #130), minus one for the "0 Settings" row (which leads
// the list on page 0; the slot is reserved on every page so paging math is
// stable) and one more for the admin "A" row. The blank separator between the
// list and the meta band is excluded via menuBottomRow.
func (g Geometry) MenuCapacity(admin bool) int {
	n := g.menuBottomRow() - g.BodyTopRow() + 1 - 1 // body rows minus the "0" row
	if admin {
		n--
	}
	return n
}

// NewsLinesPerPage is how many MOTD/NEWS text lines fit on one page: every row
// except the bottom row reserved for the "***" page gate and the blank row
// above it (22 on MOD 2). NewsScreen floats the gate one blank row below the
// last text line, so a full page (NewsLinesPerPage lines) puts it on the bottom
// row while a short page floats it up; see NewsScreen.
func (g Geometry) NewsLinesPerPage() int { return g.norm().Rows - 2 }

// HelpPageSize is how many help-viewer text lines fit on one page: the full
// body band, rows BodyTopRow..BodyBottomRow (20 on MOD 2).
func (g Geometry) HelpPageSize() int { return g.BodyBottomRow() - g.BodyTopRow() + 1 }

// Top-band layout rows (ISPF style guide §2). The title/command/message band is
// fixed at rows 0–2; the body fills row 3 down to BodyBottomRow; PF-key help
// stays on the last row. See docs/dev/ispf-style-guide.md.

// TitleRow is the centered panel-title row.
func (g Geometry) TitleRow() int { return 0 }

// CommandRow is the "Option ===>" / "Command ===>" command line (menus & lists).
func (g Geometry) CommandRow() int { return 1 }

// MessageRow is the red message line, directly under the command line.
func (g Geometry) MessageRow() int { return 2 }

// BodyTopRow is the first body row (column headings on a list).
func (g Geometry) BodyTopRow() int { return 3 }

// BodyBottomRow is the last usable body row — one above the PF-key help row.
func (g Geometry) BodyBottomRow() int { return g.norm().Rows - 2 }

// CenterCol returns the starting column to center an n-rune string within
// columns 0..Cols-1, clamped to 0 (never negative). It centers on the FULL
// negotiated width, so a panel title on a 132-column client sits over the
// middle of the physical screen while the body below it stays within columns
// 0–79. This is the only width-adaptive piece of the layout; anything sharing
// the title row must clear the title (see titleRowIndicatorCol).
func (g Geometry) CenterCol(n int) int {
	c := (g.norm().Cols - n) / 2
	if c < 0 {
		return 0
	}
	return c
}

// StatusBlockCol is the left column of the menu's right-hand status block
// (the per-session User ID / Date / Time / Terminal / System ID / Release
// panel). It is fixed at 60: the service grid (number col 0, name col 6,
// description col 17 hard-cut to 40) ends at col 57, and the block's 10-char
// labels + 7-rune values fit within cols 60-78. The menu body stays within cols
// 0-79 at every width, so this does not move on taller or wider models.
func (g Geometry) StatusBlockCol() int { return 60 }

// Login-screen branding region (login is a documented layout exception; see
// docs/dev/ispf-style-guide.md). The region sits below the rows 0-3 status header
// and above the credential row (BodyBottomRow). LoginBrandingTop is fixed at 4;
// the region runs LoginBrandingTop .. BodyBottomRow-1, so its height is
// BodyBottomRow-4 (18 on MOD 2). The credential row rides BodyBottomRow and the
// PF-key help rides HelpRow, so both bottom-anchor on taller models.

// LoginBrandingTop is the first row of the login branding region.
func (g Geometry) LoginBrandingTop() int { return 4 }

// LoginBrandingHeight is how many rows the login branding region spans.
func (g Geometry) LoginBrandingHeight() int { return g.BodyBottomRow() - g.LoginBrandingTop() }
