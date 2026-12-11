package vehicle

import (
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

// Context stores per-entity simulation state and scratch data for vehicle updates.
type Context struct {
	entity                                      *rigid_body.Entity
	qChassisScratch                             *aabb.Quaternion // Scratch structures to guarantee zero heap allocations in Update
	dt                                          float64          // Configured integration step (s); falls back to 1/GetFps()
	a0x, a0y, a0z, a1x, a1y, a1z, a2x, a2y, a2z float64
	cx, cy, cz                                  float64
	vx, vy, vz                                  float64
	wx, wy, wz                                  float64
}

// NewContext creates a context for the given rigid body entity with initialized scratch storage.
func NewContext(en *rigid_body.Entity) *Context {
	return &Context{
		entity:          en,
		qChassisScratch: aabb.NewQuaternionIdentity(),
	}
}

// GetEntity returns the rigid body entity associated with the context.
func (ctx *Context) GetEntity() *rigid_body.Entity {
	return ctx.entity
}

// SetOrientation sets the entity rotation from yaw, pitch, and roll Euler angles in radians.
func (ctx *Context) SetOrientation(yaw, pitch, roll float64) {
	// Convert Euler angles to quaternion and apply to the entity.
	q := aabb.QuaternionFromEuler(yaw, pitch, roll)
	qx, qy, qz, qw := q.Get()
	ctx.entity.SetRotationQuaternion(qx, qy, qz, qw)
}

// Compute refreshes cached chassis axes, center, linear velocity, and angular velocity from the entity.
func (ctx *Context) Compute(dt float64) {
	ctx.dt = dt
	ent := ctx.entity
	qChassis := ent.GetQRotation()
	ctx.qChassisScratch.CopyFrom(qChassis)

	// Chassis local axes transformed to world space:
	// a0: forward longitudinal (+X)
	// a1: lateral left (+Y)
	// a2: vertical upward (+Z)
	ctx.a0x, ctx.a0y, ctx.a0z, ctx.a1x, ctx.a1y, ctx.a1z, ctx.a2x, ctx.a2y, ctx.a2z = qChassis.ToAxes()
	ctx.cx, ctx.cy, ctx.cz = ent.GetCenter()
	ctx.vx, ctx.vy, ctx.vz = ent.GetVelocity()
	ctx.wx, ctx.wy, ctx.wz = ent.GetAngularVelocity()
}

// GetDt returns the cached simulation time step.
func (ctx *Context) GetDt() float64 {
	return ctx.dt
}

// GetAxes0 returns the cached world-space forward chassis axis components.
func (ctx *Context) GetAxes0() (float64, float64, float64) {
	return ctx.a0x, ctx.a0y, ctx.a0z
}

// GetAxes1 returns the cached world-space lateral left chassis axis components.
func (ctx *Context) GetAxes1() (float64, float64, float64) {
	return ctx.a1x, ctx.a1y, ctx.a1z
}

// GetAxes2 returns the cached world-space vertical up chassis axis.
func (ctx *Context) GetAxes2() (float64, float64, float64) {
	return ctx.a2x, ctx.a2y, ctx.a2z
}

// GetAxes returns the cached world-space chassis axes: forward, left, and up.
func (ctx *Context) GetAxes() (float64, float64, float64, float64, float64, float64, float64, float64, float64) {
	return ctx.a0x, ctx.a0y, ctx.a0z, ctx.a1x, ctx.a1y, ctx.a1z, ctx.a2x, ctx.a2y, ctx.a2z
}

// GetCenter returns the cached center coordinates.
func (ctx *Context) GetCenter() (float64, float64, float64) {
	return ctx.cx, ctx.cy, ctx.cz
}

// GetVelocity returns the cached linear velocity components in world space.
func (ctx *Context) GetVelocity() (float64, float64, float64) {
	return ctx.vx, ctx.vy, ctx.vz
}

// GetAngularVelocity returns the cached angular velocity components along the x, y, and z axes.
func (ctx *Context) GetAngularVelocity() (float64, float64, float64) {
	return ctx.wx, ctx.wy, ctx.wz
}
