package articulated_dynamics

import (
	"testing"

	"github.com/markel1974/godoom/mr_tech/geometry"
)

func TestJointsCompileNormalNilTagCopiesOnlyRotationMatrix(t *testing.T) {
	j := NewJoints()
	links := NewLinks()
	if err := j.Setup([]*Joint{NewJoint(10), NewJoint(10)}, links); err != nil {
		t.Fatalf("Setup failed: %v", err)
	}

	rotMatrixA := [3]geometry.XYZ{
		{X: 0, Y: 1, Z: 0},
		{X: -1, Y: 0, Z: 0},
		{X: 0, Y: 0, Z: 1},
	}
	rotMatrixB := [3]geometry.XYZ{
		{X: 1, Y: 0, Z: 0},
		{X: 0, Y: 0, Z: 1},
		{X: 0, Y: -1, Z: 0},
	}
	// Seed parent rotations with non-zero anchor origins to prove CompileNormal(nil) only copies 3x3 basis data.
	j.rotationsA[0].Copy(NewTagAxis(geometry.XYZ{X: 12, Y: -3, Z: 7}, rotMatrixA))
	j.rotationsB[0].Copy(NewTagAxis(geometry.XYZ{X: -4, Y: 9, Z: 2}, rotMatrixB))
	j.originsA[0] = geometry.XYZ{X: 10, Y: 20, Z: 30}
	j.originsB[0] = geometry.XYZ{X: 11, Y: 21, Z: 31}

	j.CompileNormal(1, 0, nil, nil)

	if ox, oy, oz := j.GetOriginsA(1); ox != 10 || oy != 20 || oz != 30 {
		t.Fatalf("expected originsA[1]=(10,20,30), got (%v,%v,%v)", ox, oy, oz)
	}
	if ox, oy, oz := j.GetOriginsB(1); ox != 11 || oy != 21 || oz != 31 {
		t.Fatalf("expected originsB[1]=(11,21,31), got (%v,%v,%v)", ox, oy, oz)
	}

	if ox, oy, oz := j.GetRotationA(1).GetOrigin(); ox != 0 || oy != 0 || oz != 0 {
		t.Fatalf("expected rotationsA[1] origin to remain zero, got (%v,%v,%v)", ox, oy, oz)
	}
	if ox, oy, oz := j.GetRotationB(1).GetOrigin(); ox != 0 || oy != 0 || oz != 0 {
		t.Fatalf("expected rotationsB[1] origin to remain zero, got (%v,%v,%v)", ox, oy, oz)
	}

	for axis := range 3 {
		if j.GetRotationA(1).data.Points[axis] != rotMatrixA[axis] {
			t.Fatalf("rotationsA[1] axis %d mismatch: got %+v want %+v", axis, j.GetRotationA(1).data.Points[axis], rotMatrixA[axis])
		}
		if j.GetRotationB(1).data.Points[axis] != rotMatrixB[axis] {
			t.Fatalf("rotationsB[1] axis %d mismatch: got %+v want %+v", axis, j.GetRotationB(1).data.Points[axis], rotMatrixB[axis])
		}
	}
}
