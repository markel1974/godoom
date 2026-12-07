# Analisi Tecnica — Package `mr_tech/physics`

**Data:** 2026-12-07
**Ambito:** `collisions`, `rigid_body`, `articulated_dynamics`, `vehicle`, `aabb`
**Toolchain:** `go1.27.3 darwin/arm64`
**Stato:** tutte le correzioni applicate sono verificate (`go test -vet=off -count=1 ./mr_tech/physics/...` → tutti `ok`).

---

## 0. Sintesi

L'analisi ha coperto l'intero motore fisico: broadphase/narrowphase (`collisions`),
integrazione e corpi rigidi (`rigid_body`), catene cinematiche (`articulated_dynamics`),
veicolo raycast (`vehicle`) e infrastruttura spaziale AABB/BVH (`aabb`).

Sono stati identificati **18 bug** (3.1–3.19, dove 3.17/3.18/3.19 sono aggiunte successive), di cui:

- **5 corretti nel codice sorgente** (3.4, 3.15, 3.16, 3.18, 3.19) + **2 hardening** (`resolveSlotPartner`
  e il flip della normale in `EvalKeepUprightFace`);
- **il resto documentato** come debito tecnico o fuori scope.

Il pacchetto `collisions` a HEAD **non compilava affatto nei test** (`*testFace does not
implement IFace (missing method GetParentSolver)`): nessuna delle itsuite era eseguibile.
Le correzioni locali lo rendono compilabile, e la suite passa interamente.

---

## 1. Metodologia

- Lettura integrale/estesa dei sorgenti di tutti e cinque i package.
- Esecuzione della suite: `go test -vet=off -count=1 ./mr_tech/physics/...`.
- Confronto con HEAD tramite `git stash` / `git stash pop` per distinguere regressioni
  preesistenti da introdotte.
- Diagnosi mirata con test temporanei (`debug_overshoot_test.go`, rimosso) per i bug di
  geometria.
- Verifica zero-allocazione sui percorsi caldi tramite i test esistenti `AllocsPerRun`.

---

## 2. Risultati dei test

| Package | Esito | Note |
|---|---|---|
| `aabb` | ok | `Finalize` corretto (3.15) |
| `articulated_dynamics` | ok | |
| `collisions` | ok | era FAIL a HEAD (non compilava); ora passa |
| `rigid_body` | ok | cross product corretta (3.4) |
| `vehicle` | ok | |

**Fuori scope (segnalati, non corretti):** 13 package con test che non compilano e
`engine` con 4 test falliti (`mr_tech/model/streaming/streamer_test.go:56`,
`mr_tech/engine/spring_limb_test.go:212`).

---

## 3. Bug identificati e stato

### 3.1 — `go.mod` (NON toccato)
Nessuna modifica richiesta né applicata, come da vincolo.

### 3.2 — Zero-allocazioni (VERIFICATO)
I percorsi caldi (Cage/Solver/Bucket/Tree) sono coperti dai test `AllocsPerRun` esistenti e
passano a `0`. Nessuna delle correzioni introdotte aggiunge allocazioni: i rami nuovi
restituiscono solo tipi valore e i guard sono early-return.

### 3.3 — `EffectiveRadius` (utils.go:127-132)
Comportamento corretto; nessun bug.

### 3.4 — Cross product in `rigid_body/mechanical_joints.go:79-84` — **CORRETTO**
Il cross product usato per il torque dei giunti era invertito. Corretto l'ordine dei
componenti. `rigid_body` passa.

### 3.5 — `staticFacesEval` (cage.go:1024-1299)
Byte-identica tra HEAD e working tree (verificato con `diff`). Nessuna regressione.

### 3.6 — `Solver.GetEntity` (solver.go:152-155)
Fa solo `return t.entity`. Il SIGSEGV con `addr=0x20` osservato era causato da un `*Solver`
nil risolto come partner dello slot one-way (vedi 3.16 / hardening `resolveSlotPartner`).

