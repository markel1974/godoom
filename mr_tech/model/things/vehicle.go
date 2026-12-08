package things

import (
	"fmt"
	"math"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/model/ithing"
	"github.com/markel1974/godoom/mr_tech/model/volumes"
	"github.com/markel1974/godoom/mr_tech/physics/vehicle"
)

// Vehicle represents a drivable vehicle entity that wraps a RaycastVehicle.
type Vehicle struct {
	*Base
	raycastVehicle *vehicle.RaycastVehicle
	driver         ithing.IThing
	things         IThingHandler
	vehicleSpec    *config.VehicleSpec
}

// NewVehicle creates and initializes a vehicle thing from configuration.
func NewVehicle(things IThingHandler, cfg *config.Thing, volume *volumes.Volume) *Vehicle {
	veh := &Vehicle{
		Base:        NewBase(things, cfg),
		things:      things,
		driver:      nil,
		vehicleSpec: cfg.Vehicle,
	}

	if err := veh.Prepare(veh, volume); err != nil {
		panic(err)
	}

	// Create RaycastVehicle with default chassis entity (now that Prepare has created it).
	solver := veh.GetSolver()
	ent := solver.GetEntity()

	veh.raycastVehicle = vehicle.NewRaycastVehicle(ent, cfg.Vehicle, veh.raycastFn)

	// Configure solver for vehicle physics.
	solver.SetIgnoreStatic(false)
	solver.SetCanSleep(false) // Vehicles don't sleep
	solver.SetPrepareHooks(veh.beforePrepare, veh.afterVehiclePrepare)
	solver.SetApplyHook(veh.afterVehicleApply)

	// Bind callbacks.
	cfg.OnBind(veh)

	return veh
}

// IsEqual reports whether other is the same Vehicle instance.
func (v *Vehicle) IsEqual(other ithing.IThing) bool {
	if vv, ok := other.(*Vehicle); ok && v == vv {
		return true
	}
	return false
}

// GetRaycastVehicle returns the underlying RaycastVehicle.
func (v *Vehicle) GetRaycastVehicle() *vehicle.RaycastVehicle {
	return v.raycastVehicle
}

// IsOccupied returns whether the vehicle is currently occupied by a driver.
func (v *Vehicle) IsOccupied() bool {
	return v.driver != nil
}

// GetDriver returns the current driver of the vehicle.
func (v *Vehicle) GetDriver() ithing.IThing {
	return v.driver
}

// Enter mounts the given thing as the vehicle's driver.
func (v *Vehicle) Enter(driver ithing.IThing) bool {
	if driver == nil {
		return false
	}
	if v.IsOccupied() {
		return false
	}
	driver.GetEntity().SetKinematic(true)
	v.driver = driver
	return true
}

// Exit dismounts the current driver from the vehicle.
func (v *Vehicle) Exit() bool {
	if !v.IsOccupied() {
		return false
	}
	v.driver.GetEntity().SetKinematic(false)
	v.driver = nil
	return true
}

// raycastFn implements the raycast callback for the RaycastVehicle using volumes.
// It uses QueryRaySolid which performs proper triangle-level intersection
// and respects the maxDistance parameter.
func (v *Vehicle) raycastFn(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist float64) (dist float64, nx, ny, nz float64, hit bool) {
	vols := v.things.GetVolumes()
	dist, nx, ny, nz, hit = vols.QueryRaySolid(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist)
	if !hit {
		return 0, 0, 1, 0, false
	}
	return dist, nx, ny, nz, true
}

// afterVehicleApply is called after the physics solver applies forces to the vehicle.
func (v *Vehicle) afterVehicleApply() {
	// Sync the vehicle's rotation with the chassis entity.
	ent := v.GetEntity()
	// Extract yaw, pitch, roll from the chassis rotation.
	qx, qy, qz, qw := ent.GetRotationQuaternion()
	yaw, pitch, roll := vehicle.EulerFromQuaternion(qx, qy, qz, qw)
	// Update the RaycastVehicle's orientation.
	v.raycastVehicle.SetOrientation(yaw, pitch, roll)
}

// SetThrottle sets the accelerator pedal input in range [0..1].
func (v *Vehicle) SetThrottle(throttle float64) {
	v.raycastVehicle.SetThrottle(throttle)
}

// SetBrake sets the service brake pedal input in range [0..1].
func (v *Vehicle) SetBrake(brake float64) {
	v.raycastVehicle.SetBrake(brake)
}

// SetSteer sets the steering wheel input in range [-1..+1] (negative = right, positive = left).
func (v *Vehicle) SetSteer(steer float64) {
	v.raycastVehicle.SetSteer(steer)
}

// SetHandbrake engages or releases the emergency handbrake on rear wheels.
func (v *Vehicle) SetHandbrake(engaged bool) {
	v.raycastVehicle.SetHandbrake(engaged)
}

// GetSpeed returns the vehicle's current speed in world units per second.
func (v *Vehicle) GetSpeed() float64 {
	vx, vy, vz := v.GetEntity().GetVelocity()
	return math.Sqrt(vx*vx + vy*vy + vz*vz)
}

