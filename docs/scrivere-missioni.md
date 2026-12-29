# Scrivere missioni e guasti

Le missioni sono file YAML. Per aggiungerne una non serve ricompilare il server:
basta reinstallare il chart. Qui ne costruiamo una da zero, poi un guasto per la
modalità On-Call.

Lavora su un cluster di sviluppo, così non tocchi la tua partita:

```bash
make up CLUSTER=kubesouls-dev
```

## La prima missione

Una missione è una cartella in `charts/kubesouls/missions/`. Il nome della
cartella è l'ID, e comincia con il numero del mondo:

```
charts/kubesouls/missions/w1-m5-silent-choir/
├── mission.yaml        testi, controlli, indizi
├── manifests/choir.yaml  quello che il gioco crea, già rotto
└── solution.sh         la soluzione, usata solo dai test
```

### 1. Il manifest

`manifests/choir.yaml` crea un coro che non si sveglia: `STARTUP_SECONDS` è
troppo alto.

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: choir
spec:
  replicas: 1
  strategy: { type: Recreate }
  selector:
    matchLabels: { app: choir }
  template:
    metadata:
      labels: { app: choir }
    spec:
      terminationGracePeriodSeconds: 1
      containers:
        - name: app
          image: ${WORKLOAD_IMAGE}
          imagePullPolicy: IfNotPresent
          env:
            - { name: STARTUP_SECONDS, value: "86400" }
          readinessProbe:
            httpGet: { path: /healthz, port: 8080 }
            periodSeconds: 2
```

- Non scrivere il namespace: tutto finisce nell'arena.
- Usa solo l'immagine `${WORKLOAD_IMAGE}`, che è già nel cluster. In un tag
  sbagliato apposta puoi usare `${WORKLOAD_REPO}` e `${WORKLOAD_TAG}`.
- Un container senza risorse riceve 25m e 32Mi di richiesta, 100m e 64Mi di limite.
- Puoi creare Pod, Service, ConfigMap, Secret, PersistentVolumeClaim,
  ServiceAccount, Deployment, StatefulSet, Job, CronJob,
  HorizontalPodAutoscaler, PodDisruptionBudget, NetworkPolicy, Role e
  RoleBinding. Il resto viene rifiutato.

L'immagine contiene un solo programma, che si comporta come serve alla missione:

| Comando o variabile | Effetto |
|---|---|
| `serve`, o niente | Risponde 200 su `/` e `/healthz`, porta 8080 |
| `task` | Lavora per `TASK_SECONDS` secondi e finisce, per i Job |
| `PORT` | Cambia la porta |
| `MESSAGE` | Il testo della risposta |
| `REQUIRE_FILE` | Un file che deve esistere all'avvio |
| `STARTUP_SECONDS` | Per quanti secondi `/healthz` risponde 503 |
| `MEMORY_MIB` | Quanta memoria occupa |
| `UPSTREAM` | Un URL da chiamare a ogni richiesta: se non risponde, 502 |
| `DATA_DIR` | Una cartella in cui deve poter scrivere |

### 2. La missione

`mission.yaml`:

```yaml
apiVersion: kubesouls/v1
kind: Mission
metadata:
  id: w1-m5-silent-choir
  world: 1
spec:
  mode: live
  difficulty: 2
  skills: [probes, env]
  estimatedMinutes: 5
  budget:
    limits: { cpu: 100m, memory: 64Mi }
  title:
    it: "Il coro muto"
    en: "The Silent Choir"
  briefing:
    it: "Il `choir` è sul palco da ore e non canta. Il pubblico rumoreggia. Portalo a 1 copia pronta."
    en: "The `choir` has been on stage for hours and does not sing. The audience is restless. Get it to 1 ready copy."
  setup: [manifests/choir.yaml]
  checks:
    - { type: podsReady, selector: "app=choir", min: 1 }
  stableForSeconds: 3
  hints:
    - it: "Il pod è vivo, ma dice di non essere pronto."
      en: "The pod is alive, but it says that it is not ready."
    - it: "Guarda le variabili del container con `kubectl describe pod -l app=choir`."
      en: "Look at the variables of the container with `kubectl describe pod -l app=choir`."
    - it: "Togli `STARTUP_SECONDS` con `kubectl set env deployment/choir STARTUP_SECONDS-`."
      en: "Remove `STARTUP_SECONDS` with `kubectl set env deployment/choir STARTUP_SECONDS-`."
  debrief:
    cause:
      it: "`STARTUP_SECONDS` chiedeva un giorno intero di riscaldamento."
      en: "`STARTUP_SECONDS` asked for a whole day of warm-up."
    fix:
      it: "La readiness probe tiene il pod fuori dal traffico finché non risponde 200. Senza l'attesa risponde subito."
      en: "The readiness probe keeps the pod out of the traffic until it answers 200. Without the wait it answers at once."
    command: "kubectl set env deployment/NAME VARIABLE-"
  solution: solution.sh
  docs: https://kubernetes.io/docs/tasks/configure-pod-container/configure-liveness-readiness-startup-probes/
