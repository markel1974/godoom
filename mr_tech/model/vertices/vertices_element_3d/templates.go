package vertices_element_3d

import (
	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/model/materials"
)

// Templates manages element templates associated with 3D model entries.
type Templates struct {
	container map[*config.Model3DEntry]*Template
}

// NewTemplates creates an empty Templates registry for caching element templates by 3D model entry.
func NewTemplates() *Templates {
	return &Templates{
		container: make(map[*config.Model3DEntry]*Template),
	}
}

// GetTemplate returns the cached template for model or builds, caches, and returns a new one using mat.
func (r *Templates) GetTemplate(model *config.Model3DEntry, mat *materials.Materials) *Template {
	if cached, ok := r.container[model]; ok {
		return cached
	}
	built := NewTemplate(model, mat)
	r.container[model] = built
	return built
}
