package aabb

import "math"

// MaxManifoldPoints is the maximum number of contact points retained in a collision manifold.
const MaxManifoldPoints = 4
const MaxCandidatePoints = 8

// OBBClosestPointOnWorld returns the closest world-space point on an oriented bounding box to the given point.
// It clamps the point's projection onto each box axis to the corresponding half-extent.
func OBBClosestPointOnWorld(px, py, pz, bx, by, bz float64, bAxes *Axes, bhx, bhy, bhz float64) (float64, float64, float64) {
	rx, ry, rz := px-bx, py-by, pz-bz
	h := [3]float64{bhx, bhy, bhz}
	qx, qy, qz := bx, by, bz
	for k := range 3 {
		ax, ay, az := bAxes.GetRow(k)
		d := rx*ax + ry*ay + rz*az
		if d < -h[k] {
			d = -h[k]
		} else if d > h[k] {
			d = h[k]
		}
		qx += d * ax
		qy += d * ay
		qz += d * az
	}
	return qx, qy, qz
}

// OBBEvalVertSegDistSq returns the squared distance from a segment point to an OBB in local coordinates.
// The segment point is evaluated as u+s*ez and clamped against half-extents h on each axis.
func OBBEvalVertSegDistSq(u, ez, h [3]float64, s float64) float64 {
	sum := 0.0
	for k := range 3 {
		p := u[k] + s*ez[k]
		if p < -h[k] {
			d := p + h[k]
			sum += d * d
		} else if p > h[k] {
			d := p - h[k]
			sum += d * d
		}
	}
	return sum
}

// OBBClosestVerticalSegment finds the closest point pair between a vertical segment and an oriented box.
// It returns the segment offset and the closest point on the box in world coordinates.
func OBBClosestVerticalSegment(cx, cy, cz, cHZ, bx, by, bz float64, bAxes *Axes, bhx, bhy, bhz float64) (float64, float64, float64, float64) {
	rx, ry, rz := cx-bx, cy-by, cz-bz
	var u, ez [3]float64
	h := [3]float64{bhx, bhy, bhz}
	for k := range 3 {
		ax, ay, az := bAxes.GetRow(k)
		u[k] = rx*ax + ry*ay + rz*az
		ez[k] = az
	}
	var pts [8]float64
	pts[0] = -cHZ
	pts[1] = cHZ
	n := 2
	for k := range 3 {
		if math.Abs(ez[k]) <= 1e-12 {
			continue
		}
		inv := 1.0 / ez[k]
		t0 := (-h[k] - u[k]) * inv
		if t0 > -cHZ && t0 < cHZ {
			pts[n] = t0
			n++
		}
		t1 := (h[k] - u[k]) * inv
		if t1 > -cHZ && t1 < cHZ {
			pts[n] = t1
			n++
		}
	}
	for i := 1; i < n; i++ {
		v := pts[i]
		j := i - 1
		for j >= 0 && pts[j] > v {
			pts[j+1] = pts[j]
			j--
		}
		pts[j+1] = v
	}

	sBest := -cHZ
	bestSq := OBBEvalVertSegDistSq(u, ez, h, sBest)
	if dEnd := OBBEvalVertSegDistSq(u, ez, h, cHZ); dEnd < bestSq {
		bestSq = dEnd
		sBest = cHZ
	}
	for i := 0; i < n-1; i++ {
		a, b := pts[i], pts[i+1]
		if b-a <= 1e-12 {
			continue
		}
		mid := 0.5 * (a + b)
		num, denom := 0.0, 0.0
		for k := range 3 {
			p := u[k] + mid*ez[k]
			if p < -h[k] {
				num -= ez[k] * (u[k] + h[k])
				denom += ez[k] * ez[k]
			} else if p > h[k] {
				num -= ez[k] * (u[k] - h[k])
				denom += ez[k] * ez[k]
			}
		}
		sCand := mid
		if denom > 1e-12 {
			sCand = num / denom
			if sCand < a {
				sCand = a
			} else if sCand > b {
				sCand = b
			}
		}
		if d := OBBEvalVertSegDistSq(u, ez, h, sCand); d < bestSq {
			bestSq = d
			sBest = sCand
		}
	}

	qx, qy, qz := bx, by, bz
	for k := range 3 {
		ax, ay, az := bAxes.GetRow(k)
		qk := u[k] + sBest*ez[k]
		if qk < -h[k] {
			qk = -h[k]
		} else if qk > h[k] {
			qk = h[k]
		}
		qx += qk * ax
		qy += qk * ay
		qz += qk * az
	}
	return sBest, qx, qy, qz
}

// OBBManifold stores the result of an oriented bounding box contact test.
// It includes collision state, contact normal, penetration or gap, and generated contact points.
type OBBManifold struct {
	hit                       bool
	gap                       float64
	normalX, normalY, normalZ float64
	points                    *ContactPoints
	candidates                *ContactPoints
	sat                       *Sat
	clipA                     *ClipPolygon
	clipB                     *ClipPolygon
	qInterpA                  *Quaternion
	qInterpB                  *Quaternion
	axesA                     *Axes
	axesB                     *Axes
}

