package vramtex

import (
	"math"
	"testing"
	"unsafe"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/api"
	"github.com/markel1974/godoom/mr_tech/textures"
)

type texParamRecord struct {
	target uint32
	pname  uint32
	param  int32
}

type texImageRecord struct {
	target uint32
	level  int32
	w, h   int32
}

type vramtexMockCtx struct {
	api.IContext
	nextID          uint32
	activeUnit      uint32
	boundCube       [16]uint32
	boundArr2D      [16]uint32
	texParams       []texParamRecord
	texImages       []texImageRecord
	mipGenerated    int
	deletedTex      []uint32
	subZOffsets     []int32
	gpuCopiedLayers int32
	fboStatus       uint32
}

func newVramtexMockCtx() *vramtexMockCtx {
	return &vramtexMockCtx{nextID: 1, fboStatus: api.FRAMEBUFFER_COMPLETE}
}

func (c *vramtexMockCtx) ActiveTexture(tex uint32) {
	if tex >= api.TEXTURE0 {
		c.activeUnit = tex - api.TEXTURE0
	}
}

func (c *vramtexMockCtx) GenTextures(n int32, textures *uint32) {
	s := unsafe.Slice(textures, int(n))
	for i := range s {
		s[i] = c.nextID
		c.nextID++
	}
}

func (c *vramtexMockCtx) DeleteTextures(n int32, textures *uint32) {
	if n <= 0 || textures == nil {
		return
	}
	c.deletedTex = append(c.deletedTex, unsafe.Slice(textures, int(n))...)
}

func (c *vramtexMockCtx) BindTexture(target uint32, tex uint32) {
	if int(c.activeUnit) < len(c.boundCube) {
		switch target {
		case api.TEXTURE_CUBE_MAP:
			c.boundCube[c.activeUnit] = tex
		case api.TEXTURE_2D_ARRAY:
			c.boundArr2D[c.activeUnit] = tex
		}
	}
}

func (c *vramtexMockCtx) TexParameteri(target uint32, pname uint32, param int32) {
	c.texParams = append(c.texParams, texParamRecord{target: target, pname: pname, param: param})
}

func (c *vramtexMockCtx) TexParameterf(_ uint32, _ uint32, _ float32) {}

func (c *vramtexMockCtx) TexImage2D(target uint32, level int32, _ int32, width int32, height int32, _ int32, _ uint32, _ uint32, _ unsafe.Pointer) {
	c.texImages = append(c.texImages, texImageRecord{target: target, level: level, w: width, h: height})
}

func (c *vramtexMockCtx) TexImage3D(_ uint32, _ int32, _ int32, _, _, _, _ int32, _, _ uint32, _ unsafe.Pointer) {
}

func (c *vramtexMockCtx) TexSubImage3D(_ uint32, _ int32, _, _, zoffset, _, _, _ int32, _, _ uint32, _ unsafe.Pointer) {
	c.subZOffsets = append(c.subZOffsets, zoffset)
}

func (c *vramtexMockCtx) GenFramebuffers(n int32, framebuffers *uint32) {
	s := unsafe.Slice(framebuffers, int(n))
	for i := range s {
		s[i] = c.nextID
		c.nextID++
	}
}

func (c *vramtexMockCtx) DeleteFramebuffers(_ int32, _ *uint32) {}

func (c *vramtexMockCtx) BindFramebuffer(_ uint32, _ uint32) {}

func (c *vramtexMockCtx) CheckFramebufferStatus(_ uint32) uint32 {
	return c.fboStatus
}

func (c *vramtexMockCtx) FramebufferTextureLayer(_, _, _ uint32, _, _ int32) {}

func (c *vramtexMockCtx) CopyTexSubImage3D(_ uint32, _ int32, _, _, _, _, _, _, _ int32) {
	c.gpuCopiedLayers++
}

func (c *vramtexMockCtx) GenerateMipmap(_ uint32) {
	c.mipGenerated++
}

func (c *vramtexMockCtx) GetFloatv(_ uint32, data *float32) {
	*data = 4.0
}