```

`budget` è la somma dei limiti di tutto ciò che crei. Deve bastare per i tuoi
manifest e stare nella quota dell'arena, 1125m di CPU e 1408Mi di memoria. Se non
torna, il test fallisce.

### 3. La soluzione

`solution.sh` gira nella toolbox, con i permessi del giocatore:

```sh
#!/bin/sh
set -eu
kubectl set env deployment/choir STARTUP_SECONDS-
```

### 4. La prova

Prima il formato e i limiti, senza cluster:

```bash
make test
```

Poi la missione vera, su una partita di sviluppo con tutto sbloccato:

```bash
KUBECONFIG=.kubeconfig-kubesouls-dev helm upgrade --install kubesouls charts/kubesouls --set unlockMissions=true --wait
```

```bash
ONLY=w1-m5 CLUSTER=kubesouls-dev hack/e2e.sh
```

Il test verifica che i controlli falliscano dopo il setup, passino dopo la
soluzione, e che l'arena resti vuota.

## I controlli

I controlli guardano il cluster, mai il comando digitato. Qualunque soluzione
valida deve passare: prova anche a ripararla in un altro modo.

| Tipo | Campi | Passa quando |
|---|---|---|
| `podsReady` | `selector`, `min` | Almeno `min` pod sono pronti |
| `rolloutComplete` | `deployment`, `min` | Gira solo l'ultima versione, con almeno `min` copie |
| `endpointsReady` | `service`, `min` | Il Service ha almeno `min` endpoint pronti |
| `serviceRoutes` | `service`, `selector`, `targetPort`, `min` | Il Service manda il traffico ad almeno `min` pod con quelle label. `targetPort` è facoltativo |
| `httpGet` | `service`, `port`, `expectStatus`, `path` | Il Service risponde con quel codice. `path` è facoltativo |
| `jobComplete` | `selector` | Almeno un Job è finito bene |
| `claimBound` | `claim` | Il PVC ha il suo volume |
| `disruptionsAllowed` | `pdb`, `min` | Il PodDisruptionBudget lascia sfrattare almeno `min` pod |
| `accessAllowed` | `serviceAccount`, `verb`, `resource`, `allowed` | RBAC risponde `allowed` |
| `claimBindable` | `claim` | Simulato: il PVC otterrebbe un volume |
| `policyAllows` | `from`, `to`, `port` | Simulato: le NetworkPolicy permettono quel traffico |

Se la missione ha bisogno di una StorageClass, del metrics-server o di un CNI che
applica le NetworkPolicy, scrivilo in `requires` e aggiungi `simChecks`. Il gioco
li usa dove la funzione manca, e lo dice al giocatore. Un esempio è
`w3-m4-closed-bridge`.

## I boss

L'ID contiene `-boss-` e la missione ha una sezione `boss`: l'error budget in
secondi e le ondate. La prima ondata è la missione stessa. Ogni ondata successiva
ha `setup` e `checks` propri, e arriva quando tutti i controlli precedenti passano.
Un esempio è `w3-boss-it-was-dns`.

## Gli incidenti per due

Un incidente co-op è una missione come le altre, in `charts/kubesouls/coop/`. L'ID
comincia con `coop-`, e al posto di `setup`, `checks`, `hints` e `solution` c'è la
sezione `coop`:

```yaml
  coop:
    errorBudgetSeconds: 480   # parte nell'ultima fase
    phases:
      - title: { it: "Prima dell'apertura", en: "Before the Opening" }
        setup: [manifests/phase-1.yaml]
        tasks:
          - id: open-the-catalog
            role: dev
            title: { it: "Fai partire `catalog`", en: "Get `catalog` started" }
            checks:
              - { type: httpGet, service: catalog, port: 80, expectStatus: 200 }
            hints:
              - it: "Il pod aspetta una chiave che non c'è."
                en: "The pod waits for a key that is not there."
            solution: solutions/open-the-catalog.sh
          - id: open-the-door
            role: platform
            # come sopra
    goal:
      title: { it: "`storefront` risponde 200 per 30 secondi", en: "`storefront` answers 200 for 30 seconds" }
      checks:
        - { type: httpGet, service: storefront, port: 80, expectStatus: 200 }
      stableForSeconds: 30
