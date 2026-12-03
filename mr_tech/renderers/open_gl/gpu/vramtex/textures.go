package vramtex

import (
	"fmt"
	"math"
	"time"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/api"
	"github.com/markel1974/godoom/mr_tech/textures"
)

// BucketLayerStride encodes bucket index and layer index into a single float32 (bIdx*BucketLayerStride + layer).
const BucketLayerStride = 10000

// TextureUsable represents a texture prepared for use and categorized by its maximum dimension.
type TextureUsable struct {
	maxDim int
	tex    *textures.Texture
}

func NewTextureUsable(maxDim int, tex *textures.Texture) *TextureUsable {
	return &TextureUsable{maxDim: maxDim, tex: tex}
}

// Textures manages GPU texture resources, array buckets, and related environment and lightmap bindings.
// It tracks texture residency and sampling state for rendering.
type Textures struct {
	ctx                api.IContext
	slots              []int
	buckets            []*Bucket
	textures           map[*textures.Texture]float32
	envMapTex          uint32
	envMaxLod          float32
	lightmapTex        uint32
	lightmapCount      int32
	useMipMap          bool
	useNearest         bool
	anisotropic        float32
	anisotropicChecked bool
	usable             []*TextureUsable
	pending            map[*textures.Texture]struct{}
}

// NewTextures creates a texture manager for the given graphics context and filtering mode.
func NewTextures(ctx api.IContext, useNearest bool, anisotropic float32, useMipMap bool) *Textures {
	slots := []int{64, 256, 1024}
	tx := &Textures{
		ctx:                ctx,
		slots:              slots,
		buckets:            make([]*Bucket, len(slots)),
		textures:           make(map[*textures.Texture]float32),
		envMaxLod:          5.0,
		useNearest:         useNearest,
		anisotropic:        anisotropic,
		useMipMap:          useMipMap,
		anisotropicChecked: false,
		pending:            make(map[*textures.Texture]struct{}),
	}
	for i := range tx.slots {
		tx.buckets[i] = NewBucket(tx.slots[i])
	}
	return tx
}

// Setup initializes texture management resources and returns any setup error.
func (tx *Textures) Setup() error {
	return nil
}

// Prepare resets pending batch counts and clears the queued texture list before collecting new textures for commit.
func (tx *Textures) Prepare() error {
	tx.update()
	for i := range tx.buckets {
		tx.buckets[i].Count = 0
	}
	tx.usable = tx.usable[:0]
	clear(tx.pending)
	return nil
}

// Add queues all valid, not-yet-resident frames in tn for upload and increments their size bucket counts.
func (tx *Textures) Add(tn []*textures.Texture) {
	for _, tex := range tn {
		if tex == nil {
			continue
		}
		if _, exists := tx.textures[tex]; exists {
			continue
		}
		if _, queued := tx.pending[tex]; queued {
			continue
		}
		w, h := tex.GetSize()
		if w <= 0 || h <= 0 {
			continue
		}
		maxDim := max(int(h), int(w))
		tx.pending[tex] = struct{}{}
		tx.usable = append(tx.usable, NewTextureUsable(maxDim, tex))
		idx := tx.idxByDim(maxDim)
		tx.buckets[idx].Count++
	}
}

// Release frees the GPU layer slots associated with tn so subsequent commits can reuse them.
func (tx *Textures) Release(tn []*textures.Texture) {
	for _, tex := range tn {
		if tex == nil {
			continue
		}
		packed, ok := tx.textures[tex]
		if !ok {
			continue
		}
		delete(tx.textures, tex)
		bIdx := int(packed) / BucketLayerStride
		layer := int32(int(packed) % BucketLayerStride)
		b := tx.buckets[bIdx]
		if int(layer) < len(b.Resident) && b.Resident[layer] == tex {
			b.Resident[layer] = nil
			b.FreeLayers = append(b.FreeLayers, layer)
			tx.trimTrailingFreeLayers(b)
		}
	}
}