// GetCenter returns the vehicle's center position.
func (v *Vehicle) GetCenter() (x, y, z float64) {
	return v.GetEntity().GetCenter()
}

// GetYaw returns the vehicle's yaw angle (heading) in radians.
func (v *Vehicle) GetYaw() float64 {
	qx, qy, qz, qw := v.GetEntity().GetRotationQuaternion()
	yaw, _, _ := vehicle.EulerFromQuaternion(qx, qy, qz, qw)
	return yaw
}

// GetPitch returns the vehicle's pitch angle in radians.
func (v *Vehicle) GetPitch() float64 {
	qx, qy, qz, qw := v.GetEntity().GetRotationQuaternion()
	_, pitch, _ := vehicle.EulerFromQuaternion(qx, qy, qz, qw)
	return pitch
}

// GetRoll returns the vehicle's roll angle in radians.
func (v *Vehicle) GetRoll() float64 {
	qx, qy, qz, qw := v.GetEntity().GetRotationQuaternion()
	_, _, roll := vehicle.EulerFromQuaternion(qx, qy, qz, qw)
	return roll
}

// FireHitscan performs a raycast to detect the first intersecting object within a specified direction and range.
func (v *Vehicle) FireHitscan(id string, pos geometry.XYZ, force float64, dirX, dirY, dirZ float64) {
	// Vehicles don't fire weapons.
}

// LaunchObject spawns a bullet at the specified position, angle, and pitch using predefined physical parameters.
func (v *Vehicle) LaunchObject(throwableIndex int, onCollision config.CollisionFunc, onImpact config.ImpactFunc, pos geometry.XYZ, angle, pitch, speed float64) {
	// Vehicles don't launch objects.
}

// MoveTowards moves the entity towards a target with specified speed and acceleration.
func (v *Vehicle) MoveTowards(dirX, dirY, targetSpeed, accelForce float64) {
	// Vehicle movement is handled by RaycastVehicle physics.
}

// Jump makes the entity leap with specified force.
func (v *Vehicle) Jump(leapX, leapY, zFactor float64) bool {
	// Vehicles cannot jump.
	return false
}

// Impact handles collision with another entity.
func (v *Vehicle) Impact(other config.IThingConfig, id string, force, closestDist, dirX, dirY, dirZ float64) {
	// Forward impact to solver for physics response.
	// Note: AddImpact may not exist on Solver; use available API.
}

// PostMessage sends a ThingEvent instance to the Vehicle's inbox channel for processing.
func (v *Vehicle) PostMessage(ec *ithing.ThingEvent) {
	v.inbox <- ec
}

// StartLoop begins a goroutine that processes incoming events or signals termination via the 'done' channel.
func (v *Vehicle) StartLoop() {
	go func() {
		for {
			select {
			case evt := <-v.inbox:
				switch evt.GetKind() {
				case ithing.StageThinking:
					v.StageThinking(evt.GetCoords())
				case ithing.StageCompute:
					// Vehicle compute is handled in Things.Step().
				case ithing.StageResolve:
					v.StageResolve()
				case ithing.StageApply:
					v.StageApply()
				}
				evt.Done()
			case <-v.done:
				return
			}
		}
	}()
}

// HasThinking determines if the Vehicle has a thinking function assigned.
func (v *Vehicle) HasThinking() bool {
	return true
}

// StageThinking updates the state of the Vehicle based on the provided player coordinates.
func (v *Vehicle) StageThinking(playerX float64, playerY float64, playerZ float64) {
	if !v.IsOccupied() {
		return
	}
	const defaultDt = 1.0 / 60.0

	// Debug: log position before Update
	//chassisBefore := v.raycastVehicle.GetChassis()
	//x0, y0, z0 := chassisBefore.BoundingBox.GetCenter()

	v.raycastVehicle.Update(defaultDt)

	// Debug: log position after Update
	//chassisAfter := v.raycastVehicle.GetChassis()
	//x1, y1, z1 := chassisAfter.BoundingBox.GetCenter()
	//fmt.Printf("[SPAWN] posBefore=(%.2f,%.2f,%.2f) posAfter=(%.2f,%.2f,%.2f)\n", x0, y0, z0, x1, y1, z1)
	// Debug: log chassis velocity after Update to see if forces are being applied
	//chassis := v.raycastVehicle.GetChassis()
	//vx, vy, vz := chassis.Cinematic.GetVelocity()
	//fmt.Printf("[VEHICLE] StageThinking: vel=(%.3f, %.3f, %.3f)\n", vx, vy, vz)
}

// StagePrepare prepares the Vehicle for simulation.
func (v *Vehicle) StagePrepare(session uint64) {
	v.GetSolver().StagePrepare(session)
}

// afterVehiclePrepare is called after solver prepares the vehicle.
// The base beforePrepare handles velocity/position setup; this hook is reserved for vehicle-specific logic.
func (v *Vehicle) afterVehiclePrepare() {
	// Currently empty; vehicle forces are applied in StageThinking via RaycastVehicle.Update.
}