// NewOBBManifold creates a reusable OBB contact manifold with initialized SAT scratch state.
func NewOBBManifold() *OBBManifold {
	return &OBBManifold{
		sat:        NewSat(),
		points:     NewContactPoints(),
		candidates: NewContactPoints(),
		clipA:      NewClipPolygon(),
		clipB:      NewClipPolygon(),
		qInterpA:   NewQuaternionEmpty(),
		qInterpB:   NewQuaternionEmpty(),
		axesA:      NewAxis(0, 0, 0, 0, 0, 0, 0, 0, 0),
		axesB:      NewAxis(0, 0, 0, 0, 0, 0, 0, 0, 0),
	}
}

// GetNormal returns the contact normal components for the manifold.
func (om *OBBManifold) GetNormal() (float64, float64, float64) {
	return om.normalX, om.normalY, om.normalZ
}

// GetHit reports whether the last contact test found an intersection.
func (om *OBBManifold) GetHit() bool {
	return om.hit
}

// GetGap returns the separation gap from the last contact test, or zero when the boxes overlap.
func (om *OBBManifold) GetGap() float64 {
	return om.gap
}

// GetPenetration returns the contact penetration depth from the current manifold.
func (om *OBBManifold) GetPenetration() float64 {
	return om.points.GetPenetration()
}

// GetCount returns the number of contact points in the manifold.
func (om *OBBManifold) GetCount() int {
	return om.points.GetCount()
}

// GetPoint returns the world-space x, y, z coordinates and penetration depth of contact point i.
func (om *OBBManifold) GetPoint(i int) (float64, float64, float64, float64) {
	return om.points.GetIndex(i)
}

// ComputeAtOffset computes the contact manifold between r and other with other translated by the given offset.
func (om *OBBManifold) ComputeAtOffset(self *BoundingBox, other *BoundingBox, offX, offY, offZ float64) {
	tx, ty, tz := other.center.Get()
	px, py, pz := self.center.Get()
	scx, scy, scz := self.size.GetCenter()
	ocx, ocy, ocz := other.size.GetCenter()

	om.sat.Compute(tx-px+offX, ty-py+offY, tz-pz+offZ, self.axis, scx, scy, scz, other.axis, ocx, ocy, ocz)
	if !om.sat.hit {
		om.hit = false
		om.gap = om.sat.maxGap
		om.normalX, om.normalY, om.normalZ = om.sat.GetNormal()
		om.points.SetPenetration(0)
		om.points.SetCount(0)
		return
	}

	om.buildFromSat(om.sat, om.clipA, om.clipB, px, py, pz, self.axis, scx, scy, scz, tx+offX, ty+offY, tz+offZ, other.axis, ocx, ocy, ocz)
}

// ComputeSweptAtOffset evaluates discrete t=1 SAT first and falls back to angular+linear conservative advancement CCD
// over t in [0, 1] when boxes move rapidly or rotate through each other. It returns the impact time toi in [0, 1].
func (om *OBBManifold) ComputeSweptAtOffset(self *BoundingBox, other *BoundingBox, dAX, dAY, dAZ, dBX, dBY, dBZ float64) float64 {
	offX, offY, offZ := dBX-dAX, dBY-dAY, dBZ-dAZ
	om.ComputeAtOffset(self, other, offX, offY, offZ)

	thetaA, radA := self.GetAngularSweepBounds()
	thetaB, radB := other.GetAngularSweepBounds()
	rotBound := radA*thetaA + radB*thetaB
	offLen := math.Sqrt(offX*offX + offY*offY + offZ*offZ)
	totalSweep := offLen + rotBound
	if totalSweep <= 1e-4 {
		return 1.0
	}

	if om.hit {
		minDim := min(
			self.GetWidth(), self.GetHeight(), self.GetDepth(),
			other.GetWidth(), other.GetHeight(), other.GetDepth(),
		)
		if totalSweep <= minDim*0.5 {
			return 1.0
		}
		if (om.normalX*offX + om.normalY*offY + om.normalZ*offZ) >= -1e-4 {
			// Skip CCD only if bodies were already overlapping at t=0; if separated at t=0 they tunneled past halfway.
			ax0, ay0, az0 := self.center.Get()
			bx0, by0, bz0 := other.center.Get()
			scx, scy, scz := self.size.GetCenter()
			ocx, ocy, ocz := other.size.GetCenter()
			axesA := self.axis
			if thetaA > 0.0 {
				om.axesA.Set(self.qPrev.ToAxes())
				axesA = om.axesA
			}
			axesB := other.axis
			if thetaB > 0.0 {
				om.axesB.Set(other.qPrev.ToAxes())
				axesB = om.axesB
			}
			om.sat.Compute(bx0-ax0, by0-ay0, bz0-az0, axesA, scx, scy, scz, axesB, ocx, ocy, ocz)
			if om.sat.hit {
				return 1.0
			}
		}
	}

	missHit := om.hit
	missGap := om.gap
	missNX, missNY, missNZ := om.normalX, om.normalY, om.normalZ
	missPen := om.points.GetPenetration()
	missCount := om.points.GetCount()

	if toi, ok := om.findSweptImpact(om.sat, om.clipA, om.clipB, self, other, dAX, dAY, dAZ, dBX, dBY, dBZ, offX, offY, offZ, offLen, thetaA, radA, thetaB, radB, rotBound, !missHit); ok {
		return toi
	}

	om.hit = missHit
	om.gap = missGap
	om.normalX, om.normalY, om.normalZ = missNX, missNY, missNZ
	om.points.SetPenetration(missPen)
	om.points.SetCount(missCount)
	return 1.0
}

