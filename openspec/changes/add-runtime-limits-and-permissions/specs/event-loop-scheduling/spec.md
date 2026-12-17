# Spec Delta

## Purpose

Ordenar y planificar timers y microtasks de forma determinista y con recursos proporcionales al número de tareas vivas, sin goroutine por timer.

## ADDED Requirements

### Requirement: Deterministic timer order
Los timers con el mismo vencimiento SHALL ejecutarse en el orden en que se crearon. Un timer con vencimiento anterior SHALL ejecutarse antes que otro posterior, independientemente del orden de creación.

#### Scenario: Igual vencimiento
- **WHEN** se ejecutan `setTimeout(()=>console.log("a"),0); setTimeout(()=>console.log("b"),0); setTimeout(()=>console.log("c"),0)`
- **THEN** la salida es `a`, `b`, `c`

#### Scenario: Vencimientos distintos
- **WHEN** `setTimeout(()=>log("late"),20)` se crea antes que `setTimeout(()=>log("early"),5)`
- **THEN** imprime `early` y luego `late`

### Requirement: Timer cancellation and intervals
`clearTimeout`/`clearInterval` SHALL impedir la ejecución futura del timer, incluso desde el callback de otro timer con el mismo vencimiento. Un intervalo SHALL reprogramarse sin acumular deriva por el tiempo de su callback.

#### Scenario: Cancelación cruzada
- **WHEN** el callback de un timer cancela otro con el mismo vencimiento aún no ejecutado
- **THEN** el timer cancelado no se ejecuta

### Requirement: No per-timer goroutines
La planificación de `setTimeout`, `setInterval` y `dou.sleep` SHALL no crear una goroutine ni un canal por timer; el número de goroutines del runtime SHALL NOT crecer con el número de timers vivos.

#### Scenario: Muchos timers
- **WHEN** se crean 100000 timers a 60 s y se cancelan
- **THEN** el número de goroutines del proceso se mantiene constante durante la prueba

### Requirement: Microtask order preserved
Las microtasks SHALL ejecutarse en orden FIFO, incluidas las encoladas durante el drenado, antes de cualquier timer o tarea de host posterior.

#### Scenario: Encolado durante el drenado
- **WHEN** una microtask encola otra y hay un timer de 0 ms pendiente
- **THEN** ambas microtasks se ejecutan antes del timer