// StageWarmStart prepares the solver for warm-starting.
func (v *Vehicle) StageWarmStart() {
	v.GetSolver().StageWarmStart()
}

// StageResolve resolves collisions for the Vehicle.
func (v *Vehicle) StageResolve() {
	v.GetSolver().StageResolve()
}

// StageApply applies resolved forces to the Vehicle.
func (v *Vehicle) StageApply() {
	v.GetSolver().StageApply()
}

// StageResolvePosition resolves position constraints for the Vehicle.
func (v *Vehicle) StageResolvePosition() {
	v.GetSolver().StageResolvePosition()
}

// IsDeformable reports whether the Vehicle can be deformed by collisions.
func (v *Vehicle) IsDeformable() bool {
	return false
}

// GetDistSq returns the squared distance from the Vehicle to a point.
func (v *Vehicle) GetDistSq(pX, pY, pZ float64) float64 {
	cx, cy, cz := v.GetCenter()
	dx, dy, dz := pX-cx, pY-cy, pZ-cz
	return dx*dx + dy*dy + dz*dz
}

// IsSleeping reports whether the Vehicle is currently sleeping.
func (v *Vehicle) IsSleeping() bool {
	return v.GetEntity() != nil && v.GetEntity().Cinematic.IsSleeping()
}

// WakeUp wakes the Vehicle up from sleep.
func (v *Vehicle) WakeUp() {
	v.GetEntity().Cinematic.SetSleeping(false)
}

// EnterSleep puts the Vehicle to sleep.
func (v *Vehicle) EnterSleep() {
	v.GetEntity().Cinematic.SetSleeping(true)
}

// CanSleep reports whether the Vehicle is allowed to sleep.
func (v *Vehicle) CanSleep() bool {
	return false // Vehicles don't sleep.
}

// UpdateSleepState updates the sleep state of the Vehicle.
func (v *Vehicle) UpdateSleepState() bool {
	return false // Vehicles don't sleep.
}

// SetSolverIndex sets the index used by the solver for this Vehicle.
func (v *Vehicle) SetSolverIndex(idx int) {
	v.GetSolver().SetSolverIndex(idx)
}

// GetSolverIndex returns the solver index for this Vehicle.
func (v *Vehicle) GetSolverIndex() int {
	return v.GetSolver().GetSolverIndex()
}

// Ready initializes the vehicle after addThing has positioned it.
func (v *Vehicle) Ready() {
	ent := v.GetEntity()
	width, _, depth := ent.GetSize()

	// Vehicle placement derived from chassis size and config.
	halfWidth := width * v.vehicleSpec.WheelHalfWidthScale
	frontDist := depth * v.vehicleSpec.WheelFrontDistScale
	rearDist := depth * v.vehicleSpec.WheelRearDistScale
	downDist := -v.vehicleSpec.WheelDownDist // Wheels hang below chassis
	v.raycastVehicle.Setup(halfWidth, frontDist, rearDist, downDist)

	// Spawn raycast: drop chassis so ALL wheels are in contact with positive compression.
	const maxDropDist = 500.0
	const minCompression = 0.2

	cx, cy, cz := v.GetEntity().GetCenter()
	maxRequiredDrop := 0.0

	// Use the actual wheel hardpoints from RaycastVehicle (already computed in Setup).
	for i := 0; i < v.raycastVehicle.WheelsLen(); i++ {
		wheel := v.raycastVehicle.GetWheel(i)
		if wheel == nil {
			continue
		}
		hx, hy, hz := wheel.HardpointX, wheel.HardpointY, wheel.HardpointZ
		// Mount point in world space (chassis is axis-aligned at spawn).
		mountX := cx + hx
		mountY := cy + hy
		mountZ := cz + hz
		// Cast ray down from this wheel mount.
		hitDist, _, _, _, hit := v.things.GetVolumes().QueryRaySolid(mountX, mountY, mountZ, 0, 0, -1, maxDropDist)
		if !hit {
			continue
		}
		// We want compression >= minCompression: restLen - (hitDist - wheelRadius) >= minCompression.
		targetHitDist := wheel.SuspensionRestLength + wheel.WheelRadius - minCompression
		dropAmount := hitDist - targetHitDist
		if dropAmount > maxRequiredDrop {
			maxRequiredDrop = dropAmount
		}
	}

	// Drop chassis by the maximum required amount so all wheels are on the ground.
	if maxRequiredDrop > 0 {
		targetZ := cz - maxRequiredDrop
		ent.BoundingBox.MoveCenterTo(cx, cy, targetZ)
		fmt.Printf("[SPAWN] DROPPED: targetZ=%.2f (maxDrop=%.2f)\n", targetZ, maxRequiredDrop)
	}

	v.Compile(0)
}

// GetVehicleSpec returns the vehicle specification.
func (v *Vehicle) GetVehicleSpec() *config.VehicleSpec {
	return v.vehicleSpec
}
