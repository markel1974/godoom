package common_test

import (
	"testing"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/generators/common"
	"github.com/markel1974/godoom/mr_tech/geometry"
)

// TestVehicleTransformation demonstrates transforming a medikit into a vehicle for testing.
func TestVehicleTransformation(t *testing.T) {
	t.Run("Medikit as Item", func(t *testing.T) {
		// Original medikit configuration.
		pos := geometry.XYZ{X: 120, Y: 0, Z: 20}
		itemCfg := config.NewConfigItem("medikit", pos, 0, 10, 0)
		itemCfg.Radius = 16
		itemCfg.Height = 16
		itemCfg.GForce = 9.8 * 50

		if itemCfg.Kind != config.ThingItemDef {
			t.Errorf("Expected ThingItemDef, got %v", itemCfg.Kind)
		}

		// Create the item.
		item := common.NewItemFromConfig(itemCfg)
		if item == nil {
			t.Fatal("Failed to create item")
		}

		t.Logf("Medikit created: ID=%s, Kind=%v, Mass=%f", item.Id, item.Kind, item.Mass)
	})

	t.Run("Medikit as Vehicle", func(t *testing.T) {
		// Transform the medikit into a vehicle.
		pos := geometry.XYZ{X: 120, Y: 0, Z: 20}
		vehCfg := config.NewConfigVehicle("medikit_vehicle", pos, 0, 1500.0)

		if vehCfg.Kind != config.ThingVehicleDef {
			t.Errorf("Expected ThingVehicleDef, got %v", vehCfg.Kind)
		}

		if vehCfg.Vehicle == nil {
			t.Fatal("Vehicle spec is nil")
		}

		// Create the vehicle.
		veh := common.NewVehicleFromConfig(vehCfg)
		if veh == nil {
			t.Fatal("Failed to create vehicle")
		}

		t.Logf("Vehicle created: ID=%s, Kind=%v, Mass=%f", veh.Id, veh.Kind, veh.Mass)
		t.Logf("Vehicle spec: WheelRadius=%f, MaxEngineTorque=%f", vehCfg.Vehicle.Wheels[0].Radius, vehCfg.Vehicle.MaxEngineTorque)
	})

	t.Run("Compare medikit and vehicle configs", func(t *testing.T) {
		pos := geometry.XYZ{X: 120, Y: 0, Z: 20}

		// Medikit config.
		itemCfg := config.NewConfigItem("medikit", pos, 0, 10, 0)
		itemCfg.Radius = 16
		itemCfg.Height = 16
		itemCfg.GForce = 9.8 * 50

		// Vehicle config.
		vehCfg := config.NewConfigVehicle("medikit_vehicle", pos, 0, 1500.0)

		// Both should be at the same position.
		if itemCfg.Position != vehCfg.Position {
			t.Errorf("Positions differ: item=%+v, vehicle=%+v", itemCfg.Position, vehCfg.Position)
		}

		// Vehicle should have different mass and kind.
		if itemCfg.Kind == vehCfg.Kind {
			t.Errorf("Kinds should differ: item=%v, vehicle=%v", itemCfg.Kind, vehCfg.Kind)
		}

		if itemCfg.Mass == vehCfg.Mass {
			t.Errorf("Masses should differ: item=%f, vehicle=%f", itemCfg.Mass, vehCfg.Mass)
		}

		t.Logf("Medikit: Kind=%v, Mass=%f", itemCfg.Kind, itemCfg.Mass)
		t.Logf("Vehicle: Kind=%v, Mass=%f", vehCfg.Kind, vehCfg.Mass)
	})
}
