package stilus

import (
	"cmp"
	"slices"
)

// Contours winding against each other.
//
// The accumulator sums signed areas, and the fill rule is applied to a
// pixel's sum. Two contours that meet inside a pixel and wind in opposite
// directions cancel there, although the rule covers both sides. The sum is
// all there is by then, so it is prevented before: contours that share no
// area can be turned round without changing what NonZero or EvenOdd cover,
// and are, so that they all wind the same way.
//
// Contours whose boxes overlap may share area (a hole and its outline) and
// keep their directions relative to each other: they form a group, turned
// as a whole. Boxes that only touch do not overlap. What remains are
// contours winding in opposite directions that meet inside a pixel though
// their boxes overlap, such as the halves of a square cut diagonally.
//
// Only the path decides, never the transform or the clip: a path is the
// same in every band and tile, drawn directly or from a Shape.

// contour is a subpath, from a MoveTo to the next.
type contour struct {
	area           float64 // twice the signed area; of a group's root, the group's
	x0, y0, x1, y1 float32 // box of the points, control points included
	parent         int32
}

// windings finds the contours of a path to turn round. It keeps its
// storage between paths.
type windings struct {
	cs     []contour
	order  []int32
	active []int32
	turn   []bool
}

// maxPairs bounds the contour pairs compared per contour of a path; a path
// needing more is drawn as it winds.
const maxPairs = 64

// contourArea returns twice the signed area of the contour starting at
// verb vi and point pi, closed implicitly, and where the next one starts:
// the integral of x dy − y dx along it, exact for curves. Coordinates are
// taken relative to its first point, which keeps the products small for
// contours far from the origin.
func contourArea(p *Path, vi, pi int) (area float64, nextVerb, nextPoint int) {
	pts := p.Points
	if pi >= len(pts) {
		return 0, len(p.Verbs), pi
	}
	ox, oy := float64(pts[pi].X), float64(pts[pi].Y)
	at := func(i int) (float64, float64) { return float64(pts[i].X) - ox, float64(pts[i].Y) - oy }
	cr := func(ax, ay, bx, by float64) float64 { return ax*by - ay*bx }
	// The contour starts at the origin of these coordinates: closing it
	// adds nothing.
	var a, cx, cy float64
	for first := vi; vi < len(p.Verbs); vi++ {
		v := p.Verbs[vi]
		if int(v) >= len(numPoints) || pi+numPoints[v] > len(pts) {
			return a, len(p.Verbs), pi // the path ends here
		}
		switch v {
		case MoveTo:
			if vi > first {
				return a, vi, pi
			}
		case LineTo:
			x, y := at(pi)
			a += cr(cx, cy, x, y)
			cx, cy = x, y
		case QuadTo:
			x1, y1 := at(pi)
			x2, y2 := at(pi + 1)
			a += (2*cr(cx, cy, x1, y1) + cr(cx, cy, x2, y2) + 2*cr(x1, y1, x2, y2)) / 3
			cx, cy = x2, y2
		case CubicTo:
			x1, y1 := at(pi)
			x2, y2 := at(pi + 1)
			x3, y3 := at(pi + 2)
			a += (6*cr(cx, cy, x1, y1) + 3*cr(cx, cy, x2, y2) + cr(cx, cy, x3, y3) +
				3*cr(x1, y1, x2, y2) + 3*cr(x1, y1, x3, y3) + 6*cr(x2, y2, x3, y3)) / 10
			cx, cy = x3, y3
		case Close:
			cx, cy = 0, 0
		}
		pi += numPoints[v]
	}
	return a, vi, pi
}

// signedArea returns twice the signed area p encloses, its subpaths closed
// implicitly.
func signedArea(p *Path) float64 {
	var a float64
	for vi, pi := 0, 0; vi < len(p.Verbs); {
		var c float64
		c, vi, pi = contourArea(p, vi, pi)
		a += c
	}
	return a
}

// find returns, by contour of p in order, whether to turn it round so that
// all groups wind like the whole path: with a positive area if signedArea
// is positive, else with a negative one (see fillReversed). It returns nil
// when there is nothing to turn.
func (w *windings) find(p *Path) []bool {
	// Most paths are one contour, or contours all winding alike.
	if len(p.Verbs) == 0 || p.Verbs[0] != MoveTo || slices.Index(p.Verbs[1:], MoveTo) < 0 {
		return nil
	}
	cs := w.cs[:0]
	var sum float64
	pos, neg := false, false
	for vi, pi := 0, 0; vi < len(p.Verbs); {
		var c contour
		p0 := pi
		c.area, vi, pi = contourArea(p, vi, pi)
		sum += c.area
		pos, neg = pos || c.area > 0, neg || c.area < 0
		// The points are boxed below, if need be; until then the parent
		// holds where they start.
		c.parent = int32(p0)
		cs = append(cs, c)
	}
	w.cs = cs
	if !pos || !neg {
		return nil
	}
	for i := range cs {
		end := len(p.Points)
		if i+1 < len(cs) {
			end = int(cs[i+1].parent)
		}
		cs[i].box(p.Points[cs[i].parent:end])
		cs[i].parent = int32(i)
	}
	against := func(a float64) bool { return a != 0 && (a > 0) != (sum > 0) }
	if holesOnly(cs, against) || !w.group() {
		return nil
	}
	w.turn = slices.Grow(w.turn[:0], len(cs))[:len(cs)]
	any := false
	for i := range cs {
		w.turn[i] = against(cs[w.root(int32(i))].area)
		any = any || w.turn[i]
	}
	if !any {
		return nil
	}
	return w.turn
}

// holesOnly reports whether each contour winding against the path overlaps
// a larger one that does not, the one drawn last before or first after it:
// the holes of ordinary glyphs, which need no grouping.
func holesOnly(cs []contour, against func(float64) bool) bool {
	last := -1 // the last contour not against
	for i := range cs {
		c := &cs[i]
		if !against(c.area) {
			last = i
			continue
		}
		if last >= 0 && cs[last].holds(c) {
			continue
		}
		next := i + 1
		for next < len(cs) && against(cs[next].area) {
			next++
		}
		if next == len(cs) || !cs[next].holds(c) {
			return false
		}
	}
	return true
}

// holds reports whether d may be a hole of c.
func (c *contour) holds(d *contour) bool {
	return c.overlaps(d) && max(c.area, -c.area) >= max(d.area, -d.area)
}

func (c *contour) box(pts []Point) {
	if len(pts) == 0 {
		return
	}
	c.x0, c.y0, c.x1, c.y1 = pts[0].X, pts[0].Y, pts[0].X, pts[0].Y
	for _, q := range pts[1:] {
		if q.X < c.x0 {
			c.x0 = q.X
		} else if q.X > c.x1 {
			c.x1 = q.X
		}
		if q.Y < c.y0 {
			c.y0 = q.Y
		} else if q.Y > c.y1 {
			c.y1 = q.Y
		}
	}
}

func (c *contour) overlaps(d *contour) bool {
	return c.x0 < d.x1 && d.x0 < c.x1 && c.y0 < d.y1 && d.y0 < c.y1
}

func (w *windings) root(i int32) int32 {
	cs := w.cs
	for cs[i].parent != i {
		cs[i].parent = cs[cs[i].parent].parent
		i = cs[i].parent
	}
	return i
}

// group joins the contours whose boxes overlap, directly or through
// others, summing their areas at the root. It reports false when that
// takes too many comparisons.
func (w *windings) group() bool {
	cs := w.cs
	order, active := w.order[:0], w.active[:0]
	for i := range cs {
		order = append(order, int32(i))
	}
	slices.SortFunc(order, func(a, b int32) int { return cmp.Compare(cs[a].y0, cs[b].y0) })
	left := maxPairs * len(cs)
	for _, i := range order {
		c := &cs[i]
		if left -= len(active); left < 0 {
			break
		}
		// Contours that end above c end above all that follow.
		n := 0
		for _, j := range active {
			d := &cs[j]
			if d.y1 <= c.y0 {
				continue
			}
			active[n] = j
			n++
			if c.overlaps(d) {
				if a, b := w.root(i), w.root(j); a != b {
					cs[b].parent = a
					cs[a].area += cs[b].area
				}
			}
		}
		active = append(active[:n], i)
	}
	w.order, w.active = order, active[:0]
	return left >= 0
}