func (c *vramtexMockCtx) Ptr(data interface{}) unsafe.Pointer {
	if b, ok := data.([]byte); ok && len(b) > 0 {
		return unsafe.Pointer(&b[0])
	}
	return nil
}

func TestBucketsStayWithin16UnitsAndEnvMapUploadsPrefilteredMips(t *testing.T) {
	ctx := newVramtexMockCtx()
	tx := NewTextures(ctx, false, 4.0, true)

	if tx.GetBucketsLen() != 3 {
		t.Fatalf("expected 3 texture size buckets, got %d", tx.GetBucketsLen())
	}

	tx.UploadEnvironment(nil)
	if tx.GetEnvMapTexture() == 0 {
		t.Fatalf("expected non-zero procedural environment cubemap texture")
	}
	if tx.GetEnvMapMaxLod() != 5.0 {
		t.Fatalf("expected max mip LOD 5.0 for 64x64 procedural cubemap, got %v", tx.GetEnvMapMaxLod())
	}

	// 6 mip levels (0..5) x 6 cube faces = 36 TexImage2D uploads.
	if len(ctx.texImages) != 36 {
		t.Fatalf("expected 36 cubemap mip face uploads (6 levels x 6 faces), got %d", len(ctx.texImages))
	}
	for lvl := int32(0); lvl <= 5; lvl++ {
		wantDim := int32(64 >> lvl)
		for f := 0; f < 6; f++ {
			rec := ctx.texImages[int(lvl)*6+f]
			if rec.level != lvl || rec.w != wantDim || rec.h != wantDim {
				t.Fatalf("mip %d face %d: got level=%d size=%dx%d, want %dx%d",
					lvl, f, rec.level, rec.w, rec.h, wantDim, wantDim)
			}
		}
	}

	hasTrilinear := false
	hasMaxLevel5 := false
	for _, p := range ctx.texParams {
		if p.target == api.TEXTURE_CUBE_MAP && p.pname == api.TEXTURE_MIN_FILTER && p.param == api.LINEAR_MIPMAP_LINEAR {
			hasTrilinear = true
		}
		if p.target == api.TEXTURE_CUBE_MAP && p.pname == api.TEXTURE_MAX_LEVEL && p.param == 5 {
			hasMaxLevel5 = true
		}
	}
	if !hasTrilinear || !hasMaxLevel5 {
		t.Fatalf("missing trilinear mipmap or max-level params on env cubemap (trilinear=%v maxLevel5=%v)", hasTrilinear, hasMaxLevel5)
	}

	// Verify custom power-of-2 envmap sizing and lightmap unit placement.
	ctxCustom := newVramtexMockCtx()
	txCustom := NewTextures(ctxCustom, false, 4.0, true)
	const customDim = 16
	var customFaces [6][]byte
	for f := 0; f < 6; f++ {
		face := make([]byte, customDim*customDim*4)
		for i := 0; i < len(face); i += 4 {
			face[i], face[i+1], face[i+2], face[i+3] = 200, 120, 40, 255
		}
		customFaces[f] = face
	}
	txCustom.UploadEnvironment(map[string][6][]byte{"env": customFaces})
	if txCustom.GetEnvMapMaxLod() != 4.0 {
		t.Fatalf("expected max mip LOD 4.0 for 16x16 custom cubemap, got %v", txCustom.GetEnvMapMaxLod())
	}

	txCustom.UploadLightmaps([]*config.Lightmap{{Width: 2, Height: 2, Data: make([]byte, 16)}})
	txCustom.BindBuckets()
	if ctxCustom.boundCube[api.TexUnitEnvMap] != txCustom.GetEnvMapTexture() {
		t.Fatalf("envMap not bound on TexUnitEnvMap (%d): %+v", api.TexUnitEnvMap, ctxCustom.boundCube)
	}
	if ctxCustom.boundArr2D[api.TexUnitLightmap] != txCustom.GetLightmapTexture() {
		t.Fatalf("lightmap not bound on TexUnitLightmap (%d): %+v", api.TexUnitLightmap, ctxCustom.boundArr2D)
	}
}