// findSweptImpact advances two moving OBBs to their first swept contact and builds the contact manifold.
// It returns the impact time in [0,1] and whether an impact was found.
func (om *OBBManifold) findSweptImpact(sat *Sat, clipA, clipB *ClipPolygon, r, other *BoundingBox, dAX, dAY, dAZ, dBX, dBY, dBZ float64, offX, offY, offZ, offLen, thetaA, radA, thetaB, radB, rotBound float64, separatedAtEnd bool) (float64, bool) {
	const maxCAIter = 32
	const ccdGapTol = 1e-3
	const minProgressStep = 1e-12

	ax0, ay0, az0 := r.center.Get()
	bx0, by0, bz0 := other.center.Get()
	scx, scy, scz := r.size.GetCenter()
	ocx, ocy, ocz := other.size.GetCenter()
	baseDX, baseDY, baseDZ := bx0-ax0, by0-ay0, bz0-az0

	rotA := thetaA > 0.0
	rotB := thetaB > 0.0
	curAxesA := r.axis
	curAxesB := other.axis

	t := 0.0
	closeRate := 0.0
	hitFound := false

	for iter := range maxCAIter {
		if rotA {
			r.qPrev.Slerp(r.qRotation, t, om.qInterpA)
			om.axesA.Set(om.qInterpA.ToAxes())
			curAxesA = om.axesA
		}
		if rotB {
			other.qPrev.Slerp(other.qRotation, t, om.qInterpB)
			om.axesB.Set(om.qInterpB.ToAxes())
			curAxesB = om.axesB
		}

		curDX := baseDX + offX*t
		curDY := baseDY + offY*t
		curDZ := baseDZ + offZ*t
		sat.Compute(curDX, curDY, curDZ, curAxesA, scx, scy, scz, curAxesB, ocx, ocy, ocz)
		if sat.hit {
			// A pre-existing t=0 overlap that separates cleanly by t=1 is not a swept impact.
			if iter == 0 && separatedAtEnd && (offX*sat.nx+offY*sat.ny+offZ*sat.nz) <= 0.0 && (thetaA+thetaB) < 0.5 {
				return 1.0, false
			}
			hitFound = true
			break
		}
		gap := sat.maxGap
		gx, gy, gz := sat.gx, sat.gy, sat.gz
		// Bound rotational lever arm by maximum reachable separation over [t, 1] using constant-speed Slerp rates.
		effRotBound := 0.0
		if rotA || rotB {
			maxFutureDist := math.Sqrt(curDX*curDX+curDY*curDY+curDZ*curDZ) + offLen*(1.0-t)
			effRadA := min(radA, maxFutureDist+radB)
			effRadB := min(radB, maxFutureDist+radA)
			effRotBound = effRadA*thetaA + effRadB*thetaB
		}
		closeRate = max(0.0, offX*gx+offY*gy+offZ*gz) + effRotBound
		if gap <= ccdGapTol {
			if closeRate > 1e-9 && t < 1.0 {
				t = min(1.0, t+(gap+1e-4)/closeRate)
				if rotA {
					r.qPrev.Slerp(r.qRotation, t, om.qInterpA)
					om.axesA.Set(om.qInterpA.ToAxes())
					curAxesA = om.axesA
				}
				if rotB {
					other.qPrev.Slerp(other.qRotation, t, om.qInterpB)
					om.axesB.Set(om.qInterpB.ToAxes())
					curAxesB = om.axesB
				}
				sat.Compute(baseDX+offX*t, baseDY+offY*t, baseDZ+offZ*t, curAxesA, scx, scy, scz, curAxesB, ocx, ocy, ocz)
			}
			hitFound = true
			break
		}
		if closeRate <= 1e-9 {
			return 1.0, false
		}
		dtStep := gap / closeRate
		if dtStep < minProgressStep {
			dtStep = minProgressStep
		}
		t += dtStep
		if t > 1.0 {
			return 1.0, false
		}
	}

	if !hitFound {
		return 1.0, false
	}

	axT, ayT, azT := ax0+dAX*t, ay0+dAY*t, az0+dAZ*t
	bxT, byT, bzT := bx0+dBX*t, by0+dBY*t, bz0+dBZ*t
	if sat.hit && sat.contactAxis >= 0 {
		om.buildFromSat(sat, clipA, clipB, axT, ayT, azT, curAxesA, scx, scy, scz, bxT, byT, bzT, curAxesB, ocx, ocy, ocz)
	} else {
		om.hit = true
		om.normalX, om.normalY, om.normalZ = sat.gx, sat.gy, sat.gz
		om.points.SetPenetration(max(1e-4, -sat.maxGap))
		om.gap = 0.0
		sx, sy, sz := curAxesA.ComputeStabilizedContactPoint(axT, ayT, azT, -om.normalX, -om.normalY, -om.normalZ, scx, scy, scz)
		om.points.SetSinglePoint(sx, sy, sz, om.points.GetPenetration())
	}

	remT := 1.0 - t
	linAdv := max(0.0, offX*om.normalX+offY*om.normalY+offZ*om.normalZ) * remT
	angAdv := rotBound * remT * 0.5
	if advPen := linAdv + angAdv; advPen > om.points.GetPenetration() {
		om.points.SetPenetration(advPen)
	}
	shiftX := 0.5 * remT * (dAX + dBX)
	shiftY := 0.5 * remT * (dAY + dBY)
	shiftZ := 0.5 * remT * (dAZ + dBZ)
	om.points.Shift(shiftX, shiftY, shiftZ)
	return t, true
}

// buildFromSat populates the manifold from a successful SAT result and builds edge or face contacts.
func (om *OBBManifold) buildFromSat(sat *Sat, clipA, clipB *ClipPolygon, ax, ay, az float64, aAxes *Axes, ahx, ahy, ahz float64, bx, by, bz float64, bAxes *Axes, bhx, bhy, bhz float64) {
	om.hit = true
	om.points.SetPenetration(sat.contactPen)
	om.points.SetCount(0)
	om.gap = 0.0
	om.normalX, om.normalY, om.normalZ = sat.GetNormal()

	if sat.contactAxis >= 6 {
		cx, cy, cz, cPen := sat.BuildEdgeManifoldAxes(ax, ay, az, aAxes, ahx, ahy, ahz, bx, by, bz, bAxes, bhx, bhy, bhz)
		om.points.SetSinglePoint(cx, cy, cz, cPen)
		return
	}

	rcx, rcy, rcz, rnx, rny, rnz, single := sat.BuildFaceManifoldAxes(clipA, clipB, ax, ay, az, aAxes, ahx, ahy, ahz, bx, by, bz, bAxes, bhx, bhy, bhz)
	if single {
		om.points.SetSinglePoint(rcx, rcy, rcz, sat.contactPen)
		return
	}
	candidatesCount := om.candidates.CollectPlaneCandidates(clipA, rcx, rcy, rcz, rnx, rny, rnz, 0.5, 0.0)
	om.candidates.FinalizeInto(om.points, candidatesCount, rcx, rcy, rcz, sat.contactPen)
}

// ComputeStaticTriangle clips the incident face of OBB self (shifted by offX, offY, offZ) against the static triangle
// (v0, v1, v2) with plane normal (nx, ny, nz) pointing toward self, retaining up to MaxManifoldPoints contact points.
// It reports whether clipping produced at least one penetrating contact point.
func (om *OBBManifold) ComputeStaticTriangle(self *BoundingBox, offX, offY, offZ float64, nx, ny, nz float64, v0x, v0y, v0z, v1x, v1y, v1z, v2x, v2y, v2z float64, maxPen float64) bool {
	om.hit = true
	om.normalX, om.normalY, om.normalZ = nx, ny, nz
	om.points.SetPenetration(maxPen)
	om.gap = 0.0

	px, py, pz := self.center.Get()
	hx, hy, hz := self.size.GetCenter()
	om.clipA.FillIncidentFaceQuad(px+offX, py+offY, pz+offZ, self.axis, hx, hy, hz, nx, ny, nz)

	// Align triangle winding normal with (nx, ny, nz) so edge×effN points strictly outward from each edge.
	e1x, e1y, e1z := v1x-v0x, v1y-v0y, v1z-v0z
	e2x, e2y, e2z := v2x-v0x, v2y-v0y, v2z-v0z
	tnx := e1y*e2z - e1z*e2y
	tny := e1z*e2x - e1x*e2z
	tnz := e1x*e2y - e1y*e2x
	effNX, effNY, effNZ := nx, ny, nz
	if tnx*nx+tny*ny+tnz*nz < 0.0 {
		effNX, effNY, effNZ = -nx, -ny, -nz
	}

	// Odd number of clipping passes (3 edges) alternates clipA -> clipB -> clipA -> clipB,
	// so the final clipped polygon lands in clipB; a 4th edge would end in clipA.
	if !om.clipA.ClipEdgeHalfSpace(om.clipB, v0x, v0y, v0z, v1x, v1y, v1z, effNX, effNY, effNZ) ||
		!om.clipB.ClipEdgeHalfSpace(om.clipA, v1x, v1y, v1z, v2x, v2y, v2z, effNX, effNY, effNZ) ||
		!om.clipA.ClipEdgeHalfSpace(om.clipB, v2x, v2y, v2z, v0x, v0y, v0z, effNX, effNY, effNZ) {
		om.points.SetCount(0)
		return false
	}

	candidatesCount := om.candidates.CollectPlaneCandidates(om.clipB, v0x, v0y, v0z, nx, ny, nz, 1.0, maxPen)
	if candidatesCount == 0 {
		om.points.SetCount(0)
		return false
	}
	om.candidates.FinalizeInto(om.points, candidatesCount, v0x, v0y, v0z, maxPen)
	return om.points.GetCount() > 0
}

