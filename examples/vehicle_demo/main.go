// This example demonstrates how to transform a Quake2 medikit into a driveable vehicle.
//
// Run with:
//   go run ./examples/vehicle_demo
//
// Note: This is a standalone example for documentation purposes.
// In a real game, you would integrate this into your level loading system.

package main

import (
	"fmt"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
	"github.com/markel1974/godoom/mr_tech/generators/common"
)

func main() {
	fmt.Println("=== Quake2 Medikit to Vehicle Transformation Demo ===")
	fmt.Println()

	// Step 1: Define the position where the medikit was
	pos := geometry.XYZ{X: 120, Y: 0, Z: 20}

	// Step 2: Create the vehicle configuration (replacing the medikit)
	fmt.Println("Creating vehicle configuration...")
	vehCfg := config.NewConfigVehicle("medikit_vehicle", pos, 0.0, 1500.0)

	// Step 3: Customize vehicle specs (optional)
	fmt.Println("Customizing vehicle specifications...")
	vehCfg.Vehicle.WheelRadius = 0.4        // Larger wheels for better handling
	vehCfg.Vehicle.MaxEngineForce = 5000.0  // More power
	vehCfg.Vehicle.MaxSteerAngle = 0.8      // Sharper steering
	vehCfg.Vehicle.FrictionSlip = 3.0       // Better grip

	// Step 4: Create the vehicle thing
	fmt.Println("Creating vehicle thing...")
	veh := common.NewVehicleFromConfig(vehCfg)

	// Step 5: Display the result
	fmt.Println()
	fmt.Println("=== Vehicle Created ===")
	fmt.Printf("ID: %s\n", veh.Id)
	fmt.Printf("Kind: %v\n", veh.Kind)
	fmt.Printf("Mass: %.1f kg\n", veh.Mass)
	fmt.Printf("Position: (%.1f, %.1f, %.1f)\n", veh.Position.X, veh.Position.Y, veh.Position.Z)
	fmt.Println()
	fmt.Println("Vehicle Specifications:")
	fmt.Printf("  Wheel Radius: %.2f\n", vehCfg.Vehicle.WheelRadius)
	fmt.Printf("  Wheel Width: %.2f\n", vehCfg.Vehicle.WheelWidth)
	fmt.Printf("  Suspension Rest: %.2f\n", vehCfg.Vehicle.SuspensionRest)
	fmt.Printf("  Suspension Stiff: %.1f\n", vehCfg.Vehicle.SuspensionStiff)
	fmt.Printf("  Max Engine Force: %.1f\n", vehCfg.Vehicle.MaxEngineForce)
	fmt.Printf("  Max Steer Angle: %.2f rad\n", vehCfg.Vehicle.MaxSteerAngle)
	fmt.Printf("  Friction Slip: %.1f\n", vehCfg.Vehicle.FrictionSlip)
	fmt.Println()

	// Step 6: Show how it would be added to a level
	fmt.Println("=== Level Integration Example ===")
	fmt.Println()
	fmt.Println("things := []*config.Thing{")
	fmt.Printf("    vehCfg,  // Your vehicle\n")
	fmt.Println("    // ... other things in your level")
	fmt.Println("}")
	fmt.Println()
	fmt.Println("root := config.NewConfigRoot(calibration, sectors, player, things, scale, texH)")
	fmt.Println("engine.Setup(root)")
	fmt.Println()

	fmt.Println("=== Transformation Complete! ===")
	fmt.Println()
	fmt.Println("The medikit has been successfully transformed into a driveable vehicle.")
	fmt.Println("In the game, the player can now:")
	fmt.Println("  - Approach the vehicle")
	fmt.Println("  - Enter the vehicle (future: trigger-based entry)")
	fmt.Println("  - Drive using throttle, brake, and steering controls")
	fmt.Println("  - Exit the vehicle (future: trigger-based exit)")
}