package vertices_multi_sprite

import (
	"github.com/markel1974/godoom/mr_tech/model/volumes"
)

// Composer represents an entity composed of multiple sprites linked to a physics entity and volume system.
type Composer struct {
	volume *volumes.Volume
}

// NewComposer creates a new VerticeMultiSpriteEntity instance using the provided Volume.
func NewComposer(volume *volumes.Volume) *Composer {
	return &Composer{
		volume: volume,
	}
}

// GetFaces retrieves the collection of faces associated with the entity's current volume.
func (vm *Composer) GetFaces() *volumes.Faces {
	return vm.volume.GetFaces()
}

// GetVolume returns the currently active volume of the entity.
func (vm *Composer) GetVolume() *volumes.Volume {
	return vm.volume
}

// SetVolume updates the current volume of the entity.
func (vm *Composer) SetVolume(activeVolume *volumes.Volume) {
	if activeVolume == vm.volume {
		return
	}
	vm.volume = activeVolume
}
