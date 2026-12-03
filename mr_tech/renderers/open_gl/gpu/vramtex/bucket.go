package vramtex

import "github.com/markel1974/godoom/mr_tech/textures"

// Bucket stores VRAM 2D texture array IDs, capacity, and layer counts for one mip bucket size.
type Bucket struct {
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

// NewBucket creates and initializes a new Bucket with the specified size and a default count of zero.
func NewBucket(size int) *Bucket {
	return &Bucket{Size: size, Count: 0}
}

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