func TestCubeUVRoundTripAndPrefilterMonotonicity(t *testing.T) {
	// Exact round-trip on all 6 cube faces.
	for f := 0; f < 6; f++ {
		for _, uv := range [][2]float64{{-0.75, -0.5}, {0.0, 0.25}, {0.85, -0.8}} {
			nx, ny, nz := cubeUVToDir(f, uv[0], uv[1])
			rf, ru, rv := dirToCubeUV(nx, ny, nz)
			if rf != f || math.Abs(ru-uv[0]) > 1e-9 || math.Abs(rv-uv[1]) > 1e-9 {
				t.Fatalf("face %d uv %v round-trip mismatch: got face=%d uv=(%v,%v)", f, uv, rf, ru, rv)
			}
		}
	}

	dim, base := buildBaseEnvFaces(nil)
	mip1 := prefilterEnvMip(base, dim, dim>>1, 0.2, 24)
	mip5 := prefilterEnvMip(base, dim, dim>>5, 1.0, 24)

	maxCh := func(faces [6][]float32) float32 {
		m := float32(0)
		for f := 0; f < 6; f++ {
			for _, v := range faces[f] {
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					t.Fatalf("NaN/Inf in filtered cubemap face %d", f)
				}
				if v > m {
					m = v
				}
			}
		}
		return m
	}

	peak0 := maxCh(base)
	peak1 := maxCh(mip1)
	peak5 := maxCh(mip5)
	if !(peak0 >= peak1 && peak1 > peak5 && peak5 > 0) {
		t.Fatalf("expected sun peak to smooth monotonically across roughness mips: mip0=%v mip1=%v mip5=%v", peak0, peak1, peak5)
	}

	// Verify seamless cross-face bilinear sampling across the +X (face 0) / +Z (face 4) edge.
	const edgeDim = 4
	var edgeFaces [6][]float32
	for f := range 6 {
		edgeFaces[f] = make([]float32, edgeDim*edgeDim*3)
		for i := 0; i < len(edgeFaces[f]); i += 3 {
			if f == 4 {
				edgeFaces[f][i] = 1.0
			}
		}
	}
	// Sample just inside face 0 near u=-1 (bordering face 4): must blend > 0 from face 4.
	rA, _, _ := sampleCubeLinear(edgeFaces, edgeDim, 1.0, 0.0, 0.999)
	rB, _, _ := sampleCubeLinear(edgeFaces, edgeDim, 0.999, 0.0, 1.0)
	if rA <= 0.4 || math.Abs(rA-rB) > 0.05 {
		t.Fatalf("expected seamless edge blend across face 0 / face 4, got rA=%v rB=%v", rA, rB)
	}
}

