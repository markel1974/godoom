# mr_tech Engine (`godoom`)

> **Treat a game as source code, not as its runtime — the way a compiler treats its source files.**

Can a 3D game be reverse-engineered, without infringing copyright, understood as a source representation, and transformed into a sufficiently general Intermediate Representation that allows it to execute on a runtime for which it was never designed?

`mr_tech` is an experimental attempt to answer this question.

The central idea is to treat a 3D game not as a runtime to be emulated, but as a source program to be understood, translated, and executed by a different runtime. In this model, the original game engine is not the target execution environment. Instead, the game is processed through a compiler-like pipeline:

```text
                3D GAME (Assets, Maps, Entities, Scripts)
                                   │
                                   ▼
                         Reverse Engineering
                                   │
                                   ▼
             Frontends (id Tech 1–4, Build, Sith, Wolf3D)
                                   │
                                   ▼
                        Semantic Understanding
                                   │
                                   ▼
                 Unified Intermediate Representation (IR)
                                   │
                                   ▼
                    mr_tech Headless Runtime (Zero-Deps)
                 ┌─────────────────┴─────────────────┐
                 ▼                                   ▼
    Desktop OpenGL 3.3 Core               Browser WebAssembly / WebGL2
```

A bare-metal, zero-dependency 3D simulation and physics engine written in Go. Designed with a strict system-level architecture and zero-allocation hot paths, it exposes the raw mechanics of spatial partitioning, deterministic parallel physics, real-time mesh deformation, and hardware graphics pipelines without relying on external libraries or commercial abstractions.

---

## Playable Games & Frontends

Levels are not merely loaded for static visual inspection — they are **fully playable**, complete with collision handling, object interactions, doors/elevators, teleporters, enemy AI, attacks, damage, ragdolls, and real-time mesh deformation:

* **2.5D Raycasting, Sector & Portal Engines:** Wolfenstein 3D, Doom, Doom II (`WAD`), Duke Nukem 3D (`GRP`/`MAP`), Outlaws, Star Wars: Jedi Knight (`GOB`/`JKL`) — lowered via Constrained Delaunay Triangulation (CDT) with adaptive Shewchuk predicates and portal adjacency reconstruction.
* **3D BSP & Patch Engines:** Quake, Quake II, Quake III Arena (`PAK`/`PK3`/`BSP`/`MDL`/`MD2`/`MD3`) — supporting lightmaps, animated light styles, internal/external brush models, and Bezier patches.
* **Per-Pixel & Skeletal Engines:** Doom 3 (`PK4`/`PROC`/`MD5`) — supporting normal/specular maps and hierarchical bone/tag animations.
* **Procedural & Custom Formats:** Text-based planar topology DSL and automated dungeon generators.
* **Next Targets (In Progress):** Source Engine (Half-Life 2) & continuous open-world streaming (`WorldStreamer`).

---

## Architecture

The engine operates on a compiler-like pipeline, strictly decoupling asset ingestion (**Frontends**), **IR Lowering Passes** (`Compiler2d`, `Compiler3d`, `CompilerLights`), **Headless Simulation/Physics**, and **Rendering Plugins**.

### Pure Polygon Soup — Zero BSP Trees at Runtime
Unlike traditional retro or hybrid engines, ** the engine completely discards BSP trees, PVS (Potentially Visible Sets), and static sector traversal at runtime**:
* **Unified Polygon Soup IR:** Even when ingesting BSP-based games (Quake 1/2/3, Doom 3) or 2.5D sector maps (Doom, Duke3D, Jedi Knight), the frontends strip away engine-specific spatial trees and lower all world geometry into a pure, uniform **triangle soup** (`Volume` / `Faces`).
* **100% Dynamic SAH BVH:** Visibility culling, shadow atlas invalidation, raycasting, and physics narrow-phase queries operate exclusively on a dynamic, incrementally updated **Surface Area Heuristic (SAH) AABB tree** — enabling unrestricted real-time mesh deformation, moving brush entities, and seamless open-world streaming without precompiled visibility data.

### Two Lowering Paths, One IR
World geometry reaches the runtime through two distinct compiler stages, both converging on the same `Volume` / `Face` representation:

```text
 2.5D SECTOR FORMATS                        3D BRUSH/PATCH FORMATS
 (Doom WAD, Duke3D GRP/MAP, Jedi)          (Quake BSP, Doom 3 PROC, MDL)
        │                                           │
        ▼                                           │
 config.Sectors (XY polygon + floor/ceiling        │
 Z planes + per-vertex slopes)                    │
        │                                           │
        ▼                                           │
 geometry.TriangulateEdges                        │
   TraceLoops → BridgeHoles → CDT PSLG            │
   (exact Shewchuk predicates,                   │
    big.Float fallback)                          │
        │                                           │
        ▼                                           ▼
 Compiler2d.upgrade3d                     Compiler3d
   ResolveZ per vertex (slopes become       geometry.Triangulate3d
   real 3D vertices), walls truncated along      (dominant-plane projection,
   floor/ceiling intersection curves        N-gon faces, point resolution)
        │                                           │
        └───────────────────┬───────────────────────┘
                            ▼
                  volumes.Volume (closed mesh,
                  SAH AABB tree, collision solver)
                            │
                            ▼
                     CompilerLights
```