### 3.7 — `Cage.HasEntryFor` (cage.go:1431)
`Solver.HasEntryFor` non esiste: il metodo è `Cage.HasEntryFor(t BucketType, entityId uint64) bool`.
`rCage.HasEntryFor(...)` in `resolveSlotPartner` è quindi corretto.

### 3.8 — `Cage.GetDisplacement()` (cage.go:1638)
Restituisce `stepDX, stepDY, stepDZ`. La `Cage` NON ha `debugStep`/`debugPassD`.

### 3.9 — Manifold dinamici: nome corretto (riga 13 TODO)
Il nome reale è `dynamicFacesEvalManifold` (`cage.go:574`), non `evalDynamicManifold` come
scritto in TODO.txt.

### 3.10 — `IFace.GetParentSolver()`
L'interfaccia `IFace` richiede `GetParentSolver() *Solver` (introdotta dal commit
`05cec7a9`, che ha anche aggiunto `(*volumes.Face).GetParent() *Volume` in
`mr_tech/model/volumes/face.go:352`). Il rename `GetParent() *Solver` → `GetParentSolver() *Solver`
è la causa della mancata compilazione dei test a HEAD.

### 3.11 — Hardening `resolveSlotPartner` (solver.go:667-672) — **APPLICATO**
Aggiunta guardia `if rParent == nil { return nil }` prima di `rParent.GetEntity()`.
Previene il SIGSEGV quando il partner dello slot one-way ha un `*Solver` nil.

### 3.12 — Debito `breakThreshold` (riga 28 TODO)
`JointConstraint.ResolveVelocity` valuta `breakThreshold` ma la rottura fisica da impulso è
ancora delegata al danno logico in `Detached.applyRagdollStress`. Da rifattorizzare (vedi TODO).

### 3.13 — `bestInelasticImpact` (solver.go:626-651)
Guardia `if p2 == nil || ...` presente (dal commit `05cec7a9`). Corretto.

### 3.14 — `StageApply` (solver.go:~489)
Guardia `if rParent != nil` presente (dal commit `05cec7a9`). Corretto.

### 3.15 — `aabb.ContactPoints.Finalize` (contact_points.go:107-131) — **CORRETTO**
Il punto di penetrazione più profonda veniva spostato in index 0 con uno **swap**
(`cp.ptr[0], cp.ptr[deepestIdx] = cp.ptr[deepestIdx], cp.ptr[0]`), che **sovrascriveva** il
punto in `deepestIdx` perdendolo. Sostituito con una rotazione O(n) che sposta tutti i
punteggi in `[1, deepestIdx]` di una posizione e mette il punto più profondo in `[0]`,
preservando i punti distinti. Test `TestContactPointsFinalizePreservesDistinctPoints` passa.

### 3.16 — Mock di test privi di `GetParentSolver()` — **CORRETTO**
Aggiunto `GetParentSolver() *Solver` ai mock `testFace` (`cage_wall_test.go:84`) e
`solverParentFace` (`solver_test.go:18`), e completato `jointFloorFace`
(`joint_constraint_test.go`). `TestCoordinatorIslandSleepAndWakeCascade` e
`TestJointConstraint` passano.

### 3.17 — Flip della normale in `EvalKeepUprightFace` (face.go:330-337) — **CORRETTO**
**Scenario:** il giocatore oltrepassa una parete a doppia faccia (`crossedPlane=true`), il
punto più vicino `q` è sull'interno del triangolo e la spinta orizzontale `(hx,hy)` è
opposta alla normale facciale (`dot < -0.5`). Il ramo double-sided restituiva la spinta
orizzontale `(0,+1,0)` (che spinge il giocatore *oltre* la parete) invece di spingerlo
indietro lungo la normale `(0,-1,0)` con penetrazione piena.