// trimTrailingFreeLayers shrinks b.Layer and b.Resident past any freed tail slots while keeping active indices intact.
func (tx *Textures) trimTrailingFreeLayers(b *Bucket) {
	trimmed := false
	for b.Layer > 0 && b.Resident[b.Layer-1] == nil {
		b.Layer--
		b.Resident = b.Resident[:b.Layer]
		trimmed = true
	}
	if !trimmed {
		return
	}
	kept := b.FreeLayers[:0]
	for _, fl := range b.FreeLayers {
		if fl < b.Layer {
			kept = append(kept, fl)
		}
	}
	b.FreeLayers = kept
}

// popLowestFreeLayer pops and returns the lowest available layer index from b.FreeLayers.
func popLowestFreeLayer(b *Bucket) (int32, bool) {
	if len(b.FreeLayers) == 0 {
		return 0, false
	}
	minIdx := 0
	for i := 1; i < len(b.FreeLayers); i++ {
		if b.FreeLayers[i] < b.FreeLayers[minIdx] {
			minIdx = i
		}
	}
	layer := b.FreeLayers[minIdx]
	b.FreeLayers[minIdx] = b.FreeLayers[len(b.FreeLayers)-1]
	b.FreeLayers = b.FreeLayers[:len(b.FreeLayers)-1]
	return layer, true
}

// Preallocate pre-sizes bucket texture arrays before streaming so mid-frame resizes can be avoided.
func (tx *Textures) Preallocate(capacities []int32) error {
	for i, capReq := range capacities {
		if i >= len(tx.buckets) || capReq <= 0 {
			continue
		}
		b := tx.buckets[i]
		if b.DiffuseArray != 0 || capReq <= b.Capacity {
			continue
		}
		if capReq > BucketLayerStride {
			return fmt.Errorf("vramtex: preallocate %d for bucket %d exceeds BucketLayerStride (%d)", capReq, b.Size, BucketLayerStride)
		}
		b.Capacity = capReq
		b.DiffuseArray = tx.createTextureArray(b.Size, b.Size, b.Capacity)
		b.NormalArray = tx.createTextureArray(b.Size, b.Size, b.Capacity)
		b.EmissiveArray = tx.createTextureArray(b.Size, b.Size, b.Capacity)
	}
	return nil
}

// Reset deletes all bucket texture arrays and clears resident texture mappings (e.g. on world unload).
func (tx *Textures) Reset() {
	for _, b := range tx.buckets {
		ids := [3]uint32{b.DiffuseArray, b.NormalArray, b.EmissiveArray}
		for i := range ids {
			if ids[i] != 0 {
				tx.ctx.DeleteTextures(1, &ids[i])
			}
		}
		b.Clear()
	}
	clear(tx.textures)
	clear(tx.pending)
	tx.usable = tx.usable[:0]
}

// uploadTextureLayer compiles tex to bucket size and uploads diffuse, normal, and emissive maps into layer.
// When uploadMips is true, mip levels 1..N are generated per-layer on CPU to avoid full-array glGenerateMipmap stalls.
func (tx *Textures) uploadTextureLayer(b *Bucket, layer int32, tex *textures.Texture, uploadMips bool) {
	size := int32(b.Size)
	diffuse, normal, emissive := tex.Compile(b.Size)
	tex.Clear()

	tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, b.DiffuseArray)
	tx.ctx.TexSubImage3D(api.TEXTURE_2D_ARRAY, 0, 0, 0, layer, size, size, 1, api.RGBA, api.UNSIGNED_BYTE, tx.ctx.Ptr(diffuse))
	tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, b.NormalArray)
	tx.ctx.TexSubImage3D(api.TEXTURE_2D_ARRAY, 0, 0, 0, layer, size, size, 1, api.RGBA, api.UNSIGNED_BYTE, tx.ctx.Ptr(normal))
	tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, b.EmissiveArray)
	tx.ctx.TexSubImage3D(api.TEXTURE_2D_ARRAY, 0, 0, 0, layer, size, size, 1, api.RGBA, api.UNSIGNED_BYTE, tx.ctx.Ptr(emissive))

	if uploadMips && tx.useMipMap {
		mipCount := tx.computeMipMapLevel(b.Size, b.Size)
		w, h := b.Size, b.Size
		dMip, nMip, eMip := diffuse, normal, emissive
		for level := int32(1); level < mipCount; level++ {
			var nw, nh int
			dMip, nw, nh = downsampleRGBA(dMip, w, h)
			nMip, _, _ = downsampleRGBA(nMip, w, h)
			eMip, _, _ = downsampleRGBA(eMip, w, h)
			w, h = nw, nh
			tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, b.DiffuseArray)
			tx.ctx.TexSubImage3D(api.TEXTURE_2D_ARRAY, level, 0, 0, layer, int32(w), int32(h), 1, api.RGBA, api.UNSIGNED_BYTE, tx.ctx.Ptr(dMip))
			tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, b.NormalArray)
			tx.ctx.TexSubImage3D(api.TEXTURE_2D_ARRAY, level, 0, 0, layer, int32(w), int32(h), 1, api.RGBA, api.UNSIGNED_BYTE, tx.ctx.Ptr(nMip))
			tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, b.EmissiveArray)
			tx.ctx.TexSubImage3D(api.TEXTURE_2D_ARRAY, level, 0, 0, layer, int32(w), int32(h), 1, api.RGBA, api.UNSIGNED_BYTE, tx.ctx.Ptr(eMip))
		}
	}
}

