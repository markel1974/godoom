package aabb

import "math"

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

// ComputeCylinderSweptAtOffset computes swept cylinder-cylinder contact at offset motion and returns time of impact.
func (om *OBBManifold) ComputeCylinderSweptAtOffset(cAX, cAY, cAZ, dAX, dAY, dAZ, rA, hzA float64, cBX, cBY, cBZ, dBX, dBY, dBZ, rB, hzB float64) float64 {
	rel0X, rel0Y, rel0Z := cAX-cBX, cAY-cBY, cAZ-cBZ
	relVX, relVY, relVZ := dAX-dBX, dAY-dBY, dAZ-dBZ
	rel1X, rel1Y, rel1Z := rel0X+relVX, rel0Y+relVY, rel0Z+relVZ
	sumR, sumZ := rA+rB, hzA+hzB

	hit1, pen1, gap1, nx1, ny1, nz1 := evalCylinderCylinder(rel1X, rel1Y, rel1Z, sumR, sumZ)
	totalSweep := math.Sqrt(relVX*relVX + relVY*relVY + relVZ*relVZ)
	if totalSweep > 1e-4 {
		minDim := 2.0 * min(rA, hzA, rB, hzB)
		needCCD := !hit1
		if hit1 && totalSweep > minDim*0.5 {
			needCCD = true
			if -(relVX*nx1 + relVY*ny1 + relVZ*nz1) >= -1e-4 {
				hit0, _, _, _, _, _ := evalCylinderCylinder(rel0X, rel0Y, rel0Z, sumR, sumZ)
				if hit0 {
					needCCD = false
				}
			}
		}
		if needCCD {
			if t, ok, fromZCap := sweepCylinderInterval(rel0X, rel0Y, rel0Z, relVX, relVY, relVZ, sumR, sumZ); ok {
				relTX, relTY, relTZ := rel0X+relVX*t, rel0Y+relVY*t, rel0Z+relVZ*t
				nxT, nyT, nzT := sweptCylinderNormal(relTX, relTY, relTZ, relVX, relVY, relVZ, fromZCap)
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

	hit1, pen1, gap1, nx1, ny1, nz1 := evalCylinderOBB(c1X, c1Y, c1Z, cR, cHZ, b1X, b1Y, b1Z, box.axis, bhx, bhy, bhz)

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
				if hit0, _, _, _, _, _ := evalCylinderOBB(cX, cY, cZ, cR, cHZ, bx0, by0, bz0, axesB, bhx, bhy, bhz); hit0 {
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

// evalCylinderCylinder evaluates overlap or separation between two aligned cylinders using relative offset.
// It returns whether they intersect, the penetration or gap distance, and the separating/contact normal.
func evalCylinderCylinder(rx, ry, rz, sumR, sumZ float64) (hit bool, pen, gap, nx, ny, nz float64) {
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
		hit, pen, gap, nx, ny, nz := evalCylinderOBB(curCX, curCY, curCZ, cR, cHZ, curBX, curBY, curBZ, curAxesB, bhx, bhy, bhz)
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
				_, hitPen, _, hitNX, hitNY, hitNZ = evalCylinderOBB(cX+dCX*t, cY+dCY*t, cZ+dCZ*t, cR, cHZ, bx0+dBX*t, by0+dBY*t, bz0+dBZ*t, curAxesB, bhx, bhy, bhz)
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
	qBx, qBy, qBz := closestPointOnOBBWorld(cx, cy, pzMid, bx, by, bz, bAxes, bhx, bhy, bhz)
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
	candCount := 0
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
		candCount = om.candidates.RemoveDuplicate(candCount, cornerPen, px, py, midZ)
	}

	om.candidates.FinalizeInto(om.points, candCount, fx, fy, fz, pen)
}

// evalCylinderOBB tests a vertical cylinder against an oriented box and returns SAT contact or separation data.
// It reports penetration depth and normal on overlap, or positive gap and separating normal otherwise.
func evalCylinderOBB(cx, cy, cz, cR, cHZ, bx, by, bz float64, bAxes *Axes, bhx, bhy, bhz float64) (hit bool, pen, gap, nx, ny, nz float64) {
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

	sBest, qx, qy, qz := closestOBBVerticalSegment(cx, cy, cz, cHZ, bx, by, bz, bAxes, bhx, bhy, bhz)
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
		curQX, curQY, curQZ = closestPointOnOBBWorld(px, py, pz, bx, by, bz, bAxes, bhx, bhy, bhz)
		st.TestAxis(px-curQX, py-curQY, pz-curQZ)
	}

	if st.separated {
		return false, 0.0, max(0.0, st.maxGap), st.gx, st.gy, st.gz
	}
	return true, st.minPen, 0.0, st.nx, st.ny, st.nz
}

// closestPointOnOBBWorld returns the closest world-space point on an oriented bounding box to the given point.
// It clamps the point's projection onto each box axis to the corresponding half-extent.
func closestPointOnOBBWorld(px, py, pz, bx, by, bz float64, bAxes *Axes, bhx, bhy, bhz float64) (float64, float64, float64) {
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

// evalOBBVertSegDistSq returns the squared distance from a segment point to an OBB in local coordinates.
// The segment point is evaluated as u+s*ez and clamped against half-extents h on each axis.
func evalOBBVertSegDistSq(u, ez, h [3]float64, s float64) float64 {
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

// closestOBBVerticalSegment finds the closest point pair between a vertical segment and an oriented box.
// It returns the segment offset and the closest point on the box in world coordinates.
func closestOBBVerticalSegment(cx, cy, cz, cHZ, bx, by, bz float64, bAxes *Axes, bhx, bhy, bhz float64) (float64, float64, float64, float64) {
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
	bestSq := evalOBBVertSegDistSq(u, ez, h, sBest)
	if dEnd := evalOBBVertSegDistSq(u, ez, h, cHZ); dEnd < bestSq {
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
		if d := evalOBBVertSegDistSq(u, ez, h, sCand); d < bestSq {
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

// sweepCylinderInterval finds the first normalized time two swept vertical cylinders overlap.
// It returns whether an interval exists and whether entry is governed by the Z cap constraint.
func sweepCylinderInterval(rel0X, rel0Y, rel0Z, relVX, relVY, relVZ, sumR, sumZ float64) (tEnter float64, ok bool, fromZCap bool) {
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

// sweptCylinderNormal returns the contact normal for a swept cylinder hit at the given relative position and velocity.
// It selects an axial cap normal when fromZCap is true, otherwise a radial normal with velocity fallback.
func sweptCylinderNormal(rx, ry, rz, vx, vy, vz float64, fromZCap bool) (float64, float64, float64) {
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