```

- **Ogni fase ha almeno un compito per ruolo.** Il test lo verifica.
- **Dev** modifica Pod, Deployment, StatefulSet, Job, ConfigMap e Secret. **Platform**
  modifica Service, NetworkPolicy, RBAC, ServiceAccount, PVC, HPA e PodDisruptionBudget.
- **Un compito si risolve con gli oggetti del suo ruolo**, e non con quelli dell'altro. Per
  controllare un Service usa `serviceRoutes`: `endpointsReady` passerebbe anche se il Dev
  cambiasse le label dei pod.
- **Il `setup` di una fase può sostituire oggetti delle fasi prima.** Per simulare un rilascio
  sbagliato metti l'annotazione `kubesouls.io/release` sul Deployment: diventa una
  nuova revisione, e `kubectl rollout undo` funziona.
- **L'obiettivo comune** si controlla nell'ultima fase, insieme ai suoi compiti.

La prova vera richiede due installazioni, la seconda su `kubesouls-guest`:

```bash
hack/e2e-coop.py --only big-release
```

Un guasto On-Call entra anche nei turni per due se ha `role: dev` o `role: platform`. Se la
soluzione normale tocca anche gli oggetti dell'altro ruolo, `duo` ne dà una per la coppia:
`solve` è del ruolo del guasto, `then` dell'altro. Un esempio è `missing-service-account`.

## Regole di stile

- Un solo concetto nuovo per missione. I boss combinano concetti già visti.
- Briefing di 3 frasi al massimo: cosa succede, chi si lamenta, l'obiettivo. Mai la causa.
- Gli indizi vanno dal vago all'esplicito. L'ultimo può contenere il comando.
- Scrivi tutto in italiano e in inglese. L'umorismo non deve nascondere l'informazione.
- Una missione normale dura 3-8 minuti, un boss 10-15.
- Nodi, etcd e control plane non si toccano mai.

Una missione in più cambia l'economia del gioco: i premi aumentano e il catalogo
del negozio no. Se la missione entra nella campagna, rivedi i prezzi. Il test in
`server/internal/shop` controlla la proporzione.

## Un guasto per la modalità On-Call

Un guasto è un solo file in `charts/kubesouls/oncall/faults/`, con lo stesso nome
dell'ID. Rompe una copia dell'applicazione sana di `oncall/app.yaml`, un Service e
un Deployment con il nome `${APP}`. Questo è `sleepy-start.yaml`:

```yaml
apiVersion: kubesouls/v1
kind: Fault
id: sleepy-start
stage: ready
area: config
inject:
  deployment:
    - { op: add, path: "/spec/template/spec/containers/0/env/-", value: { name: STARTUP_SECONDS, value: "86400" } }
solve: |
  kubectl set env deployment/${APP} STARTUP_SECONDS-
hints:
  - it: "`${APP}` è sveglio, ma chiede ancora cinque minuti."
    en: "`${APP}` is awake, but it asks for five more minutes."
  - it: "Guarda le variabili di `${APP}`: una gli fa aspettare un giorno."
    en: "Look at the variables of `${APP}`: one makes it wait for a day."
debrief:
  cause:
    it: "`STARTUP_SECONDS` chiedeva un giorno intero di riscaldamento."
    en: "`STARTUP_SECONDS` asked for a whole day of warm-up."
  fix:
    it: "La readiness probe tiene il pod fuori dal Service finché non risponde 200."
    en: "The readiness probe keeps the pod out of the Service until it answers 200."
  command: "kubectl set env deployment/NAME VARIABLE-"
docs: https://kubernetes.io/docs/concepts/workloads/pods/probes/
```

- `inject` contiene operazioni JSON Patch per `deployment`, `service` o `database`,
  e in `objects` altri manifest da creare. Con `database: true` accanto
  all'applicazione c'è anche `${APP}-db`.
- Il gioco controlla sempre che il Service risponda 200. Aggiungi `checks` solo se
  il guasto non si vede da lì.
- `stage` dice dove si ferma l'applicazione: `create`, `schedule`, `start`, `crash`,
  `ready`, `network`, `access` o `disruption`. Due guasti con lo stesso `stage` non
  colpiscono mai la stessa applicazione, perché uno nasconderebbe l'altro.
- Se due guasti di `stage` diversi si disturbano lo stesso, elenca il secondo in
  `conflicts` e scrivi perché. Se il guasto non convive con nessuno, usa `alone`.
- Gli indizi sono due. Il primo può uscire come indizio falso in un turno dove il
  guasto non c'è, quindi non deve promettere troppo.

La matrice di compatibilità che ne risulta:

```bash
hack/go.sh run ./cmd/oncall -matrix it
```

`make test` genera 200 seed per ogni difficoltà. Per risolvere davvero ogni guasto
su kind, più 10 turni difficili:

```bash
ONLY=oncall- make e2e-shards CLUSTER=kubesouls-dev
```

Un guasto nuovo cambia tutti i codici: quelli vecchi vengono rifiutati, invece di
dare un turno diverso.

## I formati completi

- [Schema delle missioni](../server/internal/mission/mission.schema.json)
- [Schema dei guasti](../server/internal/oncall/fault.schema.json)

A gioco avviato sono anche su `/schema/mission.schema.json` e
`/schema/fault.schema.json`.