// copyTextureArrayLayers copies active resident layers (and all mip levels when enabled) from srcTex to dstTex on the GPU.
func (tx *Textures) copyTextureArrayLayers(fbo uint32, srcTex uint32, dstTex uint32, dim int, resident []*textures.Texture) error {
	tx.ctx.BindFramebuffer(api.READ_FRAMEBUFFER, fbo)
	tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, dstTex)
	mipCount := int32(1)
	if tx.useMipMap {
		mipCount = tx.computeMipMapLevel(dim, dim)
	}
	checked := false
	for layer, tex := range resident {
		if tex == nil {
			continue
		}
		for level := int32(0); level < mipCount; level++ {
			lw := max(int32(dim>>level), 1)
			lh := max(int32(dim>>level), 1)
			tx.ctx.FramebufferTextureLayer(api.READ_FRAMEBUFFER, api.COLOR_ATTACHMENT0, srcTex, level, int32(layer))
			if !checked {
				if status := tx.ctx.CheckFramebufferStatus(api.READ_FRAMEBUFFER); status != api.FRAMEBUFFER_COMPLETE {
					tx.ctx.FramebufferTextureLayer(api.READ_FRAMEBUFFER, api.COLOR_ATTACHMENT0, 0, 0, 0)
					tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, 0)
					return fmt.Errorf("vramtex: read framebuffer incomplete during texture array resize: 0x%x", status)
				}
				checked = true
			}
			tx.ctx.CopyTexSubImage3D(api.TEXTURE_2D_ARRAY, level, 0, 0, int32(layer), 0, 0, lw, lh)
		}
	}
	tx.ctx.FramebufferTextureLayer(api.READ_FRAMEBUFFER, api.COLOR_ATTACHMENT0, 0, 0, 0)
	tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, 0)
	return nil
}