func TestDynamicPrepareAddCommitPreservesLayersAndGrows(t *testing.T) {
	ctx := newVramtexMockCtx()
	tx := NewTextures(ctx, false, 4.0, true)

	texA := textures.NewTexture("a", 1, 32, 32, false)
	texB := textures.NewTexture("b", 2, 32, 32, false)
	texC := textures.NewTexture("c", 3, 32, 32, false)

	// Batch 1: duplicate AddWheel in same batch must be deduplicated.
	if err := tx.Prepare(); err != nil {
		t.Fatal(err)
	}
	tx.Add([]*textures.Texture{texA})
	tx.Add([]*textures.Texture{texA})
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	if got, ok := tx.Get(texA); !ok || got != 0 {
		t.Fatalf("expected texA at 0, got %v (ok=%v)", got, ok)
	}
	if ctx.mipGenerated != 3 {
		t.Fatalf("expected 3 GenerateMipmap calls (diffuse, normal, emissive), got %d", ctx.mipGenerated)
	}

	// Batch 2: re-adding already resident texture must be a no-op.
	prevUploads := len(ctx.subZOffsets)
	if err := tx.Prepare(); err != nil {
		t.Fatal(err)
	}
	tx.Add([]*textures.Texture{texA})
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if len(ctx.subZOffsets) != prevUploads || ctx.mipGenerated != 3 {
		t.Fatalf("expected no-op commit for resident texture, uploads=%d->%d mips=%d", prevUploads, len(ctx.subZOffsets), ctx.mipGenerated)
	}

	// Batch 3: adding multi-frame [texB, texC] forces bucket 0 to grow via GPU copy while preserving texA at layer 0.
	uploadsBeforeGrow := len(ctx.subZOffsets)
	if err := tx.Prepare(); err != nil {
		t.Fatal(err)
	}
	tx.Add([]*textures.Texture{texB, texC})
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	if len(ctx.deletedTex) != 3 {
		t.Fatalf("expected 3 old bucket arrays deleted on growth, got %d", len(ctx.deletedTex))
	}
	// 1 resident texture x 3 arrays x 7 mip levels (64x64 down to 1x1) = 21 GPU copies.
	if ctx.gpuCopiedLayers != 21 {
		t.Fatalf("expected 21 GPU mip layer copies (1 resident tex x 3 arrays x 7 mips), got %d", ctx.gpuCopiedLayers)
	}
	// 2 new textures x 3 arrays x 7 mip levels = 42 TexSubImage3D uploads, without calling glGenerateMipmap again.
	if len(ctx.subZOffsets)-uploadsBeforeGrow != 42 {
		t.Fatalf("expected 42 per-layer mip TexSubImage3D uploads on incremental growth, got %d", len(ctx.subZOffsets)-uploadsBeforeGrow)
	}
	if got, ok := tx.Get(texA); !ok || got != 0 {
		t.Fatalf("expected texA preserved at 0, got %v (ok=%v)", got, ok)
	}
	if got, ok := tx.Get(texB); !ok || got != 1 {
		t.Fatalf("expected texB at 1, got %v (ok=%v)", got, ok)
	}
	if got, ok := tx.Get(texC); !ok || got != 2 {
		t.Fatalf("expected texC at 2, got %v (ok=%v)", got, ok)
	}
	if ctx.mipGenerated != 3 {
		t.Fatalf("expected no extra GenerateMipmap calls during incremental streaming (still 3), got %d", ctx.mipGenerated)
	}

	// Batch 4: release texB (layer 1) and add texD -> must reuse layer 1 without growing or deleting arrays.
	texD := textures.NewTexture("d", 4, 32, 32, false)
	tx.Release([]*textures.Texture{texB})
	if _, ok := tx.Get(texB); ok {
		t.Fatalf("expected texB removed after Release")
	}
	if err := tx.Prepare(); err != nil {
		t.Fatal(err)
	}
	tx.Add([]*textures.Texture{texD})
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if len(ctx.deletedTex) != 3 {
		t.Fatalf("expected no array reallocation when reusing freed layer, deleted=%d", len(ctx.deletedTex))
	}
	if got, ok := tx.Get(texD); !ok || got != 1 {
		t.Fatalf("expected texD to reuse freed layer 1, got %v (ok=%v)", got, ok)
	}

	tx.Reset()
	if _, ok := tx.Get(texA); ok {
		t.Fatalf("expected resident textures cleared after Reset")
	}
}

