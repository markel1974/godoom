package compilers

import (
	"fmt"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/lights"
	materials2 "github.com/markel1974/godoom/mr_tech/model/materials"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
)

// Compiler3d is a type responsible for compiling 3D volumes and their associated materials and lighting configurations.
type Compiler3d struct {
	cfg       *config.Root
	materials *materials2.Materials
}

// NewCompiler3d creates and returns a new instance of the Compiler3d type.
func NewCompiler3d(cfg *config.Root, materials *materials2.Materials) *Compiler3d {
	return &Compiler3d{
		cfg:       cfg,
		materials: materials,
	}
}

// Compile processes the 3D configuration, generating volumes and lights, and returns them along with any encountered error.
func (r *Compiler3d) Compile() ([]*volumes.Volume, []*lights.Light, error) {
	if len(r.cfg.Volumes) == 0 {
		return nil, nil, nil
	}
	allVolumes := r.compile3d()
	return allVolumes, nil, nil
}

// compile3d processes a list of 3D volumes, triangulates their geometry, applies materials, and organizes them into a container.
func (r *Compiler3d) compile3d() []*volumes.Volume {
	vols, anim := r.cfg.Volumes, r.materials
	totalFaces := 0
	var container []*volumes.Volume
	var fixFaces []*volumes.Face
	modelSectorId := 0
	facesTree := aabb.NewTree(1024, 0.001)
	for _, cv := range vols {
		// cv.Id and cv.Tag come from the BSP parser
		tree := aabb.NewTree(uint32(volumes.TreeInitSize), 0.0)
		solver := collisions.NewSolverConcrete()
		volume := volumes.NewVolumeConcrete(modelSectorId, cv.Id, cv.Tag, tree, solver, true)
		if err := solver.Setup(volume); err != nil {
			fmt.Printf("error initializing volume %s: %s", cv.Id, err.Error())
			continue
		}
		modelSectorId++
		for _, cf := range cv.Faces {
			pts := cf.Points
			pLen := len(pts)
			if pLen < 3 {
				fmt.Println("wrong points configuration", cf.Points)
				continue
			}
			material := anim.GetMaterial(cf.Material)
			// Robust polygon decomposition (Supports concave N-Gons)
			triangles := geometry.Triangulate3d(pts)
			for _, t := range triangles {
				if len(t) != 3 {
					fmt.Println("wrong tri", t)
					continue
				}
				tri := [3]geometry.XYZ{t[0], t[1], t[2]}
				face := volumes.NewFace(tri, material)

				// Map per-vertex UVs, explicit vertex normals, and lightmap UVs if provided by the config face
				if len(cf.UVs) > 0 || len(cf.Normals) > 0 || len(cf.LmUVs) > 0 {
					var triUvs [3][2]float64
					var triNormals [3]geometry.XYZ
					hasNormals := false
					var triLmUvs [3][2]float64
					hasLmUvs := false
					for k := 0; k < 3; k++ {
						for idx, pt := range cf.Points {
							if pt.X == t[k].X && pt.Y == t[k].Y && pt.Z == t[k].Z {
								if len(cf.UVs) > idx {
									triUvs[k] = cf.UVs[idx]
								}
								if len(cf.Normals) > idx {
									triNormals[k] = cf.Normals[idx]
									hasNormals = true
								}
								if len(cf.LmUVs) > idx {
									triLmUvs[k] = cf.LmUVs[idx]
									hasLmUvs = true
								}
								break
							}
						}
					}
					if len(cf.UVs) > 0 {
						face.SetUV(triUvs[0][0], triUvs[0][1], triUvs[1][0], triUvs[1][1], triUvs[2][0], triUvs[2][1])
						face.LockUV(true)
					}
					if hasNormals {
						n0X, n0Y, n0Z := triNormals[0].ToFloat64()
						n1X, n1Y, n1Z := triNormals[1].ToFloat64()
						n2X, n2Y, n2Z := triNormals[2].ToFloat64()
						face.SetVertexNormals(n0X, n0Y, n0Z, n1X, n1Y, n1Z, n2X, n2Y, n2Z)
					}
					if hasLmUvs && cf.LightmapID >= 0 {
						face.SetLightmap(cf.LightmapID, triLmUvs[0][0], triLmUvs[0][1], triLmUvs[1][0], triLmUvs[1][1], triLmUvs[2][0], triLmUvs[2][1])
					}
				}
				if cf.HasExpectedNormal {
					face.EnsureOutwardWinding(cf.ExpectedNormal)
				} else if face.HasExplicitNormals() {
					nx0, ny0, nz0, nx1, ny1, nz1, nx2, ny2, nz2 := face.GetVertexNormalsFlat()
					face.EnsureOutwardWinding(geometry.XYZ{X: float64(nx0 + nx1 + nx2), Y: float64(ny0 + ny1 + ny2), Z: float64(nz0 + nz1 + nz2)})
				}

				volume.AddFace(face)
				fixFaces = append(fixFaces, face)
				facesTree.InsertObject(face)
				totalFaces++
			}
		}
		// Initialize default light (will be calculated later in compileVolumesLights)
		volume.SetLight(lights.NewLight())
		volume.Rebuild()
		container = append(container, volume)
	}
	return container
}