// ensureBucketCapacity allocates or grows bucket texture arrays when new layers exceed current capacity.
// Returns true when the bucket was freshly allocated (so caller may bulk-generate mipmaps once).
func (tx *Textures) ensureBucketCapacity(b *Bucket) (bool, error) {
	if b.Count <= 0 {
		return false, nil
	}
	extra := max(b.Count-int32(len(b.FreeLayers)), 0)
	needed := b.Layer + extra
	if needed > BucketLayerStride {
		return false, fmt.Errorf("vramtex: bucket %d requires %d layers, exceeding BucketLayerStride (%d)", b.Size, needed, BucketLayerStride)
	}
	if b.DiffuseArray == 0 {
		b.Capacity = needed
		b.DiffuseArray = tx.createTextureArray(b.Size, b.Size, b.Capacity)
		b.NormalArray = tx.createTextureArray(b.Size, b.Size, b.Capacity)
		b.EmissiveArray = tx.createTextureArray(b.Size, b.Size, b.Capacity)
		b.MipsDirty = true
		return true, nil
	}
	if needed <= b.Capacity {
		return false, nil
	}

	// Bounded growth step avoids doubling huge arrays abruptly during open-world streaming.
	stepCap := min(b.Capacity*2, b.Capacity+64)
	newCap := min(max(needed, stepCap), int32(BucketLayerStride))
	newDiffuse := tx.createTextureArray(b.Size, b.Size, newCap)
	newNormal := tx.createTextureArray(b.Size, b.Size, newCap)
	newEmissive := tx.createTextureArray(b.Size, b.Size, newCap)

	var fbo uint32
	tx.ctx.GenFramebuffers(1, &fbo)
	err := tx.copyTextureArrayLayers(fbo, b.DiffuseArray, newDiffuse, b.Size, b.Resident)
	if err == nil {
		err = tx.copyTextureArrayLayers(fbo, b.NormalArray, newNormal, b.Size, b.Resident)
	}
	if err == nil {
		err = tx.copyTextureArrayLayers(fbo, b.EmissiveArray, newEmissive, b.Size, b.Resident)
	}
	tx.ctx.FramebufferTextureLayer(api.READ_FRAMEBUFFER, api.COLOR_ATTACHMENT0, 0, 0, 0)
	tx.ctx.BindFramebuffer(api.READ_FRAMEBUFFER, 0)
	tx.ctx.DeleteFramebuffers(1, &fbo)

	if err != nil {
		newIDs := [3]uint32{newDiffuse, newNormal, newEmissive}
		tx.ctx.DeleteTextures(3, &newIDs[0])
		return false, err
	}

	oldIDs := [3]uint32{b.DiffuseArray, b.NormalArray, b.EmissiveArray}
	tx.ctx.DeleteTextures(3, &oldIDs[0])
	b.Capacity = newCap
	b.DiffuseArray = newDiffuse
	b.NormalArray = newNormal
	b.EmissiveArray = newEmissive
	return false, nil
}

// Commit uploads queued textures into bucketed texture arrays, generates mipmaps, and clears the pending queue.
func (tx *Textures) Commit() error {
	if len(tx.usable) == 0 {
		return nil
	}
	now := time.Now()
	fmt.Println("starting compiling textures")

	var freshAlloc [8]bool
	for i := range tx.buckets {
		fresh, err := tx.ensureBucketCapacity(tx.buckets[i])
		if err != nil {
			return err
		}
		if i < len(freshAlloc) {
			freshAlloc[i] = fresh
		}
	}

	for _, usable := range tx.usable {
		bIdx := tx.idxByDim(usable.maxDim)
		b := tx.buckets[bIdx]
		layer, ok := popLowestFreeLayer(b)
		if ok {
			b.Resident[layer] = usable.tex
		} else {
			layer = b.Layer
			b.Resident = append(b.Resident, usable.tex)
			b.Layer++
		}
		// Initial bulk allocation uses GPU glGenerateMipmap once; incremental streaming uploads mips per-layer.
		useBulkGPU := bIdx < len(freshAlloc) && freshAlloc[bIdx]
		tx.uploadTextureLayer(b, layer, usable.tex, !useBulkGPU)
		if useBulkGPU {
			b.MipsDirty = true
		}

		// Impacchettiamo Bucket e Layer in un solo Float
		packedValue := float32(bIdx*BucketLayerStride) + float32(layer)
		tx.textures[usable.tex] = packedValue
	}

	// Generazione MipMaps GPU solo per i bucket appena allocati in blocco
	if tx.useMipMap {
		for _, b := range tx.buckets {
			if b.MipsDirty {
				tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, b.DiffuseArray)
				tx.ctx.GenerateMipmap(api.TEXTURE_2D_ARRAY)
				tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, b.NormalArray)
				tx.ctx.GenerateMipmap(api.TEXTURE_2D_ARRAY)
				tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, b.EmissiveArray)
				tx.ctx.GenerateMipmap(api.TEXTURE_2D_ARRAY)
				b.MipsDirty = false
			}
		}
	} else {
		for _, b := range tx.buckets {
			b.MipsDirty = false
		}
	}

	for _, b := range tx.buckets {
		b.Count = 0
	}
	tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, 0)
	tx.usable = tx.usable[:0]
	clear(tx.pending)
	fmt.Println("textures compiled in", time.Since(now))
	return nil
}

// Get returns the texture array coordinate for tex and whether tex is registered.
func (tx *Textures) Get(tex *textures.Texture) (float32, bool) {
	t, ok := tx.textures[tex]
	return t, ok
}