func TestEdgeCasesReleaseTailStrideOverflowIncompleteFBOAndLightmaps(t *testing.T) {
	// 1. Release(nil / non-resident) and trailing-slot compaction.
	ctx := newVramtexMockCtx()
	tx := NewTextures(ctx, false, 4.0, true)
	texA := textures.NewTexture("a", 1, 32, 32, false)
	texB := textures.NewTexture("b", 2, 32, 32, false)
	texNonRes := textures.NewTexture("nr", 3, 32, 32, false)

	tx.Release(nil)
	tx.Release([]*textures.Texture{nil, texNonRes})

	if err := tx.Prepare(); err != nil {
		t.Fatal(err)
	}
	tx.Add([]*textures.Texture{texA, texB})
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	tx.Release([]*textures.Texture{texB})
	if tx.buckets[0].Layer != 1 || len(tx.buckets[0].FreeLayers) != 0 {
		t.Fatalf("expected tail release to compact Layer to 1 with empty FreeLayers, got Layer=%d FreeLayers=%v", tx.buckets[0].Layer, tx.buckets[0].FreeLayers)
	}

	// 2. Incomplete FBO during resize must return error and preserve old arrays/capacity.
	ctx.fboStatus = 0x8CD6 // FRAMEBUFFER_INCOMPLETE_ATTACHMENT
	oldDiff, oldNorm, oldEmiss := tx.GetBucket(0)
	oldCap := tx.buckets[0].Capacity
	texC := textures.NewTexture("c", 4, 32, 32, false)
	texD := textures.NewTexture("d", 5, 32, 32, false)
	if err := tx.Prepare(); err != nil {
		t.Fatal(err)
	}
	tx.Add([]*textures.Texture{texC, texD})
	if err := tx.Commit(); err == nil {
		t.Fatalf("expected error on incomplete framebuffer during resize")
	}
	curDiff, curNorm, curEmiss := tx.GetBucket(0)
	if curDiff != oldDiff || curNorm != oldNorm || curEmiss != oldEmiss || tx.buckets[0].Capacity != oldCap {
		t.Fatalf("expected old bucket arrays and capacity preserved on FBO error")
	}

	// 3. BucketLayerStride overflow must return error instead of corrupting bucket packing.
	ctx.fboStatus = api.FRAMEBUFFER_COMPLETE
	tx.buckets[0].Layer = BucketLayerStride
	if err := tx.Prepare(); err != nil {
		t.Fatal(err)
	}
	tx.Add([]*textures.Texture{texC})
	if err := tx.Commit(); err == nil {
		t.Fatalf("expected error when exceeding BucketLayerStride")
	}

	// 4. UploadLightmaps empty vs populated.
	tx.UploadLightmaps(nil)
	if tx.HasLightmaps() || tx.GetLightmapTexture() == 0 {
		t.Fatalf("expected fallback lightmap texture with HasLightmaps=false, has=%v tex=%d", tx.HasLightmaps(), tx.GetLightmapTexture())
	}
	tx.UploadLightmaps([]*config.Lightmap{{Width: 2, Height: 2, Data: make([]byte, 16)}})
	if !tx.HasLightmaps() || tx.GetLightmapTexture() == 0 {
		t.Fatalf("expected populated lightmap texture with HasLightmaps=true, has=%v tex=%d", tx.HasLightmaps(), tx.GetLightmapTexture())
	}

	// 5. Preallocate, lowest-index FreeLayers reuse, and ReplaceEnvironment.
	txPre := NewTextures(ctx, false, 4.0, true)
	if err := txPre.Preallocate([]int32{8, 0, 0}); err != nil {
		t.Fatal(err)
	}
	t0 := textures.NewTexture("p0", 10, 32, 32, false)
	t1 := textures.NewTexture("p1", 11, 32, 32, false)
	t2 := textures.NewTexture("p2", 12, 32, 32, false)
	_ = txPre.Prepare()
	txPre.Add([]*textures.Texture{t0, t1, t2})
	if err := txPre.Commit(); err != nil {
		t.Fatal(err)
	}
	txPre.Release([]*textures.Texture{t1, t0})
	tReuse := textures.NewTexture("pr", 13, 32, 32, false)
	_ = txPre.Prepare()
	txPre.Add([]*textures.Texture{tReuse})
	if err := txPre.Commit(); err != nil {
		t.Fatal(err)
	}
	if got, ok := txPre.Get(tReuse); !ok || got != 0 {
		t.Fatalf("expected lowest free layer 0 reused first, got %v (ok=%v)", got, ok)
	}
	txPre.UploadEnvironment(nil)
	firstEnv := txPre.GetEnvMapTexture()
	txPre.ReplaceEnvironment(nil)
	if txPre.GetEnvMapTexture() == 0 || txPre.GetEnvMapTexture() == firstEnv {
		t.Fatalf("expected ReplaceEnvironment to allocate a new env cubemap")
	}
}
