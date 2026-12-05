package aabb

import (
	"math"
	"sync/atomic"
)

var globalBoxPoseEpoch atomic.Uint64

// GlobalBoxPoseEpoch returns a monotonic global counter incremented whenever any BoundingBox pose or size changes.
func GlobalBoxPoseEpoch() uint64 {
	return globalBoxPoseEpoch.Load()
}

const maxTiltSin = 0.30

var _maxTiltAngle = math.Asin(maxTiltSin) //, in radians

// BoundingBox represents a 3D oriented bounding box (OBB) and its enclosing axis-aligned bounding box (AABB).
type BoundingBox struct {
	aabb             *AABB
	sat              *Sat
	bottomLeft       Point
	center           Point
	size             Size
	axis             *Axes       // Local axes transformed into world space.
	qRotation        *Quaternion // Orientation quaternion.
	qPrev            *Quaternion // Previous-step orientation quaternion for angular CCD.
	qYaw             *Quaternion
	qTilt            *Quaternion
	qYawInverse      *Quaternion
	qYawRelative     *Quaternion
	halfExtents      Point // Oriented half-extents projected onto world axes.
	prevHalfExtents  Point // Pre-rotation world AABB half-extents for broadphase angular sweep.
	tiltLimitEnabled bool
	poseGen          uint64
}

// NewBoundingBox creates a bounding box with identity rotation.
func NewBoundingBox() *BoundingBox {
	r := &BoundingBox{
		aabb:             NewAABB(),
		qRotation:        NewQuaternionEmpty(),
		qPrev:            NewQuaternionEmpty(),
		qYaw:             NewQuaternionEmpty(),
		qTilt:            NewQuaternionEmpty(),
		qYawInverse:      NewQuaternionEmpty(),
		qYawRelative:     NewQuaternionEmpty(),
		axis:             NewAxis(0, 0, 0, 0, 0, 0, 0, 0, 0),
		sat:              NewSat(),
		tiltLimitEnabled: false,
		poseGen:          1,
	}
	r.qRotation.SetIdentity()
	r.qYaw.SetIdentity()
	r.qTilt.SetIdentity()
	r.rebuild()
	r.SnapshotRotation()
	return r
}

// Rebuild updates the reference position and dimensions,
// then recalculates the derived bounding-box data.
func (r *BoundingBox) Rebuild(blx, bly, blz, w, h, d float64) {
	r.bottomLeft.Set(blx, bly, blz)
	r.size.Set(w, h, d)
	r.rebuild()
	r.SnapshotRotation()
}

// RebuildCenter updates the bounding box centered at (cx, cy, cz) with dimensions w, h, d, then recalculates the derived bounding-box data.
func (r *BoundingBox) RebuildCenter(cx, cy, cz, w, h, d float64) {
	r.bottomLeft.Set(cx-w*0.5, cy-h*0.5, cz-d*0.5)
	r.size.Set(w, h, d)
	r.rebuild()
	r.SnapshotRotation()
}

// SetRotationQuaternion sets the orientation using a quaternion (x, y, z, w). The quaternion is normalized before being stored.
func (r *BoundingBox) SetRotationQuaternion(x, y, z, w float64) {
	r.qRotation.Set(x, y, z, w)
	r.qRotation.Normalize()
	r.syncYawTiltFromRotation()
	r.rebuild()
	r.SnapshotRotation()
}

// SetRotationAngleZ sets the orientation to a rotation around the world Z axis by angleRad radians.
func (r *BoundingBox) SetRotationAngleZ(angleRad float64) {
	r.qYaw.SetAxisAngle(0, 0, 1, angleRad)
	r.qTilt.SetIdentity()
	r.composeRotation()
	r.rebuild()
	r.SnapshotRotation()
}

// SetRotationEuler sets the orientation from roll (X), pitch (Y), and yaw (Z) angles in radians.
func (r *BoundingBox) SetRotationEuler(rollX, pitchY, yawZ float64) {
	r.qRotation.SetEulerZYX(rollX, pitchY, yawZ)
	r.qRotation.Normalize()
	r.syncYawTiltFromRotation()
	r.rebuild()
	r.SnapshotRotation()
}

// SnapshotRotation captures the current orientation and oriented half-extents as the start-of-step state for angular CCD.
func (r *BoundingBox) SnapshotRotation() {
	r.qPrev.CopyFrom(r.qRotation)
	r.prevHalfExtents = r.halfExtents
}

// SyncRotation recalculates the oriented axes and enclosing AABB after in-place quaternion updates.
func (r *BoundingBox) SyncRotation() {
	r.rebuild()
}

