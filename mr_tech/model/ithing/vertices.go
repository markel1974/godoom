package ithing

import (
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
)

// PartSpawnFunc creates a thing for a separated part using its vertices and collision group.
type PartSpawnFunc func(partVerts IVertices, collisionGroup uint64) IThing

// PartReleaseFunc is called when a part is released.
type PartReleaseFunc func(part IThing)

// JointAddFunc handles registration of a ragdoll joint for a child thing, including detachment rules.
type JointAddFunc func(joint *collisions.JointConstraint)

// IVertices represents the interface for handling vertices, including retrieval, transformations, and related operations.
type IVertices interface {
	Setup(thing IThing) error

	Compile(uint64) bool

	GetHash() uint64

	GetAABB() *aabb.AABB

	GetSolver() *collisions.Solver

	GetThing() IThing

	IsMultiPart() bool

	PartsSetup(onSpawn PartSpawnFunc)

	PartsSyncAttached()

	PartLen() int

	PartAt(idx int) IThing

	PartBind(jc *collisions.JointConstraint, canDetach bool, breakThreshold float64)

	PartRelease()

	PartImpact(force, dirX, dirY, dirZ float64)

	HasParent() bool

	IsPhysicsFree() bool

	GetRigidFaces() *volumes.Faces

	GetUIFaces() (*volumes.Faces, *volumes.Faces, float64, float64)

	QueryOverlaps(object aabb.IObject, callback func(object aabb.IObject) bool)

	SetAction(idx int)

	SetRagdollMode()

	Deform(impact geometry.XYZ, impulse geometry.XYZ, radius float64) bool

	DeformDent(impact geometry.XYZ, normal geometry.XYZ, depth, radius float64) bool

	IntersectRay(oX, oY, oZ, dirX, dirY, dirZ, maxDist float64) (float64, geometry.XYZ, bool)
}
