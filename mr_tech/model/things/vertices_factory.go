package things

import (
	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/model/ithing"
	"github.com/markel1974/godoom/mr_tech/model/materials"
	"github.com/markel1974/godoom/mr_tech/model/vertices/vertices_element_3d"
	"github.com/markel1974/godoom/mr_tech/model/vertices/vertices_multi_element_3d"
	"github.com/markel1974/godoom/mr_tech/model/vertices/vertices_multi_sprite"
	"github.com/markel1974/godoom/mr_tech/model/vertices/vertices_sprite"
)

// _factory provides the shared factory for creating thing vertex representations.
var _factory = NewFactory()

// Factory creates vertex data for thing configurations and reuses cached 3D model templates.
type Factory struct {
	templates *vertices_element_3d.Templates
}

// NewFactory creates a Factory with an initialized 3D element template cache.
func NewFactory() *Factory {
	return &Factory{
		templates: vertices_element_3d.NewTemplates(),
	}
}

// Create builds vertices for the thing configuration, selecting the matching 3D or sprite implementation.
func (f *Factory) Create(cfg *config.Thing, materials *materials.Materials) ithing.IVertices {
	var out ithing.IVertices
	if cfg.MultiElement3D != nil {
		out = vertices_multi_element_3d.NewMultiElement3D(cfg, materials, f.templates)
	} else if cfg.Element3D != nil {
		out = vertices_element_3d.NewElement3D(cfg, materials, f.templates)
	} else if cfg.MultiSprite != nil {
		out = vertices_multi_sprite.NewMultiSprite(cfg, materials)
	} else {
		out = vertices_sprite.NewVerticesSprite(cfg, materials)
	}
	return out
}