// ComputeCylinderSweptAtOffset computes swept cylinder-cylinder contact at offset motion and returns time of impact.
func (om *OBBManifold) ComputeCylinderSweptAtOffset(cAX, cAY, cAZ, dAX, dAY, dAZ, rA, hzA float64, cBX, cBY, cBZ, dBX, dBY, dBZ, rB, hzB float64) float64 {
	rel0X, rel0Y, rel0Z := cAX-cBX, cAY-cBY, cAZ-cBZ
	relVX, relVY, relVZ := dAX-dBX, dAY-dBY, dAZ-dBZ
	rel1X, rel1Y, rel1Z := rel0X+relVX, rel0Y+relVY, rel0Z+relVZ
	sumR, sumZ := rA+rB, hzA+hzB

	hit1, pen1, gap1, nx1, ny1, nz1 := CylinderCylinderManifoldEval(rel1X, rel1Y, rel1Z, sumR, sumZ)
	totalSweep := math.Sqrt(relVX*relVX + relVY*relVY + relVZ*relVZ)
	if totalSweep > 1e-4 {
		minDim := 2.0 * min(rA, hzA, rB, hzB)
		needCCD := !hit1
		if hit1 && totalSweep > minDim*0.5 {
			needCCD = true
			if -(relVX*nx1 + relVY*ny1 + relVZ*nz1) >= -1e-4 {
				hit0, _, _, _, _, _ := CylinderCylinderManifoldEval(rel0X, rel0Y, rel0Z, sumR, sumZ)
				if hit0 {
					needCCD = false
				}
			}
		}
		if needCCD {
			if t, ok, fromZCap := CylinderManifoldSweepInterval(rel0X, rel0Y, rel0Z, relVX, relVY, relVZ, sumR, sumZ); ok {
				relTX, relTY, relTZ := rel0X+relVX*t, rel0Y+relVY*t, rel0Z+relVZ*t
				nxT, nyT, nzT := CylinderManifoldSweptNormal(relTX, relTY, relTZ, relVX, relVY, relVZ, fromZCap)
				remT := 1.0 - t
				linAdv := max(0.0, -(relVX*nxT+relVY*nyT+relVZ*nzT)) * remT
				if linAdv > 1e-6 || (hit1 && pen1 > 0.0) {
					pen := max(1e-4, linAdv)
					om.hit = true
					om.gap = 0.0
					om.normalX, om.normalY, om.normalZ = nxT, nyT, nzT
					om.populateCylinderCylinderContact(cAX+dAX*t, cAY+dAY*t, cAZ+dAZ*t, rA, hzA, cBX+dBX*t, cBY+dBY*t, cBZ+dBZ*t, rB, hzB, nxT, nyT, nzT, pen)
					om.points.Shift(0.5*remT*(dAX+dBX), 0.5*remT*(dAY+dBY), 0.5*remT*(dAZ+dBZ))
					return t
				}
			}
		}
	}

	if !hit1 {
		om.hit = false
		om.gap = gap1
		om.normalX, om.normalY, om.normalZ = nx1, ny1, nz1
		om.points.SetPenetration(0)
		om.points.SetCount(0)
		return 1.0
	}

	om.hit = true
	om.gap = 0.0
	om.normalX, om.normalY, om.normalZ = nx1, ny1, nz1
	om.populateCylinderCylinderContact(cAX+dAX, cAY+dAY, cAZ+dAZ, rA, hzA, cBX+dBX, cBY+dBY, cBZ+dBZ, rB, hzB, nx1, ny1, nz1, pen1)
	return 1.0
}

