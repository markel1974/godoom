# Example: Transforming Quake2 Medikit into a Driveable Vehicle

This example demonstrates how to transform a Quake2 medikit into a driveable vehicle for testing purposes.

## Overview

The vehicle system in Godoom uses a raycast-based physics simulation with:
- **RaycastVehicle**: Core physics simulation with 4 wheels, suspension, and steering
- **Vehicle thing**: Integration with the Things system for collision and rendering
- **Configuration**: Simple config helpers to spawn vehicles in levels

## Quick Start

### 1. Create a Vehicle Configuration

```go
import (
    "github.com/markel1974/godoom/mr_tech/config"
    "github.com/markel1974/godoom/mr_tech/geometry"
)

// Create a vehicle at position (120, 0, 20) with mass 1500 kg
pos := geometry.XYZ{X: 120, Y: 0, Z: 20}
vehCfg := config.NewConfigVehicle("my_vehicle", pos, 0.0, 1500.0)
```

### 2. Customize Vehicle Specifications (Optional)

```go
// Override defaults if needed
vehCfg.Vehicle.MaxEngineTorque = 5000.0  // More power
vehCfg.Vehicle.MaxBrakeTorque = 8000.0   // Stronger brakes
vehCfg.Vehicle.MaxSteerAngle = 0.8       // Sharper steering
vehCfg.Vehicle.FrictionSlip = 3.0        // Better grip

// Per-wheel settings (index order: FL, FR, RL, RR)
for _, w := range vehCfg.Vehicle.Wheels {
    w.Radius = 0.4    // Larger wheels
    w.Grip = 120.0    // More tire friction
    w.Stiffness = 400 // Firmer suspension
}
```

### 3. Create the Vehicle Thing

```go
import (
    "github.com/markel1974/godoom/mr_tech/generators/common"
)

veh := common.NewVehicleFromConfig(vehCfg)
```

### 4. Add to Level

```go
import (
    "github.com/markel1974/godoom/mr_tech/config"
)

things := []*config.Thing{
    vehCfg,
    // ... other things
}

root := config.NewConfigRoot(calibration, sectors, player, things, scale, texH)
```

## Complete Example

Here's a complete example showing how to replace a medikit with a vehicle:

```go
package main

import (
    "github.com/markel1974/godoom/mr_tech/config"
    "github.com/markel1974/godoom/mr_tech/geometry"
    "github.com/markel1974/godoom/mr_tech/generators/common"
)

func setupLevel() {
    // Original medikit (removed):
    // itemCfg := config.NewConfigItem("medikit", geometry.XYZ{X: 120, Y: 0, Z: 20}, 0, 10, 0)
    
    // Transformed into a vehicle:
    pos := geometry.XYZ{X: 120, Y: 0, Z: 20}
    vehCfg := config.NewConfigVehicle("medikit_vehicle", pos, 0.0, 1500.0)
    
    // Create the vehicle with callbacks
    veh := common.NewVehicleFromConfig(vehCfg)
    
    // AddWheel to your level's things list
    things := []*config.Thing{
        vehCfg,
        // ... other things in your level
    }
    
    // Create root config
    root := config.NewConfigRoot(calibration, sectors, player, things, scale, texH)
    
    // Setup engine with root
    // engine.Setup(root)
}
```

## Vehicle Specifications

The `VehicleSpec` struct (see `mr_tech/config/config_vehichle.go`) contains the
chassis-level handling parameters:

| Field | Default | Description |
|-------|---------|-------------|
| `MaxEngineTorque` | 120000.0 | Peak engine torque (N·m) |
| `MaxBrakeTorque` | 350000.0 | Peak braking torque (N·m) |
| `MaxSpeed` | 5000.0 | Speed cap |
| `MaxSteerAngle` | ~0.57 | Maximum steering angle (radians) |
| `FrictionSlip` | 2.0 | Tire friction coefficient |
| `AntiRollBarStiffness` | 8000.0 | Anti-roll bar stiffness |
| `DownforceCoeff` | 0.25 | Aerodynamic downforce coefficient |

Each wheel is configured through a `WheelSpec` in `VehicleSpec.Wheels`
(index order: front-left, front-right, rear-left, rear-right):

| Field | Default | Description |
|-------|---------|-------------|
| `Radius` | 2.5 | Wheel radius |
| `RestLen` | 4.5 | Suspension rest length |
| `MaxTravel` | 5.0 | Suspension travel |
| `Stiffness` | 32000 | Suspension spring stiffness |
| `DampComp` | 2800 | Compression damping |
| `DampReb` | 4200 | Rebound damping |
| `Grip` | 100.0 | Tire friction |
| `CornerStiff` | 500.0 | Cornering stiffness |
| `BrakeBias` | 0.5 | Front/rear brake distribution |
| `IsSteerable` | varies | Whether the wheel steers |
| `IsDrive` | varies | Whether the wheel is driven |

## Driving Controls

Once in the vehicle, the player can control it using:
- **Throttle**: Accelerate forward
- **Brake**: Brake/reverse
- **Steer**: Turn left/right
- **Handbrake**: Emergency brake

The vehicle physics are updated in `Things.Compute()` before collision resolution, ensuring proper integration with the world.

## Testing

Run the vehicle transformation test:

```bash
go test -v ./mr_tech/generators/common -run TestVehicleTransformation
```

## Integration with Things System

The vehicle integrates seamlessly with the Things system:

1. **Spawning**: Created via `Things.create()` factory when config kind is `ThingVehicleDef`
2. **Physics**: Updated in `Things.Compute()` before `coordinator.Step()`
3. **Collisions**: Handled by the collision coordinator with other things
4. **Rendering**: Uses the vehicle's 3D model (if configured)

## Future Enhancements

- **Enter/Exit**: Trigger-based entry/exit system
- **Camera**: Switch to `CameraModeVehicle` with `SpringLimb.UpdateFromVehicle`
- **HUD**: Display speed, RPM, etc.
- **Multiplayer**: Network synchronization for vehicle state

## Notes

- Vehicles use the same collision system as other things
- The raycast vehicle simulation is deterministic
- Vehicles can interact with other vehicles and ragdolls
- Physics timestep is fixed at 1/60 second for consistency