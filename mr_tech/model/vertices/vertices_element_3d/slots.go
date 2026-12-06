package vertices_element_3d

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
	"github.com/markel1974/godoom/mr_tech/physics/collisions"
)

// maxCachedElementSlots limits the number of frame volumes kept in the element slot cache.
const maxCachedElementSlots = 4

// FrameSlot holds a volume assigned to a frame and tracks its sequence for frame-based staging.
type FrameSlot struct {
	frameIdx int
	seq      uint64
	vol      *volumes.Volume
}

// NewFrameSlot creates a frame slot for vol at frameIdx.
func NewFrameSlot(vol *volumes.Volume, frameIdx int) *FrameSlot {
	return &FrameSlot{
		frameIdx: frameIdx,
		vol:      vol,
	}
}

// Slots manages cached frame volumes for a template-backed animated model.
type Slots struct {
	template  *Template
	slots     []*FrameSlot
	slotSeq   uint64
	numFrames int
}

// NewSlots creates an empty Slots cache ready for setup.
func NewSlots() *Slots {
	return &Slots{}
}

// Setup initializes cached frame slots for the template using shared collision resources and returns the receiver.
func (v *Slots) Setup(template *Template, tree *aabb.Tree, solver *collisions.Solver, numFrames int) *Slots {
	slotCount := min(numFrames, maxCachedElementSlots)
	v.template = template
	v.slots = make([]*FrameSlot, slotCount)
	v.numFrames = numFrames
	for i := range slotCount {
		frameIdx := -1
		vol := v.template.AllocateSlotVolume(frameIdx, tree, solver, false)
		v.slots[i] = NewFrameSlot(vol, frameIdx)
	}
	return v
}

// Materialized reports whether cached frame slots have been replaced by full per-frame volumes.
func (v *Slots) Materialized() bool {
	return len(v.slots) == 0
}

// HasTemplate reports whether slots have an associated template.
func (v *Slots) HasTemplate() bool {
	return v.template != nil
}

// GetFaceCount returns the number of faces in the template frame at idx.
func (v *Slots) GetFaceCount(idx int) int {
	if v.template == nil {
		return 0
	}
	return v.template.GetFaceCount(idx)
}

// EnsureMaterialized returns volumes for all frames, reusing cached slots and allocating any missing frame volumes.
// EnsureMaterialized clears the slot cache after materialization.
func (v *Slots) EnsureMaterialized(tree *aabb.Tree, solver *collisions.Solver, tessellate bool) *volumes.Volumes {
	vols := volumes.NewVolumes(v.numFrames)
	for i := range v.slots {
		sf := v.slots[i].frameIdx
		if sf >= 0 && sf < v.numFrames && vols.Get(sf) == nil {
			vols.Set(sf, v.slots[i].vol)
		}
	}
	for i := 0; i < v.numFrames; i++ {
		if vols.Get(i) != nil {
			continue
		}
		vol := v.template.AllocateSlotVolume(i, tree, solver, tessellate)
		v.template.ApplyTemplateFrameToVolume(i, vol)
		vols.Set(i, vol)
	}
	v.slots = nil
	return vols
}

// GetFrameVolume returns the cached volume for frameIdx, loading it into a reusable slot on cache miss.
// It avoids evicting keepFrame, frameIdxA, and frameIdxB when possible, and updates LRU state.
func (v *Slots) GetFrameVolume(frameIdx int, keepFrame int, frameIdxA, frameIdxB int) *volumes.Volume {
	for i := range v.slots {
		if v.slots[i].frameIdx == frameIdx {
			v.slotSeq++
			v.slots[i].seq = v.slotSeq
			return v.slots[i].vol
		}
	}
	victim := -1
	bestSeq := uint64(math.MaxUint64)
	for i := range v.slots {
		sFrame := v.slots[i].frameIdx
		if sFrame >= 0 && (sFrame == keepFrame || sFrame == frameIdxA || sFrame == frameIdxB) {
			continue
		}
		if v.slots[i].seq < bestSeq {
			bestSeq = v.slots[i].seq
			victim = i
		}
	}
	if victim < 0 {
		for i := range v.slots {
			sFrame := v.slots[i].frameIdx
			if sFrame >= 0 && sFrame == keepFrame {
				continue
			}
			if v.slots[i].seq < bestSeq {
				bestSeq = v.slots[i].seq
				victim = i
			}
		}
	}
	if victim < 0 {
		victim = 0
	}
	slot := v.slots[victim]
	v.template.ApplyTemplateFrameToVolume(frameIdx, slot.vol)
	v.slotSeq++
	slot.frameIdx = frameIdx
	slot.seq = v.slotSeq
	return slot.vol
}