// GetRotationQuaternion returns the orientation in x, y, z, w order.
func (r *BoundingBox) GetRotationQuaternion() (float64, float64, float64, float64) {
	return r.qRotation.Get()
}

// GetQRotation returns a pointer to the internal orientation Quaternion.
func (r *BoundingBox) GetQRotation() *Quaternion {
	return r.qRotation
}

// GetQYaw returns the yaw rotation quaternion for the bounding box.
func (r *BoundingBox) GetQYaw() *Quaternion {
	return r.qYaw
}

// GetQTilt returns the tilt quaternion for the bounding box.
func (r *BoundingBox) GetQTilt() *Quaternion {
	return r.qTilt
}

// GetAxes returns the three orthonormal local axes (X, Y, Z) in world space.
func (r *BoundingBox) GetAxes() (float64, float64, float64, float64, float64, float64, float64, float64, float64) {
	return r.axis.Get()
}

// GetAxes0 returns the x, y, and z components of the first bounding box axis.
func (r *BoundingBox) GetAxes0() (float64, float64, float64) {
	return r.axis.Get0()
}

// GetAxes1 returns the x, y, and z components of the bounding box's second axis.
func (r *BoundingBox) GetAxes1() (float64, float64, float64) {
	return r.axis.Get1()
}

// GetAxes2 returns the three components of the bounding box's third axis.
func (r *BoundingBox) GetAxes2() (float64, float64, float64) {
	return r.axis.Get2()
}

// GetYaw returns the current horizontal yaw angle in radians derived from the local X axis in world space.
func (r *BoundingBox) GetYaw() float64 {
	_, _, qz, qw := r.qYaw.Get()
	return 2.0 * math.Atan2(qz, qw)
}

// GetOrientedHalfExtents returns the half-extents of the oriented bounding box projected onto world X, Y, Z axes.
func (r *BoundingBox) GetOrientedHalfExtents() (float64, float64, float64) {
	return r.halfExtents.Get()
}

// rotDotPrev returns the clamped absolute dot product of the previous and current rotations.
func (r *BoundingBox) rotDotPrev() float64 {
	x0, y0, z0, w0 := r.qPrev.Get()
	x1, y1, z1, w1 := r.qRotation.Get()
	d := math.Abs(x0*x1 + y0*y1 + z0*z1 + w0*w1)
	if d > 1.0 {
		d = 1.0
	}
	return d
}

// GetAngularSweepBounds returns the rotation angle (radians) from qPrev to qRotation and the bounding sphere radius.
func (r *BoundingBox) GetAngularSweepBounds() (float64, float64) {
	hx, hy, hz := r.size.GetCenter()
	radius := math.Sqrt(hx*hx + hy*hy + hz*hz)
	cosHalf := r.rotDotPrev()
	if cosHalf >= 1.0-1e-12 {
		return 0.0, radius
	}
	return 2.0 * math.Acos(cosHalf), radius
}

// GetAngularSweepArc returns the maximum corner arc distance R*theta traveled during this step's rotation.
func (r *BoundingBox) GetAngularSweepArc() float64 {
	theta, radius := r.GetAngularSweepBounds()
	return radius * theta
}

// GetSweptHalfExtents returns conservative world AABB half-extents enclosing the box rotation from qPrev to qRotation.
func (r *BoundingBox) GetSweptHalfExtents() (float64, float64, float64) {
	ex, ey, ez := r.halfExtents.Get()
	cosHalf := r.rotDotPrev()
	if cosHalf >= 1.0-1e-9 {
		return ex, ey, ez
	}
	pex, pey, pez := r.prevHalfExtents.Get()
	hx, hy, hz := r.size.GetCenter()
	radius := math.Sqrt(hx*hx + hy*hy + hz*hz)
	rotPad := radius * (1.0 - cosHalf)
	return math.Min(radius, math.Max(pex, ex)+rotPad), math.Min(radius, math.Max(pey, ey)+rotPad), math.Min(radius, math.Max(pez, ez)+rotPad)
}

// ProjectExtent returns the half-extent of the OBB projected onto unit normal (nx, ny, nz).
func (r *BoundingBox) ProjectExtent(nx, ny, nz float64) float64 {
	hx, hy, hz := r.size.GetCenter()
	return r.axis.ProjectNormal(nx, ny, nz, hx, hy, hz)
}

