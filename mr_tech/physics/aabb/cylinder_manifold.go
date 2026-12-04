package aabb

import "math"

// CylinderCylinderManifoldEval evaluates overlap or separation between two aligned cylinders using relative offset.
// It returns whether they intersect, the penetration or gap distance, and the separating/contact normal.
func CylinderCylinderManifoldEval(rx, ry, rz, sumR, sumZ float64) (hit bool, pen, gap, nx, ny, nz float64) {
	dXY := math.Sqrt(rx*rx + ry*ry)
	penR := sumR - dXY
	penZ := sumZ - math.Abs(rz)
	signZ := 1.0
	if rz < 0.0 {
		signZ = -1.0
	}
	if penR < 0.0 || penZ < 0.0 {
		if penR < 0.0 && penZ < 0.0 {
			gR, gZ := -penR, -penZ
			g := math.Sqrt(gR*gR + gZ*gZ)
			if g > 1e-12 && dXY > 1e-12 {
				invG := 1.0 / g
				invDXY := gR * invG / dXY
				return false, 0.0, g, rx * invDXY, ry * invDXY, signZ * (gZ * invG)
			}
			return false, 0.0, g, 0.0, 0.0, signZ
		}
		if penZ < 0.0 {
			return false, 0.0, -penZ, 0.0, 0.0, signZ
		}
		if dXY > 1e-12 {
			invDXY := 1.0 / dXY
			return false, 0.0, -penR, rx * invDXY, ry * invDXY, 0.0
		}
		return false, 0.0, -penR, 1.0, 0.0, 0.0
	}
	if penZ <= penR {
		return true, penZ, 0.0, 0.0, 0.0, signZ
	}
	if dXY > 1e-12 {
		invDXY := 1.0 / dXY
		return true, penR, 0.0, rx * invDXY, ry * invDXY, 0.0
	}
	return true, penR, 0.0, 1.0, 0.0, 0.0
}

// CylinderManifoldEval tests a vertical cylinder against an oriented box and returns SAT contact or separation data.
// It reports penetration depth and normal on overlap, or positive gap and separating normal otherwise.
func CylinderManifoldEval(cx, cy, cz, cR, cHZ, bx, by, bz float64, bAxes *Axes, bhx, bhy, bhz float64) (hit bool, pen, gap, nx, ny, nz float64) {
	st := CylinderOBBSatState{
		dx: cx - bx, dy: cy - by, dz: cz - bz,
		cR: cR, cHZ: cHZ,
		bAxes: bAxes, bhx: bhx, bhy: bhy, bhz: bhz,
		maxGap: -1.0,
		minPen: math.MaxFloat64,
		gz:     1.0,
		nz:     1.0,
	}
	st.TestAxis(0.0, 0.0, 1.0)
	for i := range 3 {
		ax, ay, az := bAxes.GetRow(i)
		st.TestAxis(ax, ay, az)
		st.TestAxis(-ay, ax, 0.0)
		st.TestAxis(ax, ay, 0.0)
	}

	sBest, qx, qy, qz := OBBClosestVerticalSegment(cx, cy, cz, cHZ, bx, by, bz, bAxes, bhx, bhy, bhz)
	st.TestAxis(cx-qx, cy-qy, 0.0)
	st.TestAxis(cx-qx, cy-qy, (cz+sBest)-qz)

	// Alternating projection steps refine skew 3D OBB edge vs circular cylinder rim separating directions.
	cRSq := cR * cR
	curQX, curQY, curQZ := qx, qy, qz
	for range 3 {
		vx, vy := curQX-cx, curQY-cy
		px, py := curQX, curQY
		if vxySq := vx*vx + vy*vy; vxySq > cRSq {
			inv := cR / math.Sqrt(vxySq)
			px, py = cx+vx*inv, cy+vy*inv
		}
		pz := max(cz-cHZ, min(cz+cHZ, curQZ))
		st.TestAxis(px-curQX, py-curQY, pz-curQZ)
		curQX, curQY, curQZ = OBBClosestPointOnWorld(px, py, pz, bx, by, bz, bAxes, bhx, bhy, bhz)
		st.TestAxis(px-curQX, py-curQY, pz-curQZ)
	}

	if st.separated {
		return false, 0.0, max(0.0, st.maxGap), st.gx, st.gy, st.gz
	}
	return true, st.minPen, 0.0, st.nx, st.ny, st.nz
}

