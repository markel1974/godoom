package vertices_multi_element_3d

import (
	"fmt"
	"math"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/ithing"
	"github.com/markel1974/godoom/mr_tech/model/materials"
	"github.com/markel1974/godoom/mr_tech/model/vertices"
	"github.com/markel1974/godoom/mr_tech/model/vertices/vertices_element_3d"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/articulated_dynamics"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

// MultiElement3D represents a 3D vertex-based physical entity with articulated parts, collision solving, and bounds tracking.
type MultiElement3D struct {
	id            string
	mass          float64
	owner         ithing.IThing
	solver        *collisions.Solver
	ent           *rigid_body.Entity
	actions       *Actions
	currentAction int
	links         *articulated_dynamics.Links
	elements      *Elements
	joints        *articulated_dynamics.Joints
	partViews     []*Part
	partThings    []ithing.IThing
	partCurOrig   [][3]float64
	partCurRot    []*articulated_dynamics.TagAxis
	partScratchQ  *aabb.Quaternion
	partLerpQA    *aabb.Quaternion
	partLerpQB    *aabb.Quaternion
	partLerpQC    *aabb.Quaternion
	partLerpAxis  *articulated_dynamics.TagAxis
	minX          float64
	minY          float64
	minZ          float64
	maxX          float64
	maxY          float64
	maxZ          float64
	compiled      bool
	compiledTick  uint64
	compiledQX    float64
	compiledQY    float64
	compiledQZ    float64
	compiledQW    float64
	compiledCX    float64
	compiledCY    float64
	compiledCZ    float64
}

// NewMultiElement3D creates and initializes a 3D vertices model from the provided thing configuration and materials.
// It sets up elements, links, joints, actions, part views, compiled bounds, and base offset.
func NewMultiElement3D(cfg *config.Thing, materials *materials.Materials, templates *vertices_element_3d.Templates) *MultiElement3D {
	v := &MultiElement3D{
		id:            cfg.Id,
		mass:          cfg.Mass,
		links:         articulated_dynamics.NewLinks(),
		joints:        articulated_dynamics.NewJoints(),
		elements:      NewElements(cfg, materials, templates),
		actions:       NewActions(),
		currentAction: -1,
		partScratchQ:  aabb.NewQuaternionIdentity(),
		partLerpQA:    aabb.NewQuaternionIdentity(),
		partLerpQB:    aabb.NewQuaternionIdentity(),
		partLerpQC:    aabb.NewQuaternionIdentity(),
		partLerpAxis:  articulated_dynamics.NewTagAxisIdentity(),
	}
	configLinks, cErr := v.createConfigLinks(cfg.MultiElement3D)
	if cErr != nil {
		panic(cErr)
	}
	if err := v.links.Setup(configLinks); err != nil {
		panic(err)
	}
	configJoints, cErr := v.createConfigJoints(cfg.MultiElement3D, v.elements)
	if cErr != nil {
		panic(cErr)
	}
	if err := v.joints.Setup(configJoints, v.links); err != nil {
		panic(err)
	}
	if err := v.actions.Setup(cfg.MultiElement3D, v.elements); err != nil {
		panic(err)
	}

	numParts := v.elements.Len()
	v.partViews = make([]*Part, numParts)
	v.partCurOrig = make([][3]float64, numParts)
	v.partCurRot = make([]*articulated_dynamics.TagAxis, numParts)
	for i := range numParts {
		v.partViews[i] = NewPart(v, v.elements.GetEntry(i), i, 0)
		v.partCurRot[i] = articulated_dynamics.NewTagAxisIdentity()
	}

	v.partThings = make([]ithing.IThing, numParts)

	v.ent = v.elements.GetSolver().GetEntity()
	if cfg.Actions != nil {
		if idle := cfg.Actions.Content[config.EnemyStateIdle]; idle != nil && len(idle.Indices) > 0 {
			v.SetAction(idle.Indices[0])
		}
	}
	v.Compile(0)
	if v.minZ <= v.maxZ {
		baseX := -(v.minX + v.maxX) * 0.5
		baseY := -(v.minY + v.maxY) * 0.5
		baseZ := -(v.minZ + v.maxZ) * 0.5
		if math.Abs(baseX) > 1e-6 || math.Abs(baseY) > 1e-6 || math.Abs(baseZ) > 1e-6 {
			v.joints.SetBaseOffset(baseX, baseY, baseZ)
			v.compiled = false
			v.Compile(0)
		}
	}

	v.elements.UpdateEntityBounds(v.minX, v.minY, v.minZ, v.maxX, v.maxY, v.maxZ)
	return v
}

// Setup initializes the vertices for thing, caches solver state, and assigns the entity collision group.
func (v *MultiElement3D) Setup(thing ithing.IThing) error {
	v.owner = thing
	if err := v.elements.Setup(v.owner); err != nil {
		return err
	}
	v.solver = v.elements.GetSolver()
	v.ent = v.solver.GetEntity()
	v.solver.SetCollisionGroup(v.ent.GetId())

	groupID := v.ent.GetId()
	for _, pv := range v.partViews {
		pv.groupID = groupID
	}
	return nil
}

func (v *MultiElement3D) GetRigidFaces() *volumes.Faces {
	return nil
}

// IsMultiPart reports whether the 3D element is composed of multiple parts.
func (v *MultiElement3D) PartIsMulti() bool {
	return true
}

// PartPrepare assigns the owner's collision group to all part views before part things are spawned.
func (v *MultiElement3D) PartPrepare() {

}

// PartFinalize invalidates the compiled state and recompiles the multi-element with the current tick.
func (v *MultiElement3D) PartFinalize() {
	v.compiled = false
	v.Compile(v.compiledTick)
}

// PartSetup registers part lifecycle callbacks, spawns part things
func (v *MultiElement3D) PartSetup(idx int, thing ithing.IThing) {
	pv := v.partViews[idx]
	pv.groupID = v.ent.GetId()
	pv.solver.SetCollisionGroup(pv.groupID)
	v.partThings[idx] = thing
}

// PartLen returns the number of parts in the multi-element 3D value.
func (v *MultiElement3D) PartLen() int {
	return len(v.partThings)
}

// PartVerticesAt returns the vertices for the part at the specified index.
func (v *MultiElement3D) PartVerticesAt(idx int) ithing.IVertices {
	return v.partViews[idx]
}

// PartAt returns the part thing at the specified index.
func (v *MultiElement3D) PartAt(idx int) ithing.IThing {
	return v.partThings[idx]
}

// PartBind binds this 3D multi-element to a joint constraint, optionally allowing detachment at a break threshold.
func (v *MultiElement3D) PartBind(jc *collisions.JointConstraint, canDetach bool, breakThreshold float64) {
}

// PartRelease releases resources associated with the multi-element 3D part.
func (v *MultiElement3D) PartRelease() {
}

// GetSolver returns the collision solver associated with the MultiElement3D instance.
func (v *MultiElement3D) GetSolver() *collisions.Solver {
	return v.solver
}

// HasParent reports whether the MultiElement3D has a parent element.
func (v *MultiElement3D) PartHasParent() bool {
	return false
}

// PartRoot returns the owning thing associated with the MultiElement3D, if any.
func (v *MultiElement3D) PartRoot() ithing.IThing {
	return v.owner
}

// IsPhysicsFree reports whether the MultiElement3D is exempt from physics simulation.
func (v *MultiElement3D) IsPhysicsFree() bool {
	return false
}

// QueryOverlaps finds element objects overlapping object and calls callback for each until it returns false.
func (v *MultiElement3D) QueryOverlaps(object aabb.IObject, callback func(object aabb.IObject) bool) {
	v.elements.QueryOverlaps(object, callback)
}

// GetAABB returns the entity's axis-aligned bounding box.
func (v *MultiElement3D) GetAABB() *aabb.AABB {
	return v.ent.GetAABB()
}

// HandlePartImpact applies an impact to a part, records the hit, adds knockback, and may detach stressed joints.
func (v *MultiElement3D) HandlePartImpact(partIdx int, force, dirX, dirY, dirZ float64) {
	if force <= 1e-6 {
		return
	}
	dLen := math.Sqrt(dirX*dirX + dirY*dirY + dirZ*dirZ)
	if dLen > 1e-6 {
		dirX /= dLen
		dirY /= dLen
		dirZ /= dLen
	} else {
		dirX, dirY, dirZ = 1.0, 0.0, 0.0
	}

	numParts := len(v.partViews)
	if partIdx < 0 || partIdx >= numParts {
		v.joints.RecordLastHit(dirX, dirY, dirZ, force, -1)
		return
	}

	v.joints.RecordLastHit(dirX, dirY, dirZ, force, partIdx)
	if v.joints.IsRagdoll() || v.partViews[partIdx].IsPhysicsFree() {
		return
	}

	pSolver := v.partViews[partIdx].GetSolver()
	// Deliver physical knockback at the impacted segment's world position while attached to the living owner.
	px, py, pz := pSolver.GetEntity().GetCenter()
	v.ent.AddForceAtPoint(dirX*force, dirY*force, dirZ*force, px, py, pz)

	if numParts <= 1 || !v.joints.CanDetachMore() {
		return
	}

	normImpulse := math.Min(force/500000.0, 1.6)
	if normImpulse < 0.45 {
		normImpulse = 0.45
	}

	curr := partIdx
	attenuation := 1.0
	for depth := 0; depth < 3 && curr > 0 && curr < numParts; depth++ {
		if v.joints.IsDetached(curr) || v.partViews[curr].IsPhysicsFree() {
			break
		}
		j := v.joints.GetJoint(curr)
		if j.CanDetach() {
			stress := 0.75 * normImpulse * attenuation
			if j.AccumulateStress(stress) {
				v.releaseSubtree(curr, dirX, dirY, dirZ, force)
				break
			}
		}
		curr = v.links.GetParent(curr)
		attenuation *= 0.60
	}
}

// releaseSubtree detaches partIdx and eligible descendants, releases their physics, and recreates joints within the group.
func (v *MultiElement3D) releaseSubtree(partIdx int, dirX, dirY, dirZ, fMag float64) {
	v.compiled = false
	v.Compile(v.compiledTick)

	numParts := len(v.partViews)
	inSubtree := make([]bool, numParts)
	eoLen := v.links.ExecutionOrderLen()
	for eoIdx := range eoLen {
		i := v.links.ExecutionOrderAt(eoIdx)
		if i == partIdx {
			inSubtree[i] = !v.partViews[i].IsPhysicsFree()
		} else if pIdx := v.links.GetParent(i); pIdx >= 0 && inSubtree[pIdx] && !v.joints.IsDetached(i) && !v.partViews[i].IsPhysicsFree() {
			inSubtree[i] = true
		}
	}

	pvx, pvy, pvz := v.ent.GetVelocity()
	j := v.joints.GetJoint(partIdx)
	sideSign := 1.0
	if partIdx&1 == 1 {
		sideSign = -1.0
	}
	v.joints.DetachPart(partIdx, dirX, dirY, dirZ, fMag, pvx, pvy, pvz)
	vx, vy, vz, wx, wy, wz := j.Detach(dirX, dirY, dirZ, fMag, sideSign)
	vx += pvx
	vy += pvy
	vz += pvz

	subtreeCount := 0
	for i := range numParts {
		if inSubtree[i] {
			subtreeCount++
		}
	}
	var subGroupID uint64
	if subtreeCount > 1 && v.partThings[partIdx] != nil {
		subGroupID = v.partThings[partIdx].GetEntity().GetId()
	}

	for i := range numParts {
		if !inSubtree[i] {
			continue
		}
		v.partViews[i].ReleasePhysics(subGroupID, vx, vy, vz, wx, wy, wz)
		v.partThings[i].PartRelease()
	}

	if subtreeCount > 1 {
		for i := range numParts {
			if !inSubtree[i] || i == partIdx {
				continue
			}
			pIdx := v.links.GetParent(i)
			if pIdx < 0 || !inSubtree[pIdx] {
				continue
			}
			jc := v.buildJointConstraint(pIdx, i)
			jCfg := v.joints.GetJoint(i)
			v.partThings[i].PartBind(jc, jCfg.CanDetach(), jCfg.GetDetachThreshold())
		}
	}
}

// SetRagdollMode switches the articulated model into ragdoll physics.
// It releases attached parts, applies inherited and hit impulse motion, and creates ragdoll joint constraints.
func (v *MultiElement3D) SetRagdollMode() {
	if v.joints.IsRagdoll() {
		return
	}
	vertices.BumpStateEpoch()
	if v.ent != nil {
		v.ent.BumpPoseGen()
	}
	v.compiled = false
	v.Compile(v.compiledTick)

	numParts := len(v.partViews)
	if numParts == 0 {
		return
	}

	ent := v.ent
	pvx, pvy, pvz := ent.GetVelocity()
	hitDx, hitDy, hitDz, hitMag, hitPart := v.joints.LastHitImpulse()
	if hitDx*hitDx+hitDy*hitDy+hitDz*hitDz < 1e-6 {
		ax0, ay0, _ := ent.GetAxes0()
		hitDx, hitDy, hitDz = ax0, ay0, 0
	}

	// If the killing blow left a detachable extremity critically stressed, sever it before linking ragdoll joints.
	if v.joints.CanDetachMore() && hitPart > 0 && hitPart < numParts && !v.partViews[hitPart].IsPhysicsFree() {
		if hj := v.joints.GetJoint(hitPart); hj.IsCriticallyDamaged() {
			v.releaseSubtree(hitPart, hitDx, hitDy, hitDz, hitMag)
		}
	}

	v.joints.ActivateRagdoll(pvx, pvy, pvz)

	hitKick := 35.0
	fallSpin := 3.5
	if hitMag > 0 {
		scale := math.Min(hitMag/500000.0, 2.0)
		hitKick = math.Max(hitKick, scale*65.0)
		fallSpin = math.Max(fallSpin, scale*4.5)
	}
	groupID := ent.GetId()

	inRagdoll := make([]bool, numParts)
	for i := range numParts {
		if v.partViews[i].IsPhysicsFree() {
			continue
		}
		inRagdoll[i] = true
		vx, vy, vz := pvx, pvy, pvz
		var wx, wy, wz float64
		if i == 0 || i == hitPart {
			vx += hitDx * hitKick
			vy += hitDy * hitKick
			vz += hitDz*hitKick + 25.0
			wx = -hitDy * fallSpin
			wy = hitDx * fallSpin
		}
		v.partViews[i].ReleasePhysics(groupID, vx, vy, vz, wx, wy, wz)
		v.partThings[i].PartRelease()
	}

	for i := 1; i < numParts; i++ {
		if !inRagdoll[i] {
			continue
		}
		pIdx := v.links.GetParent(i)
		if pIdx < 0 || !inRagdoll[pIdx] {
			continue
		}
		jc := v.buildJointConstraint(pIdx, i)
		jCfg := v.joints.GetJoint(i)
		v.partThings[i].PartBind(jc, jCfg.CanDetach(), jCfg.GetDetachThreshold())
	}

	if v.solver != nil {
		v.solver.SetActive(false)
	}
}

// buildJointConstraint creates a ragdoll joint constraint between parent and child part solvers.
// It derives anchors from frame centers and vertex tags, then applies the joint rest rotation and limits.
func (v *MultiElement3D) buildJointConstraint(pIdx, i int) *collisions.JointConstraint {
	pEntry := v.elements.GetEntry(pIdx)
	cEntry := v.elements.GetEntry(i)
	mcP := pEntry.FrameCenterA()
	mcC := cEntry.FrameCenterA()

	var ax, ay, az float64
	restQ := aabb.NewQuaternionIdentity()
	parentVol := v.elements.volsA[pIdx]
	if parentVol == nil && pEntry.GetVolumesLen() > 0 {
		parentVol = pEntry.GetVolume(0)
	}
	tagIdx := v.links.GetTagIndex(i)
	if tagIdx >= 0 && parentVol != nil {
		if tagAxis := parentVol.GetVertexTag(tagIdx); tagAxis != nil {
			tx, ty, tz := tagAxis.GetOrigin()
			ax = tx - mcP.X
			ay = ty - mcP.Y
			az = tz - mcP.Z
			tagAxis.ToQuaternion(restQ)
		}
	}
	bx := -mcC.X
	by := -mcC.Y
	bz := -mcC.Z

	jCfg := v.joints.GetJoint(i)
	return collisions.NewJointConstraint(
		v.partViews[pIdx].GetSolver(), v.partViews[i].GetSolver(),
		ax, ay, az, bx, by, bz,
		restQ,
		jCfg.GetMaxAngleRagdoll(),
		jCfg.GetDamping(),
	)
}

// SetAction changes the active action and applies mapped actions to attached parts.
// SetAction may enter ragdoll mode if a mapped part action is clamped.
func (v *MultiElement3D) SetAction(idx int) {
	if idx < 0 || v.currentAction == idx || v.joints.IsRagdoll() {
		return
	}
	v.currentAction = idx
	v.compiled = false
	enteringRagdoll := false
	eoLen := v.links.ExecutionOrderLen()
	for eoIdx := range eoLen {
		i := v.links.ExecutionOrderAt(eoIdx)
		el := v.elements.GetEntry(i)
		if el == nil || v.partViews[i].IsPhysicsFree() {
			continue
		}
		if targetAction, ok := v.actions.Get(i, idx); ok {
			el.SetAction(targetAction)
			if el.IsActionClamped(targetAction) {
				enteringRagdoll = true
			}
		} else {
			fmt.Printf("[warning] Vertices3D: part %d has no mapping for action %d, falling back to action 0\n", i, idx)
			el.SetAction(0)
		}
	}
	if enteringRagdoll {
		v.SetRagdollMode()
	}
}

// PartSyncAttached updates non-free part entities to match the parent entity transform.
// It recompiles when the parent rotation changes and skips synchronization in ragdoll mode.
func (v *MultiElement3D) PartSyncAttached() {
	if v.joints.IsRagdoll() || v.ent == nil {
		return
	}
	cx, cy, cz := v.ent.GetCenter()
	qx, qy, qz, qw := v.ent.GetQRotation().Get()
	if qx != v.compiledQX || qy != v.compiledQY || qz != v.compiledQZ || qw != v.compiledQW {
		v.compiled = false
		v.Compile(v.compiledTick)
		for _, pv := range v.partViews {
			if !pv.IsPhysicsFree() {
				pv.GetSolver().GetCage().SetApplied()
			}
		}
		return
	}
	v.compiledCX, v.compiledCY, v.compiledCZ = cx, cy, cz
	if v.minX <= v.maxX {
		v.ent.GetAABB().Rebuild(cx+v.minX, cy+v.minY, cz+v.minZ, cx+v.maxX, cy+v.maxY, cz+v.maxZ)
	}
	numParts := len(v.partViews)
	for i := range numParts {
		pv := v.partViews[i]
		if pv.IsPhysicsFree() {
			continue
		}
		entry := v.elements.GetEntry(i)
		mcA := entry.FrameCenterA()
		curRot := v.partCurRot[i]
		rcAx, rcAy, rcAz := curRot.RotatePoint(mcA.X, mcA.Y, mcA.Z)
		curOrig := v.partCurOrig[i]

		pEnt := pv.GetSolver().GetEntity()
		pEnt.MoveCenterTo(cx+curOrig[0]+rcAx, cy+curOrig[1]+rcAy, cz+curOrig[2]+rcAz)
		pEnt.SetV(0, 0, 0)
		pEnt.StopAngular()
		pv.GetSolver().GetCage().SetApplied()
		pv.UpdateAABB()
	}
}

// Compile updates part transforms and bounds for the given tick unless ragdoll or cached state is current.
func (v *MultiElement3D) Compile(tick uint64) bool {
	if v.joints.IsRagdoll() {
		return false
	}
	ent := v.ent
	cx, cy, cz := ent.GetCenter()
	qx, qy, qz, qw := ent.GetQRotation().Get()

	if v.compiled && v.compiledTick == tick && qx == v.compiledQX && qy == v.compiledQY && qz == v.compiledQZ && qw == v.compiledQW {
		if cx != v.compiledCX || cy != v.compiledCY || cz != v.compiledCZ {
			v.PartSyncAttached()
		}
		if v.minX <= v.maxX {
			ent.GetAABB().Rebuild(cx+v.minX, cy+v.minY, cz+v.minZ, cx+v.maxX, cy+v.maxY, cz+v.maxZ)
		}
		return false
	}
	v.compiled = true
	v.compiledTick = tick
	v.compiledQX, v.compiledQY, v.compiledQZ, v.compiledQW = qx, qy, qz, qw
	v.compiledCX, v.compiledCY, v.compiledCZ = cx, cy, cz
	if v.minX <= v.maxX {
		v.ent.GetAABB().Rebuild(cx+v.minX, cy+v.minY, cz+v.minZ, cx+v.maxX, cy+v.maxY, cz+v.maxZ)
	}

	minX, minY, minZ := math.MaxFloat64, math.MaxFloat64, math.MaxFloat64
	maxX, maxY, maxZ := -math.MaxFloat64, -math.MaxFloat64, -math.MaxFloat64

	eoLen := v.links.ExecutionOrderLen()
	for eoIdx := range eoLen {
		i := v.links.ExecutionOrderAt(eoIdx)
		pv := v.partViews[i]
		if pv.IsPhysicsFree() {
			continue
		}

		v.elements.Bind(i, tick)

		pIdx := v.links.GetParent(i)
		if pIdx < 0 || pIdx == i {
			v.joints.Restore(i, ent.GetQRotation())
		} else {
			volA := v.elements.volsA[pIdx]
			volB := v.elements.volsB[pIdx]
			if volA == nil || volB == nil {
				v.joints.Restore(i, ent.GetQRotation())
			} else {
				tagIdx := v.links.GetTagIndex(i)
				if tagIdx < 0 {
					fmt.Printf("[warning] Vertices3D: missing tag %q on parent %d for part %d, inheriting parent origin and rotation without tag offset\n", v.links.GetTag(i), pIdx, i)
					v.joints.Reset(i, pIdx)
				} else {
					tagAxisA := volA.GetVertexTag(tagIdx)
					tagAxisB := volB.GetVertexTag(tagIdx)
					v.joints.CompileNormal(i, pIdx, tagAxisA, tagAxisB)
				}
			}
		}

		entry := v.elements.GetEntry(i)
		origAX, origAY, origAZ := v.joints.GetOriginsA(i)
		rotA := v.joints.GetRotationA(i)
		curRot := v.partCurRot[i]
		if pIdx < 0 || pIdx == i {
			v.partCurOrig[i][0], v.partCurOrig[i][1], v.partCurOrig[i][2] = origAX, origAY, origAZ
			curRot.Copy(rotA)
		} else {
			pOrig := v.partCurOrig[pIdx]
			pCurRot := v.partCurRot[pIdx]
			volA := v.elements.volsA[pIdx]
			volB := v.elements.volsB[pIdx]
			tagIdx := v.links.GetTagIndex(i)
			if volA != nil && tagIdx >= 0 {
				tagAxisA := volA.GetVertexTag(tagIdx)
				var tagAxisB *articulated_dynamics.TagAxis
				if volB != nil {
					tagAxisB = volB.GetVertexTag(tagIdx)
				}
				if tagAxisA != nil {
					parentLerp := v.elements.GetEntry(pIdx).GetLerpT()
					tx, ty, tz := tagAxisA.GetOrigin()
					if parentLerp > 0 && tagAxisB != nil {
						bx, by, bz := tagAxisB.GetOrigin()
						tx += parentLerp * (bx - tx)
						ty += parentLerp * (by - ty)
						tz += parentLerp * (bz - tz)
						tagAxisA.ToQuaternion(v.partLerpQA)
						tagAxisB.ToQuaternion(v.partLerpQB)
						v.partLerpQA.Slerp(v.partLerpQB, parentLerp, v.partLerpQC)
						v.partLerpAxis.SetFromQuaternion(v.partLerpQC)
						pCurRot.MultiplyMatrix(v.partLerpAxis, curRot)
					} else {
						pCurRot.MultiplyMatrix(tagAxisA, curRot)
					}
					rx, ry, rz := pCurRot.RotatePoint(tx, ty, tz)
					v.partCurOrig[i][0] = pOrig[0] + rx
					v.partCurOrig[i][1] = pOrig[1] + ry
					v.partCurOrig[i][2] = pOrig[2] + rz
				} else {
					v.partCurOrig[i] = pOrig
					curRot.Copy(pCurRot)
				}
			} else {
				v.partCurOrig[i] = pOrig
				curRot.Copy(pCurRot)
			}
		}

		mcA := entry.FrameCenterA()
		mcB := entry.FrameCenterB()
		rcAx, rcAy, rcAz := curRot.RotatePoint(mcA.X, mcA.Y, mcA.Z)
		rcBx, rcBy, rcBz := curRot.RotatePoint(mcB.X, mcB.Y, mcB.Z)
		dOffX := rcBx - rcAx
		dOffY := rcBy - rcAy
		dOffZ := rcBz - rcAz

		entry.CompileAttached(curRot, curRot, dOffX, dOffY, dOffZ)

		curOrig := v.partCurOrig[i]
		relX := curOrig[0] + rcAx
		relY := curOrig[1] + rcAy
		relZ := curOrig[2] + rcAz
		curRot.ToQuaternion(v.partScratchQ)
		pqx, pqy, pqz, pqw := v.partScratchQ.Get()
		pEnt := pv.GetSolver().GetEntity()
		pEnt.MoveCenterTo(cx+relX, cy+relY, cz+relZ)
		pEnt.SetRotationQuaternion(pqx, pqy, pqz, pqw)
		pEnt.SetV(0, 0, 0)
		pEnt.StopAngular()
		pv.UpdateAABB()
		entryMinX, entryMinY, entryMinZ, entryMaxX, entryMaxY, entryMaxZ := entry.GetMinMax()
		minX = min(minX, relX+entryMinX)
		minY = min(minY, relY+entryMinY)
		minZ = min(minZ, relZ+entryMinZ)
		maxX = max(maxX, relX+entryMaxX)
		maxY = max(maxY, relY+entryMaxY)
		maxZ = max(maxZ, relZ+entryMaxZ)
	}

	if minX <= maxX {
		v.minX, v.minY, v.minZ = minX, minY, minZ
		v.maxX, v.maxY, v.maxZ = maxX, maxY, maxZ
		newW, newH, newD := maxX-minX, maxY-minY, maxZ-minZ
		oldW, oldH, oldD := ent.GetSize()
		if oldW > 0 && oldH > 0 && oldD > 0 && (math.Abs(newW-oldW) > 0.5 || math.Abs(newH-oldH) > 0.5 || math.Abs(newD-oldD) > 0.5) {
			v.elements.UpdateEntityBounds(v.minX, v.minY, v.minZ, v.maxX, v.maxY, v.maxZ)
			cx, cy, cz = ent.GetCenter()
			v.compiledCX, v.compiledCY, v.compiledCZ = cx, cy, cz
		}
		ent.GetAABB().Rebuild(cx+v.minX, cy+v.minY, cz+v.minZ, cx+v.maxX, cy+v.maxY, cz+v.maxZ)
	}

	return false
}

// GetUIFaces returns empty UI face sets with zero depth and the 3D model render mode.
func (v *MultiElement3D) GetUIFaces() (*volumes.Faces, *volumes.Faces, float64, float64) {
	return v.elements.emptyFaces, v.elements.emptyFaces, 0.0, vertices.RenderModeModel3D
}

// GetHash returns 0 for the composite container because individual segments render via Part entries in Things.tree.
func (v *MultiElement3D) GetHash() uint64 {
	return 0
}

// Deform applies an impulse-based deformation to all part views within radius of impact.
// It returns true if any part was deformed.
func (v *MultiElement3D) Deform(impact geometry.XYZ, impulse geometry.XYZ, radius float64) bool {
	deformed := false
	for _, part := range v.partViews {
		if part != nil && part.Deform(impact, impulse, radius) {
			deformed = true
		}
	}
	return deformed
}

// DeformDent dents vertices around impact by pushing them opposite the normal by depth within radius.
// It returns true if any part was deformed.
func (v *MultiElement3D) DeformDent(impact geometry.XYZ, normal geometry.XYZ, depth, radius float64) bool {
	impulse := geometry.XYZ{
		X: -normal.X * depth,
		Y: -normal.Y * depth,
		Z: -normal.Z * depth,
	}
	return v.Deform(impact, impulse, radius)
}

// createConfigJoints builds articulated joints for each configured model part.
// It initializes local centers from element geometry and applies root or configured joint limits.
func (v *MultiElement3D) createConfigJoints(cfg *config.Model3D, elements *Elements) ([]*articulated_dynamics.Joint, error) {
	numParts := len(cfg.Parts)
	joints := make([]*articulated_dynamics.Joint, numParts)
	for i := range numParts {
		element := elements.GetEntry(i)
		if element == nil {
			return nil, fmt.Errorf("entry %d is nil", i)
		}
		j := articulated_dynamics.NewJoint(8.0)
		joints[i] = j

		if vol := element.GetVolume(0); vol != nil {
			if fc := vol.GetFaceCount(); fc > 0 {
				minX, minY, minZ := math.MaxFloat64, math.MaxFloat64, math.MaxFloat64
				maxX, maxY, maxZ := -math.MaxFloat64, -math.MaxFloat64, -math.MaxFloat64
				for fIdx := range fc {
					f := vol.GetFace(fIdx)
					minX, minY, minZ, maxX, maxY, maxZ = f.GetMinMax(minX, minY, minZ, maxX, maxY, maxZ)
				}
				j.SetLocalCenter(minX, minY, minZ, maxX, maxY, maxZ)
			}
		}
		if i == 0 || v.links.GetParent(i) < 0 {
			j.SetMaxAngleRagdoll(0)
			j.SetDamping(10.0)
			j.SetCanDetach(false)
		} else {
			tag := v.links.GetTag(i)
			z := cfg.Joints.Get(tag)
			j.SetMaxAngleRagdoll(z.MaxAngleRagdoll)
			j.SetDamping(z.Damping)
			j.SetDetachThreshold(z.DetachThreshold)
			j.SetCanDetach(z.CanDetach)
		}
	}
	return joints, nil
}

// createConfigLinks builds articulated links from the model configuration.
// It resolves parent tag indices when available and warns when parent or tag data is missing.
func (v *MultiElement3D) createConfigLinks(cfg *config.Model3D) ([]*articulated_dynamics.Link, error) {
	numParts := len(cfg.Parts)
	links := make([]*articulated_dynamics.Link, numParts)
	for i := range numParts {
		parent, tag := articulated_dynamics.LinkInvalidIndex, ""
		if i < len(cfg.Links) {
			parent, tag = cfg.Links[i].Parent, cfg.Links[i].Tag
		}
		link := articulated_dynamics.NewLink(parent, tag)
		links[i] = link
		lParent := link.GetParent()
		if lParent < 0 {
			continue
		}
		element := v.elements.GetEntry(lParent)
		if element == nil {
			fmt.Printf("[warning] Vertices3D: parent %d not found for part %d, inheriting parent origin and rotation without tag offset\n", lParent, i)
			continue
		}
		lTag := link.GetTag()
		tagIdx := element.GetTagIndex(lTag)
		if tagIdx < 0 {
			fmt.Printf("[warning] Vertices3D: tag %q not found on parent %d for part %d, inheriting parent origin and rotation without tag offset\n", lTag, lParent, i)
			continue
		}
		link.SetTagIndex(tagIdx)
		for frameIdx := 0; frameIdx < element.GetVolumesLen(); frameIdx++ {
			vol := element.GetVolume(frameIdx)
			if vol == nil {
				fmt.Printf("[warning] Vertices3D: volume not found in frame %d of parent %d for part %d, inheriting parent origin and rotation without tag offset\n", frameIdx, lParent, i)
				continue
			}
			if !vol.HasVertexTag(tagIdx) {
				fmt.Printf("[warning] Vertices3D: tag %q (idx %d) missing in frame %d of parent %d for part %d, inheriting parent origin and rotation without tag offset\n", lTag, tagIdx, frameIdx, lParent, i)
				continue
			}
		}
	}
	return links, nil
}

// IntersectRay tests a ray against the element and returns the nearest hit distance, hit point, and hit status.
func (v *MultiElement3D) IntersectRay(oX, oY, oZ, dirX, dirY, dirZ, maxDist float64) (float64, geometry.XYZ, bool) {
	return 0, geometry.XYZ{}, false
}

// PartImpact applies an impact force in the specified direction components.
func (v *MultiElement3D) PartImpact(force, dirX, dirY, dirZ float64) {
	return
}
