# mr_tech Engine (`godoom`)

> **Treat a game as source code, not as its runtime — the way a compiler treats its source files.**

🎮 **[Play Live in Browser on itch.io (WebAssembly / WebGL2)](https://itch.io)**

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
Unlike traditional retro or hybrid engines, **`mr_tech` completely discards BSP trees, PVS (Potentially Visible Sets), and static sector traversal at runtime**:
* **Unified Polygon Soup IR:** Even when ingesting BSP-based games (Quake 1/2/3, Doom 3) or 2.5D sector maps (Doom, Duke3D, Jedi Knight), the frontends strip away engine-specific spatial trees and lower all world geometry into a pure, uniform **triangle soup** (`Volume` / `Faces`).
* **100% Dynamic SAH BVH:** Visibility culling (`QueryFrustumsMask`), shadow atlas invalidation, raycasting, and physics narrow-phase queries operate exclusively on a dynamic, incrementally updated **Surface Area Heuristic (SAH) AABB tree** — enabling unrestricted real-time mesh deformation, moving brush entities, and seamless open-world streaming without precompiled visibility data.


### Physics & Spatial Partitioning 
Built entirely from scratch on the Go standard library with **zero heap allocations per frame** (`testing.AllocsPerRun == 0`):
* **Dynamic SAH AABB Tree:** Slab-allocated BVH with fat margins, lock-free concurrent read queries, multi-frustum bitmask traversal, and linear + angular Conservative Advancement CCD.
* **Cage-Based Deterministic Parallelism :** Each entity owns an isolated sensory/topological `Cage` that caches local static faces, filters concave/coplanar internal edges to eliminate ghost collisions, and isolates per-goroutine contact acquisition before deterministic ID-ordered merging.
* **6-DoF Rigid-Body Dynamics:** Full 3×3 world-space inertia tensors, energy-preserving midpoint gyroscopic integration, PGS unilateral contact/friction solver with warm-starting, and island sleeping (`CradleCache`).
* **Articulated Dynamics, Ragdolls & Dismemberment:** Hierarchical tag-driven skeletons transition in-place into 6-DoF PGS ragdoll constraints upon fatal impact, supporting per-joint stress accumulation and physical limb severing.
* **Raycast Vehicle Dynamics:** Multi-wheel suspension with asymmetric bump/rebound damping, anti-roll bars, combined longitudinal/lateral Coulomb friction circle, and aerodynamic downforce.

### Real-Time Deformable World
The engine discards static world geometry in favor of a **universal, real-time deformable physical world**:
* **Unified Deformability:** Static world architecture, dynamic doors/platforms, and animated 3D characters share the same `Volume` / `Faces` representation.
* **Conformal Adaptive Tessellation:** Ballistic and physical impacts locally subdivide triangles around the crater without creating T-junctions, incrementally updating the AABB tree, active collision edges, vertex normals/tangents, mass properties, and GPU mesh hashes.

### Entity System (Composition over Inheritance)
Entities are built using idiomatic Go composition, decoupling gameplay behavior from physics and rendering:
* **Polymorphic Core:** A central `IThing` interface encapsulate kinematics, hitscan raycasting with ray-shrinking, mesh deformation, and spatial synchronization.
* **Specialized Behaviors:** `Player` (supporting both **1st-person** and **3rd-person** modes across any loaded game), `Enemy`, `Door`, `Platform`, `Item`, `Weapon`, `Teleport` etc. segments extend cleanly.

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