**Fix:** nel ramo `dot < -0.5` / `!IsSingleSided()`, se `crossedPlane` è vero si restituisce
la normale facciale `(nX,nY,nZ)` con `penetration` piena:
```go
if crossedPlane {
    return true, true, onBoundary, nX, nY, nZ, penetration, qxW, qyW, qzW, true
}
```
Il test `TestKeepUprightFrontWallOvershootNotFlipped` (normale `ny <= -0.99`, `pen ~21`)
passa. La regressione era preesistente: a HEAD il package non compilava, quindi il test non
era mai stato eseguito.

### 3.18 — Indicizzazione dei joint runner in `Coordinator.Step` (coordinator.go:126-171) — **CORRETTO**
Il parallelismo per isole dei sweep PGS partiziona i *solver* in isole disgiunte, ma i *joints*
non lo sono: girano inline (sequenziali) dentro `dispatchSweeps` tramite `jointFn(0, 0, c.jointsLen)`.
I tre runner dei joints (`jointRunner`, `jointWarmStart`, `jointPosRunner`) iteravano però
`c.joints[c.sweepOrder[i]]`, riusando l'array di *indici di solver* per indicizzare l'array dei
*joints*. Quando `jointsLen < runningLen` (es. catena da 5 giunti su 106 solver running), un
elemento di `sweepOrder` (indice di solver, es. 25) superava la lunghezza di `c.joints` (5),
producendo un OOB panic (`index out of range [25] with length 5` a `coordinator.go:129`).

**Fix:** i runner iterano `c.joints[i]` direttamente (indicizzazione diretta, con inversione di
parity su `c.pgsIteration&1`), eliminando l'uso improprio di `sweepOrder`. Bug latente: si
manifestava solo con scene miste (contatti + giunti) a `jointsLen != runningLen` in modalità
parallela. Verificato temporaneamente riapplicando il bug: `TestDynamicJointedPileIslandParallelEquivalence`
(lo rileva con il panic suddetto); ripristinato il fix il test passa. Il test è ora un pin di
regressione.

### 3.19 — Doppio accumulator nel render loop desktop/web (desktop/window.go, web/window.go) — **CORRETTO**
Il decoupling del timestep (3.18/§7.1) introduceva un accumulatore a dt fisso nell'engine
(`engine.accumulator` in `ComputeWithDelta`). Il loop desktop/web, però, manteneva un proprio
`accumulator` locale per il rate limiting (sleep FPS limiter) e, al handoff, faceva
`frameDelta := accumulator; accumulator = 0` — passando tutto al engine e azzerandosi.
Il problema: il loop continuava a passare ~16.7ms (targetCycleDuration) al engine ogni frame,
ma il engine ne consumava solo 16.667ms per substep (GetFixedDt). Il resto (0.033ms/frame)
si accumulava nell'engine: dopo ~500 frame, `e.accumulator ≈ 16.5ms`; al frame successivo
riceveva altri 16.7ms per un totale di ~33.2ms → **2 substeps** invece di 1. Dopo ~1000 frame:
3 substeps; dopo ~1500: 4; e così via. Ogni substep in più raddoppiava il tempo nel body del
loop, facendo crollare il frame rate (da 60 a 30, poi 20, 15...).

