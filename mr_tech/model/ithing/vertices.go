package ithing

import (
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
)

// CONTENITORE
// IPartOwner is implemented by articulated owners whose sub-parts live as independent nodes in Things.tree.
type IPartOwner interface {
	GetPartLen() int

	GetPartAt(idx int) IThing

	SyncAttachedParts()
}

// CONTENUTO
// ISubPart is implemented by individual body-part Things owned by a parent IPartOwner until detached/ragdolled.
type ISubPart interface {
	GetOwner() IThing

	IsPhysicsFree() bool
}

// IVertices represents the interface for handling vertices, including retrieval, transformations, and related operations.
type IVertices interface {
	Setup(thing IThing) error

	Compile(uint64) bool

	GetHash() uint64

	GetAABB() *aabb.AABB

	GetSolver() *collisions.Solver

	GetRigidFaces() *volumes.Faces

	GetUIFaces() (*volumes.Faces, *volumes.Faces, float64, float64)

	HasParent() bool

	GetOwner() IThing

	IsPhysicsFree() bool

	QueryOverlaps(object aabb.IObject, callback func(object aabb.IObject) bool)

	SetAction(idx int)

	SetRagdollMode()

	Deform(impact geometry.XYZ, impulse geometry.XYZ, radius float64) bool

	DeformDent(impact geometry.XYZ, normal geometry.XYZ, depth, radius float64) bool

	IntersectRay(oX, oY, oZ, dirX, dirY, dirZ, maxDist float64) (float64, geometry.XYZ, bool)
}
