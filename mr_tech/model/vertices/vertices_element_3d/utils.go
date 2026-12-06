package vertices_element_3d

import (
	"strings"

	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/articulated_dynamics"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
)

// CleanString returns s with leading and trailing spaces removed and all letters converted to lowercase.
func CleanString(s string) string {
	return strings.TrimSpace(strings.ToLower(s))
}

// RebuildSolverFromVolume updates solver collision data from volume face bounds, centroid, and inertia when non-nil.
func RebuildSolverFromVolume(solver *collisions.Solver, vol *volumes.Volume) {
	faces := vol.GetFaces()
	minX, minY, minZ := faces.GetMin()
	w, h, d := faces.GetSize()
	cx, cy, cz := faces.GetCentroid()
	ixx, ixy, ixz, iyy, iyz, izz := faces.GetInertia()
	solver.Rebuild(minX, minY, minZ, w, h, d, cx, cy, cz, ixx, ixy, ixz, iyy, iyz, izz)
}

// TransformVolumeFaces copies and transforms volume faces into dstFaces, optionally updating and returning bounds.
func TransformVolumeFaces(srcVol *volumes.Volume, dstFaces *volumes.Faces, rot *articulated_dynamics.TagAxis, isIdent bool, ox, oy, oz float64, minX, minY, minZ, maxX, maxY, maxZ float64, trackBounds bool) (float64, float64, float64, float64, float64, float64) {
	if srcVol == nil || dstFaces == nil {
		return minX, minY, minZ, maxX, maxY, maxZ
	}
	noOffset := ox == 0 && oy == 0 && oz == 0
	count := srcVol.GetFaceCount()
	dstLen := dstFaces.Len()
	dstFaces.EnsureLen(count)
	dstFaces.SetCount(count)
	limit := count
	for j := range limit {
		src := srcVol.GetFace(j)
		dst := dstFaces.At(j)
		if src == nil || dst == nil {
			continue
		}
		dst.SetMaterial(src.GetMaterial())
		dst.SetU(src.GetU())
		dst.SetV(src.GetV())
		if isIdent && noOffset {
			dst.CopyPoints(src)
			dst.CopyRenderAttributes(src)
		} else {
			rot.TransformPointsWithMatrix32(dst.GetTri(), src.GetTri(), ox, oy, oz)
			if isIdent {
				dst.CopyRenderAttributes(src)
			} else {
				nx0, ny0, nz0, nx1, ny1, nz1, nx2, ny2, nz2 := src.GetVertexNormalsFlat()
				rx0, ry0, rz0 := rot.RotatePoint(float64(nx0), float64(ny0), float64(nz0))
				rx1, ry1, rz1 := rot.RotatePoint(float64(nx1), float64(ny1), float64(nz1))
				rx2, ry2, rz2 := rot.RotatePoint(float64(nx2), float64(ny2), float64(nz2))
				dst.SetComputedVertexNormals(rx0, ry0, rz0, rx1, ry1, rz1, rx2, ry2, rz2)
				tx0, ty0, tz0, s0, tx1, ty1, tz1, s1, tx2, ty2, tz2, s2 := src.GetTangentsFlat()
				rtx0, rty0, rtz0 := rot.RotatePoint(float64(tx0), float64(ty0), float64(tz0))
				rtx1, rty1, rtz1 := rot.RotatePoint(float64(tx1), float64(ty1), float64(tz1))
				rtx2, rty2, rtz2 := rot.RotatePoint(float64(tx2), float64(ty2), float64(tz2))
				dst.SetTangents(rtx0, rty0, rtz0, rtx1, rty1, rtz1, rtx2, rty2, rtz2, float64(s0), float64(s1), float64(s2))
			}
		}
		if trackBounds {
			minX, minY, minZ, maxX, maxY, maxZ = dst.GetMinMax(minX, minY, minZ, maxX, maxY, maxZ)
		}
	}
	for j := limit; j < dstLen; j++ {
		if f := dstFaces.At(j); f != nil {
			f.Zero()
		}
	}
	dstFaces.BumpVersion()
	return minX, minY, minZ, maxX, maxY, maxZ
}