// rebuild recalculates the center, local axes and enclosing AABB.
// The box rotates around its geometric center.
func (r *BoundingBox) rebuild() {
	r.BumpPoseGen()
	hx, hy, hz := r.size.GetCenter()

	cx := r.bottomLeft.GetX() + hx
	cy := r.bottomLeft.GetY() + hy
	cz := r.bottomLeft.GetZ() + hz

	r.center.MoveTo(cx, cy, cz)

	r.axis.Set(r.qRotation.ToAxes())

	ex, ey, ez := r.axis.Project(hx, hy, hz)
	r.halfExtents.Set(ex, ey, ez)

	r.aabb.Rebuild(cx-ex, cy-ey, cz-ez, cx+ex, cy+ey, cz+ez)
}

// rebuildTranslation updates center and enclosing AABB reusing cached oriented half-extents.
func (r *BoundingBox) rebuildTranslation() {
	r.BumpPoseGen()
	hx, hy, hz := r.size.GetCenter()

	cx := r.bottomLeft.GetX() + hx
	cy := r.bottomLeft.GetY() + hy
	cz := r.bottomLeft.GetZ() + hz

	r.center.MoveTo(cx, cy, cz)

	ex, ey, ez := r.halfExtents.Get()
	r.aabb.Rebuild(cx-ex, cy-ey, cz-ez, cx+ex, cy+ey, cz+ez)
}

// GetPoseGen returns the monotonic pose generation incremented whenever this box moves, rotates, or resizes.
func (r *BoundingBox) GetPoseGen() uint64 {
	return r.poseGen
}

// BumpPoseGen advances this bounding box's pose generation and the global pose epoch.
func (r *BoundingBox) BumpPoseGen() {
	r.poseGen++
	globalBoxPoseEpoch.Add(1)
}

// GetAABB returns the enclosing axis-aligned bounding box.
func (r *BoundingBox) GetAABB() *AABB {
	return r.aabb
}

// GetWidth returns the width of the bounding box.
func (r *BoundingBox) GetWidth() float64 {
	return r.size.GetWidth()
}

// GetHeight returns the height of the bounding box.
func (r *BoundingBox) GetHeight() float64 {
	return r.size.GetHeight()
}

// GetDepth returns the depth of the bounding box.
func (r *BoundingBox) GetDepth() float64 {
	return r.size.GetDepth()
}

// GetSize returns the width, height and depth.
func (r *BoundingBox) GetSize() (float64, float64, float64) {
	return r.size.Get()
}

// GetSizeCenter returns the center of the dimensions.
func (r *BoundingBox) GetSizeCenter() (float64, float64, float64) {
	return r.size.GetCenter()
}

// GetZ returns the reference position's Z coordinate.
func (r *BoundingBox) GetZ() float64 {
	return r.bottomLeft.GetZ()
}

// GetBottomLeft returns the reference position.
func (r *BoundingBox) GetBottomLeft() (float64, float64, float64) {
	return r.bottomLeft.Get()
}

// GetCenter returns the geometric center.
func (r *BoundingBox) GetCenter() (float64, float64, float64) {
	return r.center.Get()
}

// SetTiltLimitEnabled sets whether tilt limit constraints are enabled for the bounding box.
func (r *BoundingBox) SetTiltLimitEnabled(enabled bool) {
	r.tiltLimitEnabled = enabled
}

// composeRotation rebuilds the complete orientation from the independent yaw and tilt states.
func (r *BoundingBox) composeRotation() {
	r.qYaw.Multiplies(r.qTilt, r.qRotation)
	r.qRotation.Normalize()
}

// setSwingFromDirection builds a pure tilt quaternion that rotates local Z onto dir.
// Any twist around local Z is intentionally discarded.
func (r *BoundingBox) setSwingFromDirection(dx, dy, dz float64) float64 {
	lenSq := dx*dx + dy*dy + dz*dz
	if lenSq < 1e-24 {
		r.qTilt.SetIdentity()
		return 0
	}
	invLen := 1.0 / math.Sqrt(lenSq)
	dx, dy, dz = dx*invLen, dy*invLen, dz*invLen
	if dz > 1.0 {
		dz = 1.0
	} else if dz < -1.0 {
		dz = -1.0
	}
	angle := math.Acos(dz)
	if r.tiltLimitEnabled && angle > _maxTiltAngle {
		angle = _maxTiltAngle
	}
	axisX, axisY := -dy, dx // (0,0,1) x dir
	if axisX*axisX+axisY*axisY < 1e-24 || angle < 1e-12 {
		if dz < 0 {
			r.qTilt.SetAxisAngle(1, 0, 0, angle)
		} else {
			r.qTilt.SetIdentity()
		}
		return angle
	}
	r.qTilt.SetAxisAngle(axisX, axisY, 0, angle)
	return angle
}