// GetBucketsLen returns the number of texture size buckets.
func (tx *Textures) GetBucketsLen() int {
	return len(tx.buckets)
}

// GetBucket returns the diffuse, normal, and emissive texture array handles for bucket b.
func (tx *Textures) GetBucket(b int) (uint32, uint32, uint32) {
	return tx.buckets[b].DiffuseArray, tx.buckets[b].NormalArray, tx.buckets[b].EmissiveArray
}

// BindBuckets binds all texture bucket arrays to their diffuse, normal, and emissive texture units.
// BindBuckets also binds the configured environment map and lightmap textures.
func (tx *Textures) BindBuckets() {
	// Unit groups: Diffuse [0..2] | Normal [3..5] | Emissive [6..8]
	for i := uint32(0); i < uint32(len(tx.buckets)); i++ {
		diffuse := tx.buckets[i].DiffuseArray
		normal := tx.buckets[i].NormalArray
		emissive := tx.buckets[i].EmissiveArray
		tx.ctx.ActiveTexture(api.TEXTURE0 + api.TexUnitDiffuseBase + i)
		tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, diffuse)
		tx.ctx.ActiveTexture(api.TEXTURE0 + api.TexUnitNormalBase + i)
		tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, normal)
		tx.ctx.ActiveTexture(api.TEXTURE0 + api.TexUnitEmissiveBase + i)
		tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, emissive)
	}
	tx.BindEnvironmentAndLightmaps()
}

// BindEnvironmentAndLightmaps binds available environment and lightmap textures to their texture units.
func (tx *Textures) BindEnvironmentAndLightmaps() {
	if tx.envMapTex != 0 {
		tx.ctx.ActiveTexture(api.TEXTURE0 + api.TexUnitEnvMap)
		tx.ctx.BindTexture(api.TEXTURE_CUBE_MAP, tx.envMapTex)
	}
	if tx.lightmapTex != 0 {
		tx.ctx.ActiveTexture(api.TEXTURE0 + api.TexUnitLightmap)
		tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, tx.lightmapTex)
	}
}

// GetEnvMapTexture returns the environment cubemap texture handle.
func (tx *Textures) GetEnvMapTexture() uint32 {
	return tx.envMapTex
}

// GetEnvMapMaxLod returns the maximum mipmap LOD available for the environment cubemap.
func (tx *Textures) GetEnvMapMaxLod() float32 {
	return tx.envMaxLod
}

// GetLightmapTexture returns the lightmap texture array handle, or 0 if no lightmap texture is uploaded.
func (tx *Textures) GetLightmapTexture() uint32 {
	return tx.lightmapTex
}

// HasLightmaps reports whether any lightmaps are available.
func (tx *Textures) HasLightmaps() bool {
	return tx.lightmapCount > 0
}

// UploadEnvironment creates and uploads the environment cubemap with filtered mip levels.
// It returns without changes if an environment texture has already been uploaded.
func (tx *Textures) UploadEnvironment(envMaps map[string][6][]byte) {
	if tx.envMapTex != 0 {
		return
	}
	tx.ReplaceEnvironment(envMaps)
}