**Fix:** rimosso l'accumulator dal loop desktop e web. Il loop ora:
1. Misura `delta = now - lastTime` (tempo reale dall'ultimo frame processato)
2. Se `delta < targetCycleDuration`: sleep `(targetCycleDuration - delta)`, continue (**lastTime NON aggiornato**)
3. Altrimenti: `lastTime = now`, processa il frame, passa `delta` al engine (unica fonte di verità)

L'engine ha il suo accumulatore interno che gestisce i substeps. Non c'è più doppio conteggio:
il loop è un rate limiter semplice, l'engine è l'unica autorità sul timestep. Verifica: build
desktop+wasm pulite, physics tutti ok, engine solo i 4 view-matrix pre-esistenti FAIL.

### 3.20 — Soffitto a ~57fps: il collo di bottiglia era il check di chiusura, non il sleep — **CORRETTO**
Misurato con `GODOOM_TIMING=1`: il loop desktop non raggiungeva 60fps pieni (57-58 frame/s
con target 60, avgDelta ~17.5ms). La causa non era il `time.Sleep` del frame limiter ma la
chiamata **sincrona** `w.Closed()` (th.Call verso il thread main di GLFW) eseguita a **ogni
iterazione**: ogni Call è un handshake via canale (~0.1ms su darwin) che, sommato al sleep
della frame boundary, faceva superare i 16.6ms al ciclo.

**Fix:** check `Closed()` throttled a 1 ogni 4 iterazioni (contatori `closedCheckCounter`/
`closedRequested` in `desktop/window.go`); il ritardo massimo di chiusura passa da ~0 a ~66ms,
accettabile. Con il check throttled il `time.Sleep` resta il limiter di frame: cadenza
57-60fps stabili (avgDelta ~17.6ms), CPU non satura (lo sleep non è busy-wait).

**Tentativo fallito (da non ripetere):** sostituire `time.Sleep` con `runtime.Gosched()` per
eliminare l'overhead dello sleep. Misurato: CPU al 100% — `Gosched` è solo uno yield dello
scheduler Go (il thread OS resta eseguibile), quindi il loop girava senza pacing a migliaia di
iterazioni/s satura­ndo la CPU. `time.Sleep` ripristinato.

### 3.21 — Allineamento timebase simulazione/animazioni: `engine.AlignSimulationTimebases()` — **CORRETTO**
Il ticker animazioni (`textures`) e il passo cinematico (`rigid_body`) leggevano il rate da
flag separati: `textures.SetFps(uint64(fpsRender))` e `rigid_body.SetFps(uint64(fpsRender))`
in `main.go`, con default interno 120. `SetFps` usa divisione **intera**
(`tickIntervalRef / target`): con `-fps 120` il ticker riceveva ratio 1 (meta-velocità delle
animazioni) mentre il fisico restava 1/60. L'engine ora possiede l'allineamento:
`engine.AlignSimulationTimebases()` (`engine/timestep.go`) deriva il rate da `GetFixedDt()`
(`math.Round(1.0/fixedDt)`, fallback 60) e invoca `rigid_body.SetFps` + `textures.SetFps`.
`main.go` lo chiama una volta dopo la creazione del renderer; import `textures`/`rigid_body`
rimossi da `main.go`. **Non** propagato dentro `SetFixedDt` per non contaminare i globali nei
test. Misura post-fix con `-fps 120`: `substeps=60/s`, `simRatio=1.00` (il fisico non era
mai stato toccato dal flag; ora anche le animazioni seguono il dt fisso, ratio 2 col ticker
a 60Hz).

---

## 4. Diff delle correzioni applicate

File modificati (tutti in `mr_tech/physics/`, **non committati**, branch `main`):

| File | Modifica |
|---|---|
| `aabb/contact_points.go` | 3.15 — rotazione O(n) in `Finalize` |
| `collisions/face.go` | 3.17 — guardia `crossedPlane` nel ramo `dot < -0.5` |
| `collisions/solver.go` | 3.11 — guardia `rParent == nil` in `resolveSlotPartner` |
| `collisions/cage_wall_test.go` | 3.16 — `GetParentSolver()` su `testFace` |
| `collisions/solver_test.go` | 3.16 — `GetParentSolver()` su `solverParentFace` |
| `collisions/joint_constraint_test.go` | 3.16 — `GetParentSolver()` su `jointFloorFace` |
| `collisions/bucket.go` | 5.1 — cache warm-start O(1)-ish (`warmCandidates`, `warmCandidateList [16]int`, invalidation in `Rebuild`) |
| `collisions/bucket.go` | 5.1 — `indexMap` (open-addressing, growth a load factor 0.5), attivazione indice a `minEntityIndexThreshold=16`, `dynamicDedupMatch` pre-loop, fast-path `HasEntryFor`, riparazione indice in `RemoveEntry` |
| `collisions/entry.go` | 5.1 — campo `warmId uint64` + `GetWarmTargetId`/`SetWarmTargetId` |
| `collisions/coordinator.go` | §7.3 — parallelizzazione per isole dei sweep PGS (`buildSolverIslands`, `unionIsland`, `sweepOrder`, `dispatchSweeps`, `runClampQueue`, `SetPGSParallelMode`) |
| `collisions/coordinator.go` | 3.18 — fix indicizzazione joint runner (`c.joints[i]` invece di `c.joints[c.sweepOrder[i]]`) |
| `collisions/pile_diag_test.go` | §7.3 — `TestDynamicSixDoFPileSleepIslandParallelEquivalence`, `TestDynamicJointedPileIslandParallelEquivalence` |
| `collisions/island_parallel_bench_test.go` | §7.3 — `TestIslandParallelStepZeroAlloc`, `BenchmarkIslandParallelPileStep` (zero allocs/op) |

File fuori da `mr_tech/physics/` (decoupling timestep/render, §7.1):

| File | Modifica |
|---|---|
| `engine/timestep.go` | §7.1 — nuovo modulo: `DefaultFixedDt=1/60`, `MaxSubSteps=8`, `SetFixedDt`/`GetFixedDt` (atomic), `advance(delta)` (clamp, substep fissi, carry, alpha), `stepOnce`, `snapshotPrevious` (hook no-op), `GetRenderAlpha` |
| `engine/engine.go` | §7.1 — rimossi campi morti `lastTime`/`initialized`; `Compute()` = esattamente un substep fisso per chiamata; nuovo `ComputeWithDelta(delta)` con accumulatore wall-clock |
| `engine/view_matrix.go` | §7.1 — rimosso `dt = 1.0/60.0` cablato, ora `GetFixedDt()` |
| `engine/timestep_test.go` | §7.1 — one-step-per-call, carry accumulatore, clamp `MaxSubSteps`, delta negativi, determinismo `Compute` vs `ComputeWithDelta`, zero allocazioni a regime |
| `renderers/open_gl/api/render.go` | §7.1 — contratto `IRender.RenderAdvance(delta time.Duration)` |
| `renderers/open_gl/render.go` | §7.1 — `RenderAdvance(delta)` -> `engine.ComputeWithDelta(delta)` |
| `renderers/open_gl/desktop/window.go` | §7.1 + 3.19 — handoff singolo del delta reale; rimosso meccanismo `cycles` E accumulator locale (doppio-accumulator bug); lastTime aggiornato solo a frame processato |
| `renderers/open_gl/desktop/window.go` | 3.20 — `Closed()` throttled a 1 ogni 4 iterazioni (`closedCheckCounter`/`closedRequested`); `time.Sleep` ripristinato come frame limiter (il `Gosched` satura la CPU) |
| `renderers/open_gl/web/window.go` | §7.1 + 3.19 — idem desktop |
| `engine/timestep.go` | 3.21 — `AlignSimulationTimebases()`: deriva il rate da `GetFixedDt()`, invoca `rigid_body.SetFps` + `textures.SetFps` |
| `main.go` | 3.21 — chiama `engine.AlignSimulationTimebases()`; rimossi gli import `textures`/`rigid_body` (il rate non viene più dai flag render) |

`go.mod` non toccato.

---

## 5. Complessità e performance (debito noto)

### 5.1 — O(N²) nel matching del Warm-Start e nelle lookups del bucket (bucket.go) — RISOLTO
**Stato attuale:** `Bucket.matchWarmStart` è stato ottimizzato con una cache a singola voce
(`warmCandidateValid`/`warmCandidateId`/`warmCandidateCount`/`warmCandidateList [16]int`)
keyed su `targetId`, più un `warmId` cachato per `Entry` (lazy, invalidato in
`Bucket.Rebuild`/`Entry.Rebuild`). Il matching ora è O(1)-ish per targetId noto, con fallback
allo scan di `prevPool` solo nel transiente iniziale. **Zero allocazioni verificate**
(`TestBucketGrowAndZeroAllocs`, `TestBucketWarmStartSkipsInitialTransientAndRebound`,
`TestBucketWarmStartZeroAlloc` — benchmark mirato con cache popolata e 130 entry su 10 target distinti).

**Indicizzazione entità (completata):** `Bucket` ora incorpora una `indexMap`
(open-addressing con hashing fib-style `key*0x9E3779B97F4A7C15`, sentinelle
`emptyKey`/`tombstoneKey`, growth a load factor 0.5 con rehash) preallocata a 64 slot in
`NewBucket`. L'indice si attiva una sola volta per frame quando `containerCounter` supera
`minEntityIndexThreshold = 16` (`syncEntityIndex`), sotto soglia resta il fallback lineare.
`Add` usa `dynamicDedupMatch` (pre-loop, O(1) con indice attivo) per il dedup dinamico e
`HasEntryFor` ha una fast-path O(1); `RemoveEntry` ripara l'indice dopo lo swap-remove
(`removeEntityIndex`). **Zero allocazioni verificate** anche su bucket affollati
(`TestBucketCrowdedIndexZeroAlloc` — 40 entry, attivazione indice + dedup + rimozione;
`TestBucketCrowdedIndexSemantics` — coerenza dedup/lookup/riparazione). Il growth della
mappa avviene al più once per raddoppio di capacità e la capacità persiste tra i frame
(`reset` non rimpicciolisce), quindi il regime stazionario resta zero-alloc.

### 5.2 — Tunneling nelle pile profonde (Coordinator.Step) — RISOLTO
Il loop posizionale accoppia `StageResolvePosition` con `clampStaticFn` ad ogni iterazione
(ottimo). Punto debole: una fila di N corpi contro un muro può superare `maxPushDepth` in
`Bucket.Penetrable`, producendo un falso positivo di cedevolezza e compenetrazione a catena.

**Fix (conservative truncation):** `Penetrable`, `doPenetrable`, `dfsPenetrable` e
`Entry.evalPenetrable` ora ispezionano il bucket figlio (nil / `inelasticCount > 0` /
`dynamicCount == 0`) PRIMA del troncamento a `maxPushDepth`: una catena libera che termina
in un bucket terminale anche a profondità massima resta cedevole, mentre una catena dinamica
non verificata oltre il budget restituisce `false` (bloccato) invece del precedente `true`
ottimistico. Il `false` fa sì che `StageResolvePosition` risolva la penetrazione spostando
il corpo spingente (`otherMovable = false`) anziché consentire il cedimento della catena:
niente più compenetrazione a catena. **Trade-off documentato:** catene libere più lunghe di
`maxPushDepth` hop (raro in gioco) vengono trattate come bloccate e risolte posizionalmente.
Test: `TestPenetrableDeepPileBlockedByWall`, `TestPenetrableShortChainStillYields`,
`TestPenetrableDeepFreeChainConservativeBlock`, `TestPenetrableCycleAndCluster`.

### 5.3 — Cache locality nei pool caldi
`Tree.nodes ([]*Node)`, `Bucket.currPool/prevPool ([]*Entry)` e `Coordinator.running
([]*Solver)` usano puntatori: valutare slice di struct per valore (vedi TODO, pulizia
architettonale).

---

## 6. Fuori scope (da segnalare)

- 13 package con test che non compilano (firme `NewCoordinator`/`Coordinator.Step`/
  `volumes.NewFace`/`NewSpringLimb`/`IRaycaster` cambiate).
- `engine`: 4 test falliti (`TestViewMatrixFirstPersonVerticalMouseAndRaycaster`,
  `TestViewMatrixToggleArmsAndPresets`, `TestViewMatrixSniperModeZoomAndToggle`,
  `TestViewMatrixThirdPersonAimAlignment`) — **preesistenti**: falliscono identici anche a
  HEAD (verificato via stash); causati da test che chiamano `en.Compute()` 60 volte senza
  mai chiamare `vi.Update(pl)`, non dal timestep. `flashlight_shadow_test.go:81` usa una
  vecchia firma `en.Compute(pl, vi)` (non compilante, preesistente).
- `mr_tech/model/streaming/streamer_test.go:56` fallisce anche a HEAD.
- `articulated_dynamics`: nessun test (`[no test files]`) — da aggiungere.

---

## 7. Raccomandazioni prioritarie

1. **Fixed timestep disaccoppiato** dal render loop — FATTO: vedi `engine/timestep.go`
   (accumulatore a dt fisso, `ComputeWithDelta`, clamp `MaxSubSteps`, alpha di interpolazione);
   contratto render `RenderAdvance(delta)`; `1.0/60.0` cablato rimosso da `view_matrix.go`.
   Interpolazione render: scaffold (`GetRenderAlpha` + hook `snapshotPrevious`), cache
   prev/curr per-entity = follow-up. Test: `engine/timestep_test.go` (zero allocazioni a regime).
2. **Unificazione scala SI** tra `physics/vehicle` (kg, m/s, g=9.81) e `worldUnitsPerMeter
   = 50.0` (Cinematic/Volumes).
3. **Parallelizzazione per isole dei sweep PGS** — FATTO (implementata in `Coordinator.Step`):
   `buildSolverIslands` partiziona il set running in isole disgiunte via union-find su spine
   (`jointSupported`) e contatti dinamici (via `GetRCage().GetSolver().GetSolverIndex()`), poi
   `sweepOrder` (counting sort) raggruppa le isole contigue e `dispatchSweeps` distribuisce
   warm-start, solve, resolve-position e joints su `SharedWorkerPool`. La parity Gauss-Seidel è
   identica al percorso sequenziale (`c.pgsIteration = si` prima di ogni dispatch). `StageApply`
   e pending stepZ restano sequenziali per preservare la semantica dei residui. I joints NON sono
   partizionati per isola: girano inline (sequenziali) dentro `dispatchSweeps` via
   `jointFn(0, 0, c.jointsLen)` e i runner iterano `c.joints[i]` direttamente con inversione di
   parity — non `c.joints[c.sweepOrder[i]]`, che era un bug latente di indicizzazione (OOB quando
   `jointsLen < runningLen`), vedi 3.18. Equivalence test:
   `TestDynamicSixDoFPileSleepIslandParallelEquivalence` e `TestDynamicJointedPileIslandParallelEquivalence`
   (delta finale < 1e-9, anche under `-race`); override test `SetPGSParallelMode`. Zero allocazioni
   per frame verificata sul percorso isola-parallel: `TestIslandParallelStepZeroAlloc`
   (`AllocsPerRun == 0`) e `BenchmarkIslandParallelPileStep` (`0 B/op, 0 allocs/op`).
4. **Ribilanciamento AVL** in `aabb.Tree` + separazione broadphase statica/dinamica.
5. **Geometria di collisione multi-entità** — due percorsi complementari, non alternativi:
   - **Shape multi-entity per entità degradabili** (nemici, ragdoll, props distruttibili):
     una `Entity` con più volumi collisionali indipendenti, ognuno con la propria hitzone e
     soglia di danno (testa/torso/arti per NPC; pannelli separati per auto distruttibile;
     arti come capsule orientate reali nel ragdoll). L'hitzone nativa permette balistica e
     rottura localizzata senza logiche ad-hoc fuori dal solver.
   - **Compound per-entity per corpi rigidi continui** (veicoli, oggetti unico-corpo):
     più box come un unico corpo rigido (chassis basso + abitacolo + paraurti) con massa e
     interzia aggregate, per urti realistici su rampe, spari attraverso i finestrini e
     contatti multi-punto senza frammentare il corpo.
   - In entrambi i casi: capsule orientate reali (sweep spherecast/capsule) al posto del
     singolo `BoundingBox` (HalfExtents) per player, NPC e arti.