// syncYawTiltFromRotation decomposes an externally supplied orientation
// into world-Z yaw and a pure swing (tilt).
func (r *BoundingBox) syncYawTiltFromRotation() {
	dx, dy, dz := r.extractSwingDirection()
	r.setSwingFromDirection(dx, dy, dz)
	r.composeRotation()
}

// Rotate integrates world-space angular velocity over dt, updates the orientation, and reports tilt-limit reset.
func (r *BoundingBox) Rotate(wx, wy, wz, dt float64) bool {
	if dt == 0 {
		return false
	}

	// Integrate the complete angular velocity in world space.
	r.qRotation.IntegrateAngular(wx, wy, wz, dt)

	if !r.tiltLimitEnabled {
		r.SyncRotation()
		return false
	}

	// Extract the yaw and pure swing from the complete orientation.
	dx, dy, dz := r.extractSwingDirection()

	// Angular velocity expressed in the yaw-local frame.
	lwx, lwy, _ := r.qYawInverse.Rotate(wx, wy, 0)

	angle := math.Acos(math.Max(-1, math.Min(1, dz)))

	// Detect outward angular motion beyond the tilt limit.
	reset := angle > _maxTiltAngle && (lwx*(-dy)+lwy*dx) > 0

	// Rebuild tilt, applying the limit only when enabled.
	r.setSwingFromDirection(dx, dy, dz)

	// Recompose the final orientation.
	r.composeRotation()

	r.SyncRotation()

	return reset
}

// GetSupportPoint returns the exact support point of the OBB in direction (dirX, dirY, dirZ).
// For directions strictly orthogonal to a box axis, that axis contributes zero (face/edge center).
func (r *BoundingBox) GetSupportPoint(dirX, dirY, dirZ float64) (float64, float64, float64) {
	cx, cy, cz := r.GetCenter()
	hw, hh, hd := r.size.GetCenter()
	return r.axis.ComputeSupportPoint(cx, cy, cz, dirX, dirY, dirZ, hw, hh, hd)
}

// GetStabilizedContactPoint returns a contact-stabilized extreme point of the OBB in direction (dirX, dirY, dirZ),
// suppressing near-flat corner jitter for single-point contact generation.
func (r *BoundingBox) GetStabilizedContactPoint(dirX, dirY, dirZ float64) (float64, float64, float64) {
	cx, cy, cz := r.GetCenter()
	hw, hh, hd := r.size.GetCenter()
	return r.axis.ComputeStabilizedContactPoint(cx, cy, cz, dirX, dirY, dirZ, hw, hh, hd)
}

// IsFaceAligned returns whether any of the 6 box faces is aligned horizontally with world Z.
func (r *BoundingBox) IsFaceAligned() bool {
	maxZ := math.Max(math.Abs(r.axis.data[0][2]), math.Max(math.Abs(r.axis.data[1][2]), math.Abs(r.axis.data[2][2])))
	return maxZ > 0.99985
}

// SetSize updates the dimensions and derived data.
func (r *BoundingBox) SetSize(w, h, d float64) {
	r.size.Set(w, h, d)
	r.rebuild()
}

// SetSizeCentered updates the dimensions while preserving the geometric center and derived data.
func (r *BoundingBox) SetSizeCentered(w, h, d float64) {
	cx, cy, cz := r.center.Get()
	r.size.Set(w, h, d)
	r.bottomLeft.Set(cx-w*0.5, cy-h*0.5, cz-d*0.5)
	r.rebuild()
}

// AddSize increases the dimensions and updates derived data.
func (r *BoundingBox) AddSize(w, h, d float64) {
	r.size.Add(w, h, d)
	r.rebuild()
}

// AddTo translates the reference position.
func (r *BoundingBox) AddTo(x, y, z float64) {
	if x == 0.0 && y == 0.0 && z == 0.0 {
		return
	}
	r.bottomLeft.AddTo(x, y, z)
	r.rebuildTranslation()
}

// MoveTo changes the reference position.
func (r *BoundingBox) MoveTo(x, y, z float64) {
	r.bottomLeft.Set(x, y, z)
	r.rebuildTranslation()
}

// MoveCenterTo moves the bounding box so that its geometric center sits at (cx, cy, cz).
func (r *BoundingBox) MoveCenterTo(cx, cy, cz float64) {
	w, h, d := r.size.Get()
	r.bottomLeft.Set(cx-w*0.5, cy-h*0.5, cz-d*0.5)
	r.rebuildTranslation()
}