// ReplaceEnvironment replaces any existing environment cubemap with a newly prefiltered cubemap.
func (tx *Textures) ReplaceEnvironment(envMaps map[string][6][]byte) {
	if tx.envMapTex != 0 {
		tx.ctx.DeleteTextures(1, &tx.envMapTex)
		tx.envMapTex = 0
	}
	tx.ctx.GenTextures(1, &tx.envMapTex)
	tx.ctx.BindTexture(api.TEXTURE_CUBE_MAP, tx.envMapTex)

	dim, baseLinear := buildBaseEnvFaces(envMaps)
	maxMip := max(min(int32(math.Floor(math.Log2(float64(dim)))), 5), 0)
	tx.envMaxLod = float32(maxMip)

	tx.ctx.TexParameteri(api.TEXTURE_CUBE_MAP, api.TEXTURE_BASE_LEVEL, 0)
	tx.ctx.TexParameteri(api.TEXTURE_CUBE_MAP, api.TEXTURE_MAX_LEVEL, maxMip)
	tx.ctx.TexParameteri(api.TEXTURE_CUBE_MAP, api.TEXTURE_MIN_FILTER, api.LINEAR_MIPMAP_LINEAR)
	tx.ctx.TexParameteri(api.TEXTURE_CUBE_MAP, api.TEXTURE_MAG_FILTER, api.LINEAR)
	tx.ctx.TexParameteri(api.TEXTURE_CUBE_MAP, api.TEXTURE_WRAP_S, api.CLAMP_TO_EDGE)
	tx.ctx.TexParameteri(api.TEXTURE_CUBE_MAP, api.TEXTURE_WRAP_T, api.CLAMP_TO_EDGE)
	tx.ctx.TexParameteri(api.TEXTURE_CUBE_MAP, api.TEXTURE_WRAP_R, api.CLAMP_TO_EDGE)

	mip0Bytes := encodeEnvFacesSRGB(baseLinear, dim)
	for f := range 6 {
		tx.ctx.TexImage2D(api.TEXTURE_CUBE_MAP_POSITIVE_X+uint32(f), 0, api.RGBA8, int32(dim), int32(dim), 0, api.RGBA, api.UNSIGNED_BYTE, tx.ctx.Ptr(mip0Bytes[f]))
	}

	// Build GGX-importance prefiltered mip levels cleanly across cube boundaries.
	for level := int32(1); level <= maxMip; level++ {
		mipSize := max(dim>>level, 1)
		roughness := float64(level) / float64(maxMip)
		samples := 24
		if mipSize >= 128 {
			samples = 12
		}
		filtered := prefilterEnvMip(baseLinear, dim, mipSize, roughness, samples)
		mipBytes := encodeEnvFacesSRGB(filtered, mipSize)
		for f := range 6 {
			tx.ctx.TexImage2D(api.TEXTURE_CUBE_MAP_POSITIVE_X+uint32(f), level, api.RGBA8, int32(mipSize), int32(mipSize), 0, api.RGBA, api.UNSIGNED_BYTE, tx.ctx.Ptr(mipBytes[f]))
		}
	}

	tx.ctx.BindTexture(api.TEXTURE_CUBE_MAP, 0)
}

// UploadLightmaps uploads baked lightmaps into a 2D texture array, replacing any existing lightmap texture.
// UploadLightmaps creates a white fallback texture when no lightmaps are provided.
func (tx *Textures) UploadLightmaps(lms []*config.Lightmap) {
	if tx.lightmapTex != 0 {
		tx.ctx.DeleteTextures(1, &tx.lightmapTex)
		tx.lightmapTex = 0
	}
	tx.ctx.GenTextures(1, &tx.lightmapTex)
	tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, tx.lightmapTex)
	tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_MIN_FILTER, api.LINEAR)
	tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_MAG_FILTER, api.LINEAR)
	tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_WRAP_S, api.CLAMP_TO_EDGE)
	tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_WRAP_T, api.CLAMP_TO_EDGE)

	if len(lms) == 0 {
		tx.lightmapCount = 0
		white := []byte{255, 255, 255, 255}
		tx.ctx.TexImage3D(api.TEXTURE_2D_ARRAY, 0, api.RGBA8, 1, 1, 1, 0, api.RGBA, api.UNSIGNED_BYTE, tx.ctx.Ptr(white))
		tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, 0)
		return
	}

	w, h := int32(lms[0].Width), int32(lms[0].Height)
	if w <= 0 || h <= 0 {
		w, h = 128, 128
	}
	layers := int32(len(lms))
	tx.lightmapCount = layers
	tx.ctx.TexImage3D(api.TEXTURE_2D_ARRAY, 0, api.RGBA8, w, h, layers, 0, api.RGBA, api.UNSIGNED_BYTE, tx.ctx.Ptr(nil))
	for i, lm := range lms {
		if lm == nil || len(lm.Data) < int(w*h*4) {
			continue
		}
		tx.ctx.TexSubImage3D(api.TEXTURE_2D_ARRAY, 0, 0, 0, int32(i), w, h, 1, api.RGBA, api.UNSIGNED_BYTE, tx.ctx.Ptr(lm.Data))
	}
	tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, 0)
}

// idxByDim returns the index of the first texture slot that can fit maxDim, or the last slot if none match.
func (tx *Textures) idxByDim(maxDim int) int {
	bIdx := len(tx.slots) - 1
	for x := range bIdx {
		if maxDim <= tx.slots[x] {
			return x
		}
	}
	return bIdx
}