* **Sector path (`Compiler2d`):** 2.5D worlds are stored as 2D polygons with a parametric height field (base floor/ceiling Z + linear slopes). Sector contours go through full 2D constrained Delaunay triangulation; `upgrade3d` then resolves each vertex Z through the slope field and truncates walls along the intersection curves where adjacent sectors' inclined floors/ceilings meet — so slope geometry survives the 3D conversion exactly.
* **Volume path (`Compiler3d`):** formats whose frontends already emit polygonal faces (pre-fan-triangulated in the generator, or true N-gons like Duke3D quads) are lowered per-face through `Triangulate3d` with degenerate-point resolution.
* Both paths end in `CompilerLights`, which bakes lighting into the unified IR — no format-specific runtime data survives past this point.


### Physics & Spatial Partitioning

Built entirely from scratch on the Go standard library with **zero heap allocations per frame** (`testing.AllocsPerRun == 0`):
* **Dynamic SAH AABB Tree:** Slab-allocated BVH with fat margins, lock-free concurrent read queries, multi-frustum bitmask traversal, and linear + angular Conservative Advancement CCD.
* **Cage-Based Deterministic Parallelism:** Each entity owns an isolated `Cage` (see below) that caches local static faces, filters concave/coplanar internal edges to eliminate ghost collisions, and isolates per-goroutine contact acquisition before deterministic ID-ordered merging.
* **6-DoF Rigid-Body Dynamics:** Full 3×3 world-space inertia tensors, energy-preserving midpoint gyroscopic integration, PGS unilateral contact/friction solver with warm-starting, and island sleeping (`CradleCache`).
* **Deterministic Island-Parallel PGS:** Contacts are union-found into simulation islands (`buildSolverIslands`); each island's Gauss-Seidel sweeps run sequentially with a fixed iteration order, preserving per-island determinism, while islands themselves dispatch in parallel when body count and `GOMAXPROCS` thresholds are met (overridable via `SetPGSParallelMode`).
* **Fixed-Timestep Simulation:** `Engine.ComputeWithDelta` drives a fixed-dt accumulator (`DefaultFixedDt = 1/60`, `MaxSubSteps = 8`) fully decoupled from the render loop; `AlignSimulationTimebases` derives animation/texture rates from the simulation timestep so gameplay stays frame-rate independent on both desktop and WASM.
* **Articulated Dynamics, Ragdolls & Dismemberment:** Hierarchical tag-driven skeletons transition in-place into 6-DoF PGS ragdoll constraints upon fatal impact, supporting per-joint stress accumulation and physical limb severing.
* **Raycast Vehicle Dynamics:** Multi-wheel suspension with asymmetric bump/rebound damping, anti-roll bars, combined longitudinal/lateral Coulomb friction circle, and aerodynamic downforce.

### Parallel Contact Acquisition by Design

Most engines parallelize the *solve* or the *broadphase*; this engine parallelizes the hardest stage to parallelize — **contact acquisition** — without locks, without atomics in the hot path, and with results bit-identical to a single-threaded run. The design is built around one invention: the `Cage`.

Each rigid body owns a `Cage`, a per-entity acquisition context holding its swept ellipsoid, six directional buckets (walls/floor/ceiling, keyed by dominant face-normal axis), a session-stamped `seen` ID set for O(1) deduplication, its pending contact buffer, and the parallel acquisition API (`BeginAcquire(wave)` / `EndAcquire()` / `FinalizeAcquireSlots()`). The whole scheme rests on four mechanisms that compose:

1. **Read-only acquisition by construction.** During a wave, each goroutine works on its own chunk of Cages. A Cage never writes to another Cage's state while being read — the only shared reads are immutable topology (static faces, buckets). The classic "who touched whom" race simply does not exist.
2. **Deterministic ownership by ID.** Which side of a dynamic pair evaluates a contact is decided by `id < partner.id`, not by arrival order or locks. Every pair has exactly one owner, every frame, on every core count.
3. **Session-based dedup without global state.** Each Cage carries its own `seen` array stamped with an increasing wave counter, so "have I already seen partner X this step?" is a local array lookup — no global visited set, no mutex, no epoch synchronization between workers.
4. **Ordered merge after the parallel phase.** Wake requests are buffered per-worker and drained sorted by Cage ID; pending dynamic contacts are committed in Cage-ID order (`mergeWaveDynamicContacts`). Parallel work *collects*, sequential work *decides* — so the slot order entering PGS is identical to serial execution, preserving the per-island Gauss-Seidel determinism guarantee.

The coordinator gates the parallel path on body count and `GOMAXPROCS` (overridable via `SetPGSParallelMode`), so small scenes stay single-threaded with zero overhead. Combined with island-parallel PGS, the entire pipeline is parallel: **acquisition waves** (Cages) → **parallel solve** (islands) → **ordered commit**, with determinism held at every stage.