// MoveToZ changes the reference position's Z coordinate.
func (r *BoundingBox) MoveToZ(z float64) {
	r.bottomLeft.SetZ(z)
	r.rebuildTranslation()
}

// Distance returns the distance between the geometric centers.
func (r *BoundingBox) Distance(target *BoundingBox) float64 {
	tx, ty, tz := target.center.Get()
	px, py, pz := r.center.Get()
	dx := tx - px
	dy := ty - py
	dz := tz - pz
	d := dx*dx + dy*dy + dz*dz
	if d < 0.0001 {
		return 0.01
	}
	return math.Sqrt(d)
}

// extractSwingDirection extracts the world-Z yaw from qRotation and returns the local-Z direction in the resulting yaw frame.
func (r *BoundingBox) extractSwingDirection() (float64, float64, float64) {
	qx, qy, qz, qw := r.qRotation.Get()

	twistLength := math.Hypot(qz, qw)
	if twistLength < 1e-12 {
		if xyLen := math.Hypot(qx, qy); xyLen >= 1e-12 {
			r.qYaw.Set(0, 0, qy/xyLen, qx/xyLen)
		} else {
			r.qYaw.SetIdentity()
		}
	} else {
		r.qYaw.Set(0, 0, qz/twistLength, qw/twistLength)
	}

	r.qYawInverse.Conjugate(r.qYaw)
	r.qYawInverse.Multiplies(r.qRotation, r.qYawRelative)

	return r.qYawRelative.Rotate(0, 0, 1)
}

// Intersect tests this OBB against an axis-aligned box defined by
// its reference position and dimensions.
func (r *BoundingBox) Intersect(x, y, z, w, h, d float64) bool {
	cx, cy, cz := r.center.Get()
	dx := (x + (w * 0.5)) - cx
	dy := (y + (h * 0.5)) - cy
	dz := (z + (d * 0.5)) - cz
	scx, scy, scz := r.size.GetCenter()
	ocx, ocy, ocz := w*0.5, h*0.5, d*0.5
	r.sat.Compute(dx, dy, dz, r.axis, scx, scy, scz, r.axis.GetIdentity(), ocx, ocy, ocz)
	return r.sat.hit
}

// IntersectBB tests this OBB against another OBB.
func (r *BoundingBox) IntersectBB(other *BoundingBox) bool {
	return r.IntersectBBAtOffset(other, 0, 0, 0)
}

// IntersectBBAtOffset tests this OBB against another OBB shifted by relative offset (offX, offY, offZ).
func (r *BoundingBox) IntersectBBAtOffset(other *BoundingBox, offX, offY, offZ float64) bool {
	hit, _, _ := r.OverlapBBAtOffset(other, offX, offY, offZ)
	return hit
}

// OverlapBBAtOffset tests this OBB against another OBB shifted by relative offset (offX, offY, offZ)
// and returns whether they overlap along with the minimum SAT penetration depth (when overlapping)
// or maximum SAT separation gap (when separated).
func (r *BoundingBox) OverlapBBAtOffset(other *BoundingBox, offX, offY, offZ float64) (bool, float64, float64) {
	tx, ty, tz := other.center.Get()
	px, py, pz := r.center.Get()
	dx := tx - px + offX
	dy := ty - py + offY
	dz := tz - pz + offZ
	scx, scy, scz := r.size.GetCenter()
	ocx, ocy, ocz := other.size.GetCenter()
	r.sat.Compute(dx, dy, dz, r.axis, scx, scy, scz, other.axis, ocx, ocy, ocz)
	return r.sat.hit, r.sat.minPen, r.sat.maxGap
}

// OverlapSATAtOffset tests all 15 SAT axes (faces and edge-edge cross axes) against other at (offX, offY, offZ)
// and returns (hit, contactAxis, contactPen, maxGap, nx, ny, nz).
func (r *BoundingBox) OverlapSATAtOffset(other *BoundingBox, offX, offY, offZ float64) (bool, int, float64, float64, float64, float64, float64) {
	tx, ty, tz := other.center.Get()
	px, py, pz := r.center.Get()
	scx, scy, scz := r.size.GetCenter()
	ocx, ocy, ocz := other.size.GetCenter()
	r.sat.Compute(tx-px+offX, ty-py+offY, tz-pz+offZ, r.axis, scx, scy, scz, other.axis, ocx, ocy, ocz)
	return r.sat.GetContact()
}