// computeMipMapLevel returns the number of mipmap levels needed for the given texture dimensions.
func (tx *Textures) computeMipMapLevel(width, height int) int32 {
	maxDim := float64(width)
	if height > width {
		maxDim = float64(height)
	}
	mipCount := int32(math.Floor(math.Log2(maxDim))) + 1
	return mipCount
}

// createTextureArray allocates and configures a 2D texture array with mipmaps.
// It returns the generated texture handle and applies nearest or linear filtering.
func (tx *Textures) createTextureArray(width, height int, layers int32) uint32 {
	var tex uint32
	tx.ctx.GenTextures(1, &tex)
	tx.ctx.BindTexture(api.TEXTURE_2D_ARRAY, tex)

	if tx.useMipMap {
		mipCount := tx.computeMipMapLevel(width, height)
		// Set MipMap limits BEFORE allocation
		tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_BASE_LEVEL, 0)
		tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_MAX_LEVEL, mipCount-1)
		// Explicit "Immutable-Style" allocation
		for i := range mipCount {
			w := int32(width >> i)
			h := int32(height >> i)
			if w < 1 {
				w = 1
			}
			if h < 1 {
				h = 1
			}
			tx.ctx.TexImage3D(api.TEXTURE_2D_ARRAY, i, api.RGBA8, w, h, layers, 0, api.RGBA, api.UNSIGNED_BYTE, nil)
		}
		if tx.useNearest {
			tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_MIN_FILTER, api.NEAREST_MIPMAP_NEAREST)
			tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_MAG_FILTER, api.NEAREST)
		} else {
			tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_MIN_FILTER, api.LINEAR_MIPMAP_LINEAR)
			tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_MAG_FILTER, api.LINEAR)
		}
	} else {
		tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_BASE_LEVEL, 0)
		tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_MAX_LEVEL, 0)
		tx.ctx.TexImage3D(api.TEXTURE_2D_ARRAY, 0, api.RGBA8, int32(width), int32(height), layers, 0, api.RGBA, api.UNSIGNED_BYTE, nil)
		if tx.useNearest {
			tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_MIN_FILTER, api.NEAREST)
			tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_MAG_FILTER, api.NEAREST)
		} else {
			tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_MIN_FILTER, api.LINEAR)
			tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_MAG_FILTER, api.LINEAR)
		}
	}

	tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_WRAP_S, api.REPEAT)
	tx.ctx.TexParameteri(api.TEXTURE_2D_ARRAY, api.TEXTURE_WRAP_T, api.REPEAT)
	//tx.ctx.TexParameteri(gl_api.TEXTURE_2D_ARRAY, gl_api.TEXTURE_WRAP_S, gl_api.CLAMP_TO_EDGE)
	//tx.ctx.TexParameteri(gl_api.TEXTURE_2D_ARRAY, gl_api.TEXTURE_WRAP_T, gl_api.CLAMP_TO_EDGE)

	if tx.anisotropic >= 1.0 {
		tx.ctx.TexParameterf(api.TEXTURE_2D_ARRAY, api.TEXTURE_MAX_ANISOTROPY, tx.anisotropic)
	}

	return tex
}

// update checks and clamps the anisotropic filtering level against the supported maximum once.
func (tx *Textures) update() {
	if !tx.anisotropicChecked {
		if tx.anisotropic > 1.0 {
			var anisotropicMax float32
			// Anisotropic filtering (capped cleanly to avoid blowing memory bandwidth on integrated GPUs)
			tx.ctx.GetFloatv(api.MAX_TEXTURE_MAX_ANISOTROPY, &anisotropicMax)
			if tx.anisotropic > anisotropicMax {
				tx.anisotropic = anisotropicMax
			}
		}
		tx.anisotropicChecked = true
	}
}

/*
// nextPowerOfTwo returns the smallest power of two greater than or equal to the given integer v.
func nextPowerOfTwo(v int) int {
	v--
	v |= v >> 1
	v |= v >> 2
	v |= v >> 4
	v |= v >> 8
	v |= v >> 16
	v++
	return v
}
*/