### Real-Time Deformable World
The engine discards static world geometry in favor of a **universal, real-time deformable physical world**:
* **Unified Deformability:** Static world architecture, dynamic doors/platforms, and animated 3D characters share the same `Volume` / `Faces` representation.
* **There Is No Static Geometry:** A `Volume` owns a `collisions.Solver` — a rigid body — for its faces, and even "fixed" volumes are built the same way (`NewVolumeFixed` simply wraps a dynamic volume; "static" is a convention, not a separate type). Walls and floors carry mass, centroid, and 3×3 inertia tensors recomputed by `Sync()` from their current (possibly deformed) triangles, so the PGS solver resolves a player or enemy bumping a wall with exactly the same math as two barrels colliding.
* **Conformal Adaptive Tessellation:** Ballistic and physical impacts locally subdivide triangles around the crater without creating T-junctions, incrementally updating the AABB tree, active collision edges, vertex normals/tangents, mass properties, and GPU mesh hashes.

### Entity System (Composition over Inheritance)
Entities are built using idiomatic Go composition, decoupling gameplay behavior from physics and rendering:
* **Polymorphic Core:** A central  interface encapsulate kinematics, hitscan raycasting with ray-shrinking, mesh deformation, and spatial synchronization.
* **Specialized Behaviors:** `Player` (supporting both **1st-person** and **3rd-person** modes across any loaded game), `Enemy`, `Door`, `Platform`, `Item`, `Weapon`, `Teleport` etc. segments extend cleanly.

### Gameplay Is Physics — Everything Moves by Applying Energy
Nothing in the game world ever has its velocity set directly. Player input and enemy AI are just force sources feeding the same solver that resolves collisions:

```text
 WASD input ──► Player.Move ──────────┐
                                      ├──► MoveTowards(dir, speed, accel)
 Enemy AI ────► OnThinking ──────────┘        │  deltaV = desiredV - currentV
 (chase/attack state machine)                 ▼
                                        Entity.AddForce(deltaV * accel)
                                              │
                                              ▼
                                 PGS solver (contacts, friction,
                                 gravity, step-ups) ──► real motion
```

* **Steering as forces:** `Base.MoveTowards` computes the difference between desired and actual velocity and converts it into an acceleration force — the solver, not a script, decides how that force becomes movement (`model/things/base.go`).
* **AI that shares the player's physics:** the enemy chase state machine calls the exact same `MoveTowards` the player uses, so a chasing enemy smears against walls and crates the same way a player does, and recovers by itself because the force grows with the velocity deficit.
* **Impacts as torque:** hitscan projectiles apply `AddForceAtPoint` at the impact location, generating real force + torque — bullets shove, spin, and knock back barrels and detachable limbs.
* **One solver for everyone:** player, enemies, items, weapons, and crates all flow through the same rigid bodies, islands, and warm-started PGS sweeps; an explosion-scattered enemy gets back on its feet with the player's own dynamics.

### Rendering Plugins
Headless simulation state is consumed via read-only spatial queries and monotonic epoch hashes by portable rendering backends:
* **Desktop OpenGL 3.3 Core & WebGL2 (WASM):** Triple-buffered streaming VBO/EBO/UBO/cluster-texture ring buffers with buffer orphaning, `MultiDrawElements` batching, and LRU template frame caching.
* **Modern Forward+ Pipeline:** Z-Prepass + Early-Z, Clustered Forward Lighting, 4-Cascade Sun CSM with atmospheric horizon fog, Dirty-Tile Dynamic Shadow Atlas, Half-Res SSAO, selective MSAA liquid refraction, and Karis-average pyramidal Bloom.

---

## Repository Structure

```text
mr_tech/
├── config/         # Unified configuration AST (Root, Volumes, Things, Lights, Materials)
├── generators/     # Game frontends (Doom, Wolf3D, Duke3D, Outlaws, Jedi, Quake 1/2/3, Doom 3, DSL)
├── geometry/       # Adaptive Shewchuk predicates, Constrained Delaunay Triangulation (CDT), spatial clusters
├── model/          # IR compilers (Compiler2d/3d/Lights), headless simulation loop, deformable volumes, streaming
├── physics/        # Zero-dependency physics engine (aabb, collisions, rigid_body, articulated_dynamics, vehicle)
└── textures/       # Palette, mipmap, and procedural texture management
renderers/
└── open_gl/        # Portable Desktop OpenGL 3.3 Core & Browser WebGL2 rendering plugin
```

---

## Testing & Verification

Run the full suite of deterministic physics, geometry, deformation, and zero-allocation regression tests:

```bash
go test ./...
```

---

## Design Philosophy

This project acts as an explicit study of compiler architecture, applied mathematics, physics simulation, and graphics internals. It avoids the "black-box" nature of modern 3D frameworks, offering granular, deterministic control over memory, concurrency, spatial structures, and the rendering pipeline.

* [Play Live on itch.io](https://markel1974.itch.io/godoom)
**[Click here to watch the video](https://www.youtube.com/watch?v=t4Mag_FCjLc)**


---

### `mr_tech` — 3D games as source code

<!-- Keep your existing screenshot gallery links below -->
