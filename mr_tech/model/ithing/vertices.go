package ithing

import (
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
)

// IVertices represents the interface for handling vertices, including retrieval, transformations, and related operations.
type IVertices interface {
	Setup(thing IThing) error

	Compile(uint64) bool

	GetHash() uint64

	GetAABB() *aabb.AABB

	GetSolver() *collisions.Solver

	IsPhysicsFree() bool

	GetRigidFaces() *volumes.Faces

	GetUIFaces() (*volumes.Faces, *volumes.Faces, float64, float64)

	QueryOverlaps(object aabb.IObject, callback func(object aabb.IObject) bool)

	SetAction(idx int)

	SetRagdollMode()

	Deform(impact geometry.XYZ, impulse geometry.XYZ, radius float64) bool

	DeformDent(impact geometry.XYZ, normal geometry.XYZ, depth, radius float64) bool

	IntersectRay(oX, oY, oZ, dirX, dirY, dirZ, maxDist float64) (float64, geometry.XYZ, bool)

	PartIsMulti() bool

	PartRoot() IThing

	PartPrepare()

	PartSetup(idx int, thing IThing)

	PartFinalize()

	PartSyncAttached()

	PartLen() int

	PartAt(idx int) IThing

	PartVerticesAt(idx int) IVertices

	PartBind(jc *collisions.JointConstraint, canDetach bool, breakThreshold float64)

	PartRelease()

	PartImpact(force, dirX, dirY, dirZ float64)

	PartHasParent() bool
}
