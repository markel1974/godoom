package open_gl

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/things"
	"github.com/markel1974/godoom/mr_tech/physics/aabb"
)

// aabbWrapper wraps an AABB to implement aabb.IObject.
type aabbWrapper struct {
	box *aabb.AABB
}

// GetAABB returns the wrapped AABB.
func (w *aabbWrapper) GetAABB() *aabb.AABB {
	return w.box
}

// RenderVehicleControls updates the vehicle's control inputs (throttle, brake, steer, handbrake).
func (w *RenderOpenGL) RenderVehicleControls(throttle float64, brake float64, steer float64, handbrake bool) {
	if w.currentVehicle == nil {
		return
	}

	w.currentVehicle.SetThrottle(throttle)
	w.currentVehicle.SetBrake(brake)
	w.currentVehicle.SetSteer(steer)
	w.currentVehicle.SetHandbrake(handbrake)
}

// RenderEnterVehicle handles the V key press to enter the nearest vehicle.
func (w *RenderOpenGL) RenderEnterVehicle() {
	en := w.engine
	// Get player position.
	player := en.GetPlayer()
	ent := player.GetEntity()
	px, py, pz := player.GetLocation().GetCentroid()
	// Create a search box around the player (generous radius to find nearby vehicles).
	searchRadius := ent.GetDepth() * 3 // 500 units should be enough to find vehicles in the same room
	searchBox := aabb.NewAABB()
	searchBox.Rebuild(px-searchRadius, py-searchRadius, pz-searchRadius, px+searchRadius, py+searchRadius, pz+searchRadius)
	// Wrap the search box to implement aabb.IObject.
	searchBoxWrapper := &aabbWrapper{box: searchBox}
	// Find the nearest vehicle to the player.
	var nearestVehicle *things.Vehicle
	var nearestDist = math.MaxFloat64
	// Query for overlapping things.
	en.GetThings().QueryOverlaps(searchBoxWrapper, func(object aabb.IObject) bool {
		// Check if this object is a vehicle.
		if veh, ok := object.(*things.Vehicle); ok {
			if veh == nil || !veh.IsActive() {
				return false
			}
			// Calculate distance from player to vehicle.
			vx, vy, vz := veh.GetCenter()
			dx := px - vx
			dy := py - vy
			dz := pz - vz
			dist := dx*dx + dy*dy + dz*dz
			if dist < nearestDist {
				nearestDist = dist
				nearestVehicle = veh
			}
		}
		return false
	})

	if nearestVehicle == nil {
		return
	}
	if !nearestVehicle.Enter(player) {
		return
	}
	// Enter the vehicle (pass player as driver).
	// Update vehicle state.
	w.currentVehicle = nearestVehicle
	w.freeLookYaw = 0
	w.freeLookPitch = 0
	w.useFreeLook = false
	// Set the vehicle in the ViewMatrix so it follows the vehicle.
	vi := en.GetViewMatrix()
	vi.SetVehicle(nearestVehicle)
	// Switch camera to vehicle mode.
	w.switchToVehicleCamera(nearestVehicle)
}

// RenderExitVehicle handles the B key press to exit the current vehicle.
func (w *RenderOpenGL) RenderExitVehicle() {
	if w.currentVehicle == nil {
		return
	}
	// Exit the vehicle.
	if !w.currentVehicle.Exit() {
		return
	}
	// Reset vehicle state.
	w.currentVehicle = nil
	w.useFreeLook = false
	// Clear the vehicle in the ViewMatrix so it follows the player again.
	w.engine.GetViewMatrix().SetVehicle(nil)
	// Switch camera back to first-person mode.
	w.switchToFirstPersonCamera()
}

// switchToVehicleCamera switches the view to follow the given vehicle.
func (w *RenderOpenGL) switchToVehicleCamera(veh *things.Vehicle) {
	vi := w.engine.GetViewMatrix()
	// Get vehicle state.
	centerX, centerY, centerZ := veh.GetCenter()
	center := geometry.XYZ{X: centerX, Y: centerY, Z: centerZ}
	yaw := veh.GetYaw()
	pitch := veh.GetPitch()
	roll := veh.GetRoll()
	speed := veh.GetSpeed()
	// Update camera to follow vehicle.
	// Note: We need to use a vehicle-specific spring limb config.
	// For now, we'll update the current arm to use vehicle mode.
	vi.UpdateFromVehicle(1.0/60.0, center, yaw, pitch, roll, speed, w.freeLookYaw, w.freeLookPitch, w.useFreeLook, nil)
}

// switchToFirstPersonCamera switches the view back to first-person mode.
func (w *RenderOpenGL) switchToFirstPersonCamera() {
	vi := w.engine.GetViewMatrix()
	// Switch to first-person arm.
	vi.ToggleToFirstPerson()
}
