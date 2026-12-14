package engine

// Point is a supply reading: unix seconds and percent.
type Point struct {
	TS  int64
	Pct float64
}

// DaysLeft fits a straight line through readings since the last refill and
// returns the days until it reaches zero, or -1 when there is not enough
// evidence (fewer than 3 readings, under a day of history, or no decline).
func DaysLeft(pts []Point) float64 {
	start := 0
	for i := 1; i < len(pts); i++ {
		if pts[i].Pct > pts[i-1].Pct+10 { // cartridge replaced
			start = i
		}
	}
	pts = pts[start:]
	if len(pts) < 3 || pts[len(pts)-1].TS-pts[0].TS < 86400 {
		return -1
	}
	// least squares slope in percent per day
	var sx, sy, sxx, sxy float64
	t0 := float64(pts[0].TS)
	for _, p := range pts {
		x := (float64(p.TS) - t0) / 86400
		sx, sy, sxx, sxy = sx+x, sy+p.Pct, sxx+x*x, sxy+x*p.Pct
	}
	n := float64(len(pts))
	den := n*sxx - sx*sx
	if den == 0 {
		return -1
	}
	slope := (n*sxy - sx*sy) / den
	if slope > -0.05 { // flat or rising: not consuming
		return -1
	}
	return pts[len(pts)-1].Pct / -slope
}
