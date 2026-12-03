package vramtex

import (
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/api"
	"github.com/markel1974/godoom/mr_tech/textures"
)

// Bucket groups texture array storage and allocation state for resident textures of a shared size.
type Bucket struct {
	ctx           api.IContext
	Size          int
	Count         int32
	Layer         int32
	Capacity      int32
	Resident      []*textures.Texture
	FreeLayers    []int32
	MipsDirty     bool
	DiffuseArray  uint32
	NormalArray   uint32
	EmissiveArray uint32
}

// NewBucket creates a bucket for the given graphics context and texture size.
func NewBucket(ctx api.IContext, size int) *Bucket {
	return &Bucket{ctx: ctx, Size: size, Count: 0}
}

// Clear resets the bucket to an empty state, discarding resident mappings and texture array handles.
func (b *Bucket) Clear() {
	b.Count = 0
	b.Layer = 0
	b.Capacity = 0
	b.MipsDirty = false
	b.Resident = b.Resident[:0]
	b.FreeLayers = b.FreeLayers[:0]
	b.DiffuseArray = 0
	b.NormalArray = 0
	b.EmissiveArray = 0
}

// TrimTrailingFreeLayers removes nil resident layers from the end and drops free-layer entries beyond the new layer count.
func (b *Bucket) TrimTrailingFreeLayers() {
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

// PopLowestFreeLayer removes and returns the smallest available layer index.
// It reports false when no free layer is available.
func (b *Bucket) PopLowestFreeLayer() (int32, bool) {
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
