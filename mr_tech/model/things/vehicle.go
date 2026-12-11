package things

import (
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
	physics     *vehicle.Vehicle
	driver      ithing.IThing
	things      IThingHandler
	vehicleSpec *config.VehicleSpec
	absEnabled  bool
	ebdEnabled  bool
}

// NewVehicle creates and initializes a vehicle thing with physics, drivetrain, steering, and solver callbacks.
func NewVehicle(things IThingHandler, cfg *config.Thing, volume *volumes.Volume) *Vehicle {
	veh := &Vehicle{
		Base:        NewBase(things, cfg),
		things:      things,
		driver:      nil,
		vehicleSpec: cfg.Vehicle,
		absEnabled:  true,
		ebdEnabled:  true,
	}

	if err := veh.Prepare(veh, volume); err != nil {
		panic(err)
	}

	// Create RaycastVehicle with default chassis entity (now that Prepare has created it).
	solver := veh.GetSolver()

	sc := veh.vehicleSpec

	eSpec := sc.Engine
	tSpec := sc.Transmission
	dSpec := sc.Differential
	ent := solver.GetEntity()
	wheels := vehicle.NewWheelsStore()
	engine := vehicle.NewEngine(eSpec.IdleRPM, eSpec.RedlineRPM, eSpec.RevLimitRPM, eSpec.BrakeCoeff, eSpec.Inertia, eSpec.MaxTorque)
	transmission := vehicle.NewTransmission(engine, tSpec.GearTopFractions, tSpec.GearTorqueMults, tSpec.GearRatios, tSpec.ReverseRatio, tSpec.FinalDrive, sc.ReverseEngageSpeed, sc.ReverseTorqueRatio, sc.MaxSpeed)
	differentials := make([]*vehicle.Differential, sc.AxleCount)
	axles := make([]*vehicle.AntiRollBar, sc.AxleCount)
	for idx := range axles {
		bias := 1.0 - dSpec.FrontBias
		lock := dSpec.RearLock
		if idx == 0 {
			bias = dSpec.FrontBias
			lock = dSpec.FrontLock
		}
		differentials[idx] = vehicle.NewDifferential(bias, lock)
		axles[idx] = vehicle.NewAntiRollBar(sc.AntiRollBarStiffness)
	}
	steer := vehicle.NewSteer(sc.MaxSteerAngle, sc.SteerSlewRate)
	veh.physics = vehicle.NewVehicle(ent, veh.raycastFn, wheels, engine, transmission, differentials, axles, steer, sc.DownforceCoeff, sc.DriveSlewRate)

	// Configure solver for vehicle physics.
	solver.SetIgnoreStatic(false)
	solver.SetCanSleep(false) // Vehicles don't sleep
	solver.SetPrepareHooks(veh.beforePrepare, veh.afterVehiclePrepare)

	// Bind callbacks.
	cfg.OnBind(veh)

	return veh
}

// Ready initializes the vehicle after addThing has positioned it.
func (v *Vehicle) Ready() {
	v.physics.Setup(v.vehicleSpec.WheelHalfWidthScale, v.vehicleSpec.WheelFrontDistScale, v.vehicleSpec.WheelRearDistScale, v.vehicleSpec.WheelDownDist)
	for _, ws := range v.vehicleSpec.Wheels {
		suspension := vehicle.NewSuspension(ws.RestLen, ws.MaxTravel, ws.Stiffness, ws.DampComp, ws.DampReb)
		brake := vehicle.NewBrake(ws.HasHandbrake, ws.BrakeBias, ws.MaxBrakeTorque)
		brake.SetABSEnabled(v.absEnabled)
		brake.SetEBDEnabled(v.ebdEnabled)
		wheel := vehicle.NewWheel(v.raycastFn, suspension, brake, ws.Radius, ws.Grip, ws.CornerStiff, ws.Axle, ws.IsFront, ws.IsSteerable, ws.IsDrive)
		v.physics.AddWheel(wheel, ws.IsFront, ws.IsLeft)
	}
	v.physics.Finalize()
	v.Compile(0)
}

// IsEqual reports whether other is the same Vehicle instance.
func (v *Vehicle) IsEqual(other ithing.IThing) bool {
	if vv, ok := other.(*Vehicle); ok && v == vv {
		return true
	}
	return false
}

// GetVehicle returns the underlying physics vehicle model.
func (v *Vehicle) GetVehicle() *vehicle.Vehicle {
	return v.physics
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

// SetThrottle sets the accelerator pedal input in range [-1..1] (negative = reverse).
func (v *Vehicle) SetThrottle(throttle float64) {
	v.physics.SetThrottle(throttle)
}

// SetBrake sets the service brake pedal input in range [0..1].
func (v *Vehicle) SetBrake(brake float64) {
	v.physics.SetBrake(brake)
}

// SetSteer sets the steering wheel input in range [-1..+1] (negative = right, positive = left).
func (v *Vehicle) SetSteer(steer float64) {
	v.physics.SetSteer(steer)
}

// SetHandbrake engages or releases the emergency handbrake on rear wheels.
func (v *Vehicle) SetHandbrake(engaged bool) {
	v.physics.SetHandbrake(engaged)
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

// Impact handles collision/hitscan impact with another entity, forwarding to Base.
func (v *Vehicle) Impact(other config.IThingConfig, id string, force, closestDist, dirX, dirY, dirZ float64) {
	v.Base.Impact(other, id, force, closestDist, dirX, dirY, dirZ)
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

	dt := v.GetEntity().GetDt()
	if dt <= 0.0 {
		dt = 1.0 / 60.0
	}
	v.physics.Update(dt)
}

// StagePrepare prepares the Vehicle for simulation.
func (v *Vehicle) StagePrepare(session uint64) {
	v.GetSolver().StagePrepare(session)
}

// afterVehiclePrepare is called after solver prepares the physics.
// The base beforePrepare handles velocity/position setup; this hook is reserved for physics-specific logic.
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

// IsDeformable reports whether the Vehicle can be deformed by collisions or impacts.
func (v *Vehicle) IsDeformable() bool {
	return v.Base.IsDeformable()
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

// GetVehicleSpec returns the vehicle specification.
func (v *Vehicle) GetVehicleSpec() *config.VehicleSpec {
	return v.vehicleSpec
}