// ComputeCylinderOBBSweptAtOffset computes swept cylinder-vs-OBB contact at the given motion offsets.
// It updates the manifold with end-state contact data or impact time and returns the time of impact.
func (om *OBBManifold) ComputeCylinderOBBSweptAtOffset(cX, cY, cZ, dCX, dCY, dCZ, cR, cHZ float64, box *BoundingBox, dBX, dBY, dBZ float64) float64 {
	bx0, by0, bz0 := box.center.Get()
	bhx, bhy, bhz := box.size.GetCenter()
	c1X, c1Y, c1Z := cX+dCX, cY+dCY, cZ+dCZ
	b1X, b1Y, b1Z := bx0+dBX, by0+dBY, bz0+dBZ

	hit1, pen1, gap1, nx1, ny1, nz1 := CylinderManifoldEval(c1X, c1Y, c1Z, cR, cHZ, b1X, b1Y, b1Z, box.axis, bhx, bhy, bhz)

	offX, offY, offZ := dBX-dCX, dBY-dCY, dBZ-dCZ
	thetaB, radB := box.GetAngularSweepBounds()
	rotBound := radB * thetaB
	offLen := math.Sqrt(offX*offX + offY*offY + offZ*offZ)
	totalSweep := offLen + rotBound
	if totalSweep > 1e-4 {
		minDim := min(2.0*cR, 2.0*cHZ, box.GetWidth(), box.GetHeight(), box.GetDepth())
		needCCD := !hit1
		if hit1 && totalSweep > minDim*0.5 {
			needCCD = true
			if (nx1*offX + ny1*offY + nz1*offZ) >= -1e-4 {
				axesB := box.axis
				if thetaB > 0.0 {
					om.axesB.Set(box.qPrev.ToAxes())
					axesB = om.axesB
				}
				if hit0, _, _, _, _, _ := CylinderManifoldEval(cX, cY, cZ, cR, cHZ, bx0, by0, bz0, axesB, bhx, bhy, bhz); hit0 {
					needCCD = false
				}
			}
		}
		if needCCD {
			if toi, ok := om.findCylinderOBBSweptImpact(cX, cY, cZ, dCX, dCY, dCZ, cR, cHZ, box, dBX, dBY, dBZ, offX, offY, offZ, offLen, thetaB, radB, rotBound); ok {
				return toi
			}
		}
	}

	if !hit1 {
		om.hit = false
		om.gap = gap1
		om.normalX, om.normalY, om.normalZ = nx1, ny1, nz1
		om.points.SetPenetration(0)
		om.points.SetCount(0)
		return 1.0
	}

	om.hit = true
	om.gap = 0.0
	om.normalX, om.normalY, om.normalZ = nx1, ny1, nz1
	om.populateCylinderOBBContact(c1X, c1Y, c1Z, cR, cHZ, b1X, b1Y, b1Z, box.axis, bhx, bhy, bhz, nx1, ny1, nz1, pen1)
	return 1.0
}

// ComputeOBBCylinderSweptAtOffset computes swept OBB-vs-cylinder contact and returns the impact time in [0, 1].
// The resulting manifold normal is oriented for the OBB as the first shape.
func (om *OBBManifold) ComputeOBBCylinderSweptAtOffset(box *BoundingBox, dAX, dAY, dAZ float64, cX, cY, cZ, dBX, dBY, dBZ, cR, cHZ float64) float64 {
	toi := om.ComputeCylinderOBBSweptAtOffset(cX, cY, cZ, dBX, dBY, dBZ, cR, cHZ, box, dAX, dAY, dAZ)
	om.normalX = -om.normalX
	om.normalY = -om.normalY
	om.normalZ = -om.normalZ
	return toi
}

// populateCylinderCylinderContact builds a single contact point and penetration for an overlapping cylinder pair.
// It selects cap or side contact placement from the contact normal and cylinder overlap.
func (om *OBBManifold) populateCylinderCylinderContact(lx, ly, lz, rA, hzA, rx, ry, rz, rB, hzB, nx, ny, nz, pen float64) {
	om.points.SetPenetration(pen)
	if math.Abs(nz) >= 0.7 {
		relX, relY := lx-rx, ly-ry
		dXY := math.Sqrt(relX*relX + relY*relY)
		px, py := lx, ly
		if dXY > 1e-12 {
			uMin := max(-rB, dXY-rA)
			uMax := min(rB, dXY+rA)
			scale := 0.5 * (uMin + uMax) / dXY
			px = rx + relX*scale
			py = ry + relY*scale
		}
		signZ := 1.0
		if nz < 0.0 {
			signZ = -1.0
		}
		pz := 0.5 * ((lz - signZ*hzA) + (rz + signZ*hzB))
		om.points.SetSinglePoint(px, py, pz, pen)
		return
	}

	dx, dy := lx-rx, ly-ry
	dXY := math.Sqrt(dx*dx + dy*dy)
	uMid := 0.5 * ((dXY - rA) + rB)
	px := rx + nx*uMid
	py := ry + ny*uMid
	zMin := max(lz-hzA, rz-hzB)
	zMax := min(lz+hzA, rz+hzB)
	var pz float64
	if zMin <= zMax {
		pz = 0.5 * (zMin + zMax)
	} else {
		pz = 0.5 * (lz + rz)
	}
	om.points.SetSinglePoint(px, py, pz, pen)
}

