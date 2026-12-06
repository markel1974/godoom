package vertices_element_3d

/*
import (
	"math"

	"github.com/markel1974/godoom/mr_tech/model/volumes"
)

type Slots struct {
	slots              []frameSlot
	slotSeq            uint64
}



func (v *Slots) getFrameVolume(frameIdx int, keepFrame int) *volumes.Volume {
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
		if sFrame >= 0 && (sFrame == keepFrame || sFrame == v.frameIdxA || sFrame == v.frameIdxB) {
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
	slot := &v.slots[victim]
	v.template.ApplyTemplateFrameToVolume(frameIdx, slot.vol)
	v.slotSeq++
	slot.frameIdx = frameIdx
	slot.seq = v.slotSeq
	return slot.vol
}



*/
