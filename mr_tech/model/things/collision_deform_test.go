package things

import (
	"testing"

	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/world"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

type mockDeformVertices struct {
	world.IVertices
	deformCalls int
	lastImpact  geometry.XYZ
	lastImpulse geometry.XYZ
	lastRadius  float64
}

func (m *mockDeformVertices) Deform(impact, impulse geometry.XYZ, radius float64) bool {
	m.deformCalls++
	m.lastImpact = impact
	m.lastImpulse = impulse
	m.lastRadius = radius
	return true
}

func TestBaseElasticAndInelasticCollisionDeform(t *testing.T) {
	ent := rigid_body.NewEntity(100.0, 0.0, 0.5, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 9.81)
	ent.Rebuild(-10, -10, -10, 20, 20, 20)

	verts := &mockDeformVertices{}
	b := &Base{
		IVertices:  verts,
		ent:        ent,
		deformable: true,
	}

	// Low-energy contact (<= 15 J) should not deform
	ent.SetActiveContact(-1, 0, 0, 10, 0, 0)
	b.onElasticCollision(nil, 5.0)
	b.onInelasticCollision(nil, 10.0)
	if verts.deformCalls != 0 {
		t.Fatalf("expected 0 deform calls for low-energy contacts, got %d", verts.deformCalls)
	}

	// Elastic (thing-thing) collision above threshold deforms inward
	b.onElasticCollision(nil, 2500.0)
	if verts.deformCalls != 1 || verts.lastImpulse.X >= 0.0 {
		t.Fatalf("expected inward elastic collision dent (impulse.X < 0), got calls=%d impulse=%+v",
			verts.deformCalls, verts.lastImpulse)
	}

	// Inelastic (thing-world) collision above threshold deforms inward
	b.onInelasticCollision(nil, 4000.0)
	if verts.deformCalls != 2 || verts.lastImpulse.X >= 0.0 {
		t.Fatalf("expected inward inelastic collision dent (impulse.X < 0), got calls=%d impulse=%+v",
			verts.deformCalls, verts.lastImpulse)
	}
	ent.ClearActiveContact()
}