// populateCylinderOBBContact builds contact points for a cylinder-OBB overlap using the supplied normal and penetration.
// It emits a midpoint fallback for side contacts and clips cap contacts against the OBB face when applicable.
func (om *OBBManifold) populateCylinderOBBContact(cx, cy, cz, cR, cHZ float64, bx, by, bz float64, bAxes *Axes, bhx, bhy, bhz float64, nx, ny, nz, pen float64) {
	// Single-point midpoint fallback shared by side contacts and tilted Z-cap fallback.
	var cxS, cyS float64
	if hXYSq := nx*nx + ny*ny; hXYSq > 1e-18 {
		inv := cR / math.Sqrt(hXYSq)
		cxS = cx - nx*inv
		cyS = cy - ny*inv
	} else {
		cxS, cyS = cx, cy
	}
	_, _, bExtZ := bAxes.Project(bhx, bhy, bhz)
	zMin := max(cz-cHZ, bz-bExtZ)
	zMax := min(cz+cHZ, bz+bExtZ)
	var pzMid float64
	if zMin <= zMax {
		pzMid = 0.5 * (zMin + zMax)
	} else {
		pzMid = max(cz-cHZ, min(cz+cHZ, bz))
	}
	qBx, qBy, qBz := OBBClosestPointOnWorld(cx, cy, pzMid, bx, by, bz, bAxes, bhx, bhy, bhz)
	if math.Abs(qBx-cx) <= 1e-9 && math.Abs(qBy-cy) <= 1e-9 && math.Abs(qBz-pzMid) <= 1e-9 {
		dB := (cx-bx)*nx + (cy-by)*ny + (pzMid-bz)*nz
		obbExt := bAxes.ProjectNormal(nx, ny, nz, bhx, bhy, bhz)
		shift := obbExt - dB
		qBx = cx + shift*nx
		qBy = cy + shift*ny
		qBz = pzMid + shift*nz
	}
	fx := 0.5 * (cxS + qBx)
	fy := 0.5 * (cyS + qBy)
	var fz float64
	if math.Abs(nz) >= 0.7 {
		signZ := 1.0
		if nz < 0.0 {
			signZ = -1.0
		}
		zCap := cz - signZ*cHZ
		fz = 0.5 * (zCap + qBz)
	} else {
		fz = pzMid
	}

	om.points.SetPenetration(pen)
	if math.Abs(nz) < 0.7 {
		om.points.SetSinglePoint(fx, fy, fz, pen)
		return
	}

	h := [3]float64{bhx, bhy, bhz}
	dom := 0
	bestDot := -1.0
	bestSignedDot := 0.0
	for i := range 3 {
		ax, ay, az := bAxes.GetRow(i)
		d := ax*nx + ay*ny + az*nz
		if ad := math.Abs(d); ad > bestDot {
			bestDot = ad
			bestSignedDot = d
			dom = i
		}
	}
	sDom := 1.0
	if bestSignedDot < 0.0 {
		sDom = -1.0
	}
	fnX, fnY, fnZ := bAxes.GetRow(dom)
	fnX, fnY, fnZ = fnX*sDom, fnY*sDom, fnZ*sDom
	if math.Abs(fnZ) < 0.5 {
		om.points.SetSinglePoint(fx, fy, fz, pen)
		return
	}
	invFnZ := 1.0 / fnZ
	fcX := bx + h[dom]*fnX
	fcY := by + h[dom]*fnY
	fcZ := bz + h[dom]*fnZ

	uIdx, vIdx := (dom+1)%3, (dom+2)%3
	buX, buY, buZ := bAxes.GetRow(uIdx)
	bvX, bvY, bvZ := bAxes.GetRow(vIdx)
	hu, hv := h[uIdx], h[vIdx]

	signZ := 1.0
	if nz < 0.0 {
		signZ = -1.0
	}
	zCap := cz - signZ*cHZ
	cRSq := cR * cR
	cRPadSq := (cR + 1e-2) * (cR + 1e-2)

	signs := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	candidatesCount := 0
	for ci := range 4 {
		e0, e1 := signs[ci][0]*hu, signs[ci][1]*hv
		px := fcX + e0*buX + e1*bvX
		py := fcY + e0*buY + e1*bvY
		pz := fcZ + e0*buZ + e1*bvZ
		// Alternate projection between horizontal cylinder disk and OBB face rectangle so overhanging faces clip to disk edge.
		for range 3 {
			vx, vy := px-cx, py-cy
			if dSq := vx*vx + vy*vy; dSq > cRSq {
				inv := cR / math.Sqrt(dSq)
				px = cx + vx*inv
				py = cy + vy*inv
			}
			pz = fcZ - (fnX*(px-fcX)+fnY*(py-fcY))*invFnZ
			rx, ry, rz := px-fcX, py-fcY, pz-fcZ
			du := max(-hu, min(hu, rx*buX+ry*buY+rz*buZ))
			dv := max(-hv, min(hv, rx*bvX+ry*bvY+rz*bvZ))
			px = fcX + du*buX + dv*bvX
			py = fcY + du*buY + dv*bvY
			pz = fcZ + du*buZ + dv*bvZ
		}
		if (px-cx)*(px-cx)+(py-cy)*(py-cy) > cRPadSq {
			continue
		}
		cornerPen := signZ * (pz - zCap)
		if cornerPen <= 0.0 {
			continue
		}
		if cornerPen > pen {
			cornerPen = pen
		}
		midZ := 0.5 * (zCap + pz)
		candidatesCount = om.candidates.RemoveDuplicate(candidatesCount, cornerPen, px, py, midZ)
	}

	om.candidates.FinalizeInto(om.points, candidatesCount, fx, fy, fz, pen)
}

