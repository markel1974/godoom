package aabb

import "math"

// MaxManifoldPoints is the maximum number of contact points retained in a collision manifold.
const MaxManifoldPoints = 4
const MaxCandidatePoints = 8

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
