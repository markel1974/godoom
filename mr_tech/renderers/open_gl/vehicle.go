package open_gl

import (
	"fmt"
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

// RenderEnterVehicle handles the V key press to enter the nearest vehicle.
func (w *RenderOpenGL) RenderEnterVehicle() {
	fmt.Println("DEBUG: RenderEnterVehicle called")
	en := w.engine
	// Get player position.
	player := en.GetPlayer()
	px, py, pz := player.GetEntity().GetCenter()
	// Create a search box around the player (2 unit radius).
	searchRadius := 100.0
	searchBox := aabb.NewAABB()
	searchBox.Rebuild(px-searchRadius, py-searchRadius, pz-searchRadius, px+searchRadius, py+searchRadius, pz+searchRadius)
	// Wrap the search box to implement aabb.IObject.
	searchBoxWrapper := &aabbWrapper{box: searchBox}
	// Find the nearest vehicle to the player.
	var nearestVehicle *things.Vehicle
	var nearestDist = math.MaxFloat64
	// Query for overlapping things.
	th := en.GetThings()
	foundVehicles := 0
	th.QueryOverlaps(searchBoxWrapper, func(object aabb.IObject) bool {
		// Check if this object is a vehicle.
		if veh, ok := object.(*things.Vehicle); ok {
			foundVehicles++
			if veh == nil || !veh.IsActive() {
				return false
			}

			// Calculate distance from player to vehicle.
			dist := w.calculateDistanceToVehicle(veh)
			if dist < nearestDist {
				nearestDist = dist
				nearestVehicle = veh
			}
		}
		return false
	})

	if foundVehicles > 0 {
		fmt.Printf("DEBUG: found %d vehicles in search box\n", foundVehicles)
	}

	if nearestVehicle != nil {
		// Enter the vehicle (pass player as driver).
		if nearestVehicle.Enter(player) {
			// Update vehicle state.
			w.currentVehicle = nearestVehicle
			w.freeLookYaw = 0
			w.freeLookPitch = 0
			w.useFreeLook = false

			// Set the vehicle in the ViewMatrix so it follows the vehicle.
			vi := en.GetViewMatrix()
			if vi != nil {
				vi.SetVehicle(nearestVehicle)
			}

			// Switch camera to vehicle mode.
			w.switchToVehicleCamera(nearestVehicle)
		}
	}
}

// RenderExitVehicle handles the B key press to exit the current vehicle.
func (w *RenderOpenGL) RenderExitVehicle() {
	en := w.engine
	if en == nil {
		return
	}

	// Check if player is in a vehicle.
	th := en.GetThings()
	if th == nil {
		return
	}

	var currentVehicle *things.Vehicle
	for _, veh := range th.GetVehicles() {
		if veh == nil || !veh.IsOccupied() {
			continue
		}
		currentVehicle = veh
		break
	}

	if currentVehicle != nil {
		// Exit the vehicle.
		if currentVehicle.Exit() {
			// Reset vehicle state.
			w.currentVehicle = nil
			w.useFreeLook = false

			// Clear the vehicle in the ViewMatrix so it follows the player again.
			vi := en.GetViewMatrix()
			if vi != nil {
				vi.SetVehicle(nil)
			}

			// Switch camera back to first-person mode.
			w.switchToFirstPersonCamera()
		}
	}
}

// switchToVehicleCamera switches the view to follow the given vehicle.
func (w *RenderOpenGL) switchToVehicleCamera(veh *things.Vehicle) {
	en := w.engine
	if en == nil {
		return
	}

	vi := en.GetViewMatrix()
	if vi == nil {
		return
	}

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
	en := w.engine
	if en == nil {
		return
	}

	vi := en.GetViewMatrix()
	if vi == nil {
		return
	}

	// Switch to first-person arm.
	vi.ToggleToFirstPerson()
}

// calculateDistanceToVehicle calculates the squared distance from the player to a vehicle.
func (w *RenderOpenGL) calculateDistanceToVehicle(veh *things.Vehicle) float64 {
	en := w.engine
	if en == nil {
		return math.MaxFloat64
	}

	player := en.GetPlayer()
	if player == nil {
		return math.MaxFloat64
	}

	// Get player's AABB centroid.
	playerAABB := player.GetLocation()
	if playerAABB == nil {
		return math.MaxFloat64
	}
	aabb := playerAABB.GetAABB()
	if aabb == nil {
		return math.MaxFloat64
	}
	px, py, pz := aabb.GetCentroid()

	// Get vehicle's center position.
	vx, vy, vz := veh.GetCenter()

	dx := px - vx
	dy := py - vy
	dz := pz - vz

	return dx*dx + dy*dy + dz*dz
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