// findCylinderOBBSweptImpact advances a swept cylinder and OBB to the first impact time.
// It returns the impact fraction and whether contact was found, updating the manifold on hit.
func (om *OBBManifold) findCylinderOBBSweptImpact(cX, cY, cZ, dCX, dCY, dCZ, cR, cHZ float64, box *BoundingBox, dBX, dBY, dBZ, offX, offY, offZ, offLen, thetaB, radB, rotBound float64) (float64, bool) {
	const maxCAIter = 32
	const ccdGapTol = 1e-3
	const minProgressStep = 1e-12

	bx0, by0, bz0 := box.center.Get()
	bhx, bhy, bhz := box.size.GetCenter()
	baseDX, baseDY, baseDZ := bx0-cX, by0-cY, bz0-cZ

	rotB := thetaB > 0.0
	curAxesB := box.axis
	cylBoundRad := 0.0
	if rotB {
		cylBoundRad = math.Sqrt(cR*cR + cHZ*cHZ)
	}

	t := 0.0
	hitFound := false
	var hitPen, hitNX, hitNY, hitNZ float64

	for range maxCAIter {
		if rotB {
			box.qPrev.Slerp(box.qRotation, t, om.qInterpB)
			om.axesB.Set(om.qInterpB.ToAxes())
			curAxesB = om.axesB
		}

		curCX, curCY, curCZ := cX+dCX*t, cY+dCY*t, cZ+dCZ*t
		curBX, curBY, curBZ := bx0+dBX*t, by0+dBY*t, bz0+dBZ*t
		hit, pen, gap, nx, ny, nz := CylinderManifoldEval(curCX, curCY, curCZ, cR, cHZ, curBX, curBY, curBZ, curAxesB, bhx, bhy, bhz)
		if hit {
			hitFound = true
			hitPen, hitNX, hitNY, hitNZ = pen, nx, ny, nz
			break
		}

		effRotBound := 0.0
		if rotB {
			curDX := baseDX + offX*t
			curDY := baseDY + offY*t
			curDZ := baseDZ + offZ*t
			maxFutureDist := math.Sqrt(curDX*curDX+curDY*curDY+curDZ*curDZ) + offLen*(1.0-t)
			effRotBound = min(radB, maxFutureDist+cylBoundRad) * thetaB
		}
		closeRate := max(0.0, offX*nx+offY*ny+offZ*nz) + effRotBound
		if gap <= ccdGapTol {
			if closeRate > 1e-9 && t < 1.0 {
				t = min(1.0, t+(gap+1e-4)/closeRate)
				if rotB {
					box.qPrev.Slerp(box.qRotation, t, om.qInterpB)
					om.axesB.Set(om.qInterpB.ToAxes())
					curAxesB = om.axesB
				}
				_, hitPen, _, hitNX, hitNY, hitNZ = CylinderManifoldEval(cX+dCX*t, cY+dCY*t, cZ+dCZ*t, cR, cHZ, bx0+dBX*t, by0+dBY*t, bz0+dBZ*t, curAxesB, bhx, bhy, bhz)
			} else {
				hitPen, hitNX, hitNY, hitNZ = max(1e-4, gap), nx, ny, nz
			}
			hitFound = true
			break
		}
		if closeRate <= 1e-9 {
			return 1.0, false
		}
		dtStep := gap / closeRate
		if dtStep < minProgressStep {
			dtStep = minProgressStep
		}
		t += dtStep
		if t > 1.0 {
			return 1.0, false
		}
	}

	if !hitFound {
		return 1.0, false
	}

	remT := 1.0 - t
	linAdv := max(0.0, offX*hitNX+offY*hitNY+offZ*hitNZ) * remT
	angAdv := rotBound * remT * 0.5
	pen := max(1e-4, hitPen, linAdv+angAdv)

	om.hit = true
	om.gap = 0.0
	om.normalX, om.normalY, om.normalZ = hitNX, hitNY, hitNZ
	curCX, curCY, curCZ := cX+dCX*t, cY+dCY*t, cZ+dCZ*t
	curBX, curBY, curBZ := bx0+dBX*t, by0+dBY*t, bz0+dBZ*t
	om.populateCylinderOBBContact(curCX, curCY, curCZ, cR, cHZ, curBX, curBY, curBZ, curAxesB, bhx, bhy, bhz, hitNX, hitNY, hitNZ, pen)
	om.points.Shift(0.5*remT*(dCX+dBX), 0.5*remT*(dCY+dBY), 0.5*remT*(dCZ+dBZ))
	return t, true
}