// CylinderManifoldSweepInterval finds the first normalized time two swept vertical cylinders overlap.
// It returns whether an interval exists and whether entry is governed by the Z cap constraint.
func CylinderManifoldSweepInterval(rel0X, rel0Y, rel0Z, relVX, relVY, relVZ, sumR, sumZ float64) (tEnter float64, ok bool, fromZCap bool) {
	var tz0, tz1 float64
	if math.Abs(relVZ) <= 1e-12 {
		if math.Abs(rel0Z) > sumZ+1e-9 {
			return 0, false, false
		}
		tz0, tz1 = -math.MaxFloat64, math.MaxFloat64
	} else {
		invVZ := 1.0 / relVZ
		t1 := (-sumZ - rel0Z) * invVZ
		t2 := (sumZ - rel0Z) * invVZ
		if t1 < t2 {
			tz0, tz1 = t1, t2
		} else {
			tz0, tz1 = t2, t1
		}
	}

	var tr0, tr1 float64
	a := relVX*relVX + relVY*relVY
	b := rel0X*relVX + rel0Y*relVY
	c := rel0X*rel0X + rel0Y*rel0Y - sumR*sumR
	if a <= 1e-18 {
		if c > 1e-9 {
			return 0, false, false
		}
		tr0, tr1 = -math.MaxFloat64, math.MaxFloat64
	} else {
		disc := b*b - a*c
		if disc < 0.0 {
			return 0, false, false
		}
		sqrtD := math.Sqrt(disc)
		invA := 1.0 / a
		tr0 = (-b - sqrtD) * invA
		tr1 = (-b + sqrtD) * invA
	}

	tStart := max(0.0, tz0, tr0)
	tEnd := min(1.0, tz1, tr1)
	if tStart > tEnd+1e-9 || tEnd < -1e-9 || tStart > 1.0+1e-9 {
		return 0, false, false
	}
	if tEnd <= tStart+1e-12 {
		return 0, false, false
	}
	if tStart < 0.0 {
		tStart = 0.0
	}
	return tStart, true, tz0 > tr0
}

// CylinderManifoldSweptNormal returns the contact normal for a swept cylinder hit at the given relative position and velocity.
// It selects an axial cap normal when fromZCap is true, otherwise a radial normal with velocity fallback.
func CylinderManifoldSweptNormal(rx, ry, rz, vx, vy, vz float64, fromZCap bool) (float64, float64, float64) {
	if fromZCap {
		if rz > 0.0 || (rz == 0.0 && vz < 0.0) {
			return 0.0, 0.0, 1.0
		}
		return 0.0, 0.0, -1.0
	}
	if dSq := rx*rx + ry*ry; dSq > 1e-24 {
		inv := 1.0 / math.Sqrt(dSq)
		return rx * inv, ry * inv, 0.0
	}
	if dvSq := vx*vx + vy*vy; dvSq > 1e-24 {
		inv := -1.0 / math.Sqrt(dvSq)
		return vx * inv, vy * inv, 0.0
	}
	return 1.0, 0.0, 0.0
}

// CylinderOBBSatState stores intermediate SAT data for cylinder versus oriented bounding box overlap tests.
type CylinderOBBSatState struct {
	dx, dy, dz    float64
	cR, cHZ       float64
	bAxes         *Axes
	bhx, bhy, bhz float64
	separated     bool
	maxGap        float64
	gx, gy, gz    float64
	minPen        float64
	nx, ny, nz    float64
}

// TestAxis evaluates a candidate SAT axis for the cylinder-OBB pair.
// It normalizes valid axes and records the largest separating gap or smallest penetration.
func (st *CylinderOBBSatState) TestAxis(ax, ay, az float64) {
	lenSq := ax*ax + ay*ay + az*az
	if lenSq <= 1e-24 {
		return
	}
	if math.Abs(lenSq-1.0) > 1e-12 {
		inv := 1.0 / math.Sqrt(lenSq)
		ax *= inv
		ay *= inv
		az *= inv
	}
	proj := st.dx*ax + st.dy*ay + st.dz*az
	if proj < 0.0 {
		ax, ay, az, proj = -ax, -ay, -az, -proj
	}
	cylExt := st.cR*math.Sqrt(ax*ax+ay*ay) + st.cHZ*math.Abs(az)
	obbExt := st.bAxes.ProjectNormal(ax, ay, az, st.bhx, st.bhy, st.bhz)
	ov := cylExt + obbExt - proj
	if ov <= 0.0 {
		g := -ov
		st.separated = true
		if g > st.maxGap {
			st.maxGap = g
			st.gx, st.gy, st.gz = ax, ay, az
		}
	} else if !st.separated && ov < st.minPen {
		st.minPen = ov
		st.nx, st.ny, st.nz = ax, ay, az
	}
}
