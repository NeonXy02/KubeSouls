<img src="web/src/assets/logo.svg" width="96" alt="">

# KubeSouls

Un gioco per imparare Kubernetes riparando un cluster vero. Sei un pod in
`Pending`, qualcosa fa cadere i workload uno dopo l'altro, e hai solo `kubectl`.

> **Usa un cluster locale o di test, non quello di produzione.** KubeSouls apre
> una shell nel browser e rompe risorse di proposito. Lo fa solo nel suo
> namespace, ma il venerdì alle 17:59 non è il momento di verificarlo.

![Una partita: la mappa, un pod corretto con vi, il premio, una busta e la collezione](docs/img/partita.gif)

- **Campagna:** 6 mondi, 30 missioni, di cui 6 boss.
- **Modalità On-Call:** turni generati, con codice condivisibile e sfida del giorno.
- **Co-op per due:** un incidente, due ruoli, due computer. Nessuno dei due può finire da solo.
- **Tutto vero:** i personaggi sono i pod del tuo cluster. Conta il risultato, non il
  comando.
- **Educato:** al massimo 2 CPU e 2 GiB, nessuna telemetria, funziona senza Internet.
- **Collezione:** 38 tra reliquie e skin, nelle buste che vinci con 3 stelle.
- **Italiano e inglese**, 30 traguardi, Codex, negozio e quattro temi.

Le decisioni sono in [DECISIONS.md](DECISIONS.md), le licenze in
[THIRD_PARTY.md](THIRD_PARTY.md). Per aggiungere una missione o un guasto c'è la
[guida](docs/scrivere-missioni.md).

## Provarlo su kind

Servono Docker, [kind](https://kind.sigs.k8s.io) 0.33 o successivo, `kubectl`,
Helm e `make`. Scarica o clona il progetto, poi lancia i comandi dalla sua
cartella. Usano un cluster dedicato e un file `.kubeconfig` creato lì: il tuo
kubeconfig non viene toccato.

`make up` costruisce le immagini, crea il cluster e installa il gioco. La prima
volta deve scaricare tutto, quindi richiede Internet e qualche minuto.

```bash
make up
```

```bash
make token
```

```bash
make play
```

Apri <http://localhost:8080> e incolla il token. Se la porta è occupata:
`make play PORT=8081`.

## Modalità On-Call

Si apre quando arrivi al mondo 3. Ogni turno combina da 1 a 4 guasti, presi da
una libreria di 22, in applicazioni scelte a caso. Hai un error budget e, dalla
difficoltà 3, qualche indizio falso: il gioco dice quanti.

Ogni turno ha un codice, per esempio `XXX-XXXXXX`. Lo stesso codice dà sempre lo
stesso turno, anche a un'altra persona, purché la libreria dei guasti sia la
stessa. Altrimenti il gioco rifiuta il codice, invece di dare un turno diverso.
La sfida del giorno è uguale per tutti e cambia a mezzanotte UTC.

## Co-op: in due sullo stesso cluster

![Il falò: la stanza in cui i due giocatori si trovano](docs/img/coop-stanza.png)

Uno **ospita** la partita sul proprio cluster, l'altro si **unisce** dal proprio
computer. Servono due installazioni della stessa versione, sulla stessa rete locale.

**Chi ospita** ferma `make play` e lancia:

```bash
make host
```

È come `make play`, e in più apre la porta 8443 alla rete locale. Il comando scrive
l'indirizzo da dare all'amico. Poi, nel gioco: **Co-op**, si sceglie un username e si
accende il falò.

**Chi si unisce** usa il gioco come sempre, con `make play`. Va in **Co-op**, poi
*Unisciti a un amico*, e scrive indirizzo, username e una password scelta da lui.

La prima volta tutti e due vedono lo stesso codice: leggetelo a voce. Se è uguale, chi
ospita fa entrare l'amico. Le volte dopo basta la password. Se il sistema chiede di
accettare connessioni in entrata per `kubectl`, chi ospita deve consentirlo.

| Ruolo | Modifica |
|---|---|
| **Dev** | Pod, Deployment, StatefulSet, Job, ConfigMap, Secret |
| **Platform** | Service, NetworkPolicy, RBAC, ServiceAccount, PVC, HPA, PodDisruptionBudget |

Tutti e due leggono tutto. Ci sono tre incidenti a fasi, e una fase si apre quando i
compiti di quella prima sono finiti:

- **Il Grande Rilascio**, difficoltà 2
- **Radio Fondale**, difficoltà 3
- **Cucina a gravità zero**, difficoltà 4

Poi ci sono i turni On-Call per due, con i loro codici, che finiscono per `-2P`.

![Una partita in due, con i compiti di ognuno e il terminale](docs/img/coop-partita.png)

- **Le ricompense vanno a tutti e due**, ognuno nel proprio salvataggio.
- **Se l'amico si disconnette** il tempo si ferma. Dopo 60 secondi chi ospita può
  aspettare, chiudere, o andare avanti da solo con i due ruoli. L'amico può rientrare.
- **Se la porta 8443 è occupata:** `make host COOP_PORT=8444`. L'indirizzo stampato
  comprende già la porta.

Che cosa può fare chi entra: lavorare nell'arena, e basta. La sua shell è in un pod a
parte, che esiste solo mentre la stanza è aperta e raggiunge solo l'API di Kubernetes.
Le password restano sul computer di chi ospita, come hash Argon2id, e la connessione
è cifrata. Chi ospita può rimuovere un amico in ogni momento.

Dai comunque l'indirizzo solo a persone di cui ti fidi, e su una rete tua. La divisione
tra ruoli è una regola del gioco, non una barriera contro chi vuole barare.

## Il terminale

`kubectl`, `cat` e `vi` colorano ciò che mostrano, con i colori del tema che indossi. In
una pipe o in un file il testo resta senza colori.

`vi` è l'unico editor, anche per `kubectl edit`. Non l'hai mai usato? Bastano quattro cose:

| Tasti | Effetto |
|---|---|
| `i` | scrivi |
| Esc | smetti di scrivere |
| `:wq` e Invio | salvi ed esci |
| `:q!` e Invio | esci senza salvare |

## Buste e collezione

![Una busta si apre, e il personaggio cambia skin](docs/img/buste.gif)

La prima volta che porti a 3 stelle una missione o un turno On-Call vinci una busta con
tre collezionabili. Sono 38: reliquie, skin per il personaggio e skin per il compagno che
gli vola accanto. Le stelle prese in tentativi diversi si sommano, e chi aveva già missioni
a 3 stelle trova le buste ad aspettarlo. Le buste non si comprano, e i collezionabili non
cambiano le regole del gioco.

Le skin si indossano dalla pagina **Collezione**. Il compagno compare sulla mappa dopo aver
preso Bit nel negozio.

Nella modalità On-Call puoi eliminare un turno completato: al suo posto ne arriva uno nuovo
della stessa difficoltà. Stelle e ricompense restano.

## Accessibilità

- **Tastiera:** frecce e Invio sulla mappa, Tab per il resto, F6 per uscire dal
  terminale e tornarci.
- **Senza colore:** ogni stato ha anche un simbolo e una descrizione.
- **Animazioni:** si fermano con un pulsante, e partono ferme se il sistema chiede
  movimento ridotto.
- **Audio:** musica a 8 bit diversa per ogni luogo, passi e suoni brevi. Non servono mai
  per giocare, e due pulsanti spengono musica e suoni separatamente.
- **Screen reader:** obiettivi raggiunti e fine della missione vengono annunciati. Il
  terminale resta la parte più difficile.

## Installarlo altrove

Le immagini devono essere disponibili ai nodi. Pubblicale nel tuo registry e
indicane il digest:

```bash
helm install kubesouls charts/kubesouls --set image.registry=registry.example.test
```

Tutte le opzioni sono in [values.yaml](charts/kubesouls/values.yaml).

### Dove è stato provato

Tutte le missioni, un turno per ogni guasto e 10 turni difficili, su arm64:

| Kubernetes | Cluster |
|---|---|
| 1.35, 1.36, 1.37 | kind |
| 1.38 | k3s (la versione candidata `v1.38.0-rc3-k3s1`) |

Su 1.35 e 1.36 la prova precede la divisione in due della NetworkPolicy di base.
Le versioni dalla 0.6.0 in poi sono state provate per intero solo su 1.37.

La co-op è stata provata tra due cluster kind sullo stesso computer, passando per il suo
indirizzo di rete. Tra due computer diversi non è ancora stata provata.

Le immagini amd64 sono state costruite e avviate in emulazione, senza una partita
intera. minikube, k3d e i cluster gestiti non sono stati provati.

## Limiti e sicurezza

- L'intero gioco resta entro **2 CPU e 2 GiB** di limits, con una
  `ResourceQuota` in entrambi i namespace.
- Il giocatore lavora con il ServiceAccount `player`, che vede solo
  `kubesouls-arena`.
- Il giocatore crea ruoli e NetworkPolicy nell'arena, ma non può toccare quote e
  policy del gioco, né aprire l'arena verso l'esterno. Lo impediscono RBAC e una
  `ValidatingAdmissionPolicy`.
- Dall'arena non si esce verso Internet, **se il CNI applica le NetworkPolicy**.
  Il gioco lo verifica all'avvio e mostra il risultato.
- La porta della co-op risponde solo con `make host`, chiede un account e, senza una
  stanza aperta, rimanda via tutti. L'interfaccia del gioco resta su `localhost`.
- La shell nella toolbox, invece, può uscire dal cluster: deve raggiungere l'API.
- L'interfaccia chiede un token e rifiuta le richieste da altri siti.

## Disinstallare

```bash
make uninstall
```

Con le impostazioni predefinite Helm elimina i due namespace, e con loro anche
i salvataggi. Con `persistence.keepOnUninstall=true` restano il namespace di
sistema e il PVC. Per eliminarli più tardi:

```bash
kubectl delete namespace kubesouls-system
```

Per eliminare il cluster kind dedicato: `make down`.

## Aggiornare

`make up` ricostruisce le immagini e aggiorna il gioco. I salvataggi restano. Poi va
rilanciato `make play`, o `make host`, perché la connessione cade insieme al vecchio pod.

Per giocare in co-op i due devono avere la stessa versione: il gioco dice chi deve aggiornare.

## Com'è organizzato

| Cartella | Contenuto |
|---|---|
| `charts/kubesouls` | il chart Helm, con le missioni, gli incidenti co-op e i guasti On-Call in YAML |
| `server` | il server in Go: motore del gioco, controlli, salvataggi, API |
| `web` | l'interfaccia in TypeScript, con Phaser e xterm.js |
| `toolbox` | l'aspetto della shell e di vi |
| `hack` | script per test, sviluppo e disegni |
| `docs` | la guida per scrivere missioni |

## Sviluppo

```bash
make test
```

```bash
make e2e
```

Per sviluppare senza toccare una partita in corso, usa un secondo cluster:
`make up CLUSTER=kubesouls-dev`. L'opzione vale per tutti i comandi.

`make e2e` gioca davvero sulla partita installata, che deve avere tutte le
missioni sbloccate: completa le missioni e compra un potenziamento. Non usarlo
sulla tua. `make e2e-shards` divide le stesse prove, più un turno On-Call per ogni guasto e
10 turni difficili, fra 5 partite temporanee
sullo stesso cluster, finisce in pochi minuti e non tocca la tua. Per averne un
numero diverso: `SHARDS=3`.

La co-op ha una prova sua, che gioca i due ruoli da due installazioni su due cluster:

```bash
make up CLUSTER=kubesouls-guest
```

```bash
make e2e-coop
```

`make test` non richiede Go: lo esegue in un container. `make e2e` prova ogni
missione sul cluster: dopo il setup i controlli falliscono, dopo la soluzione
passano, dopo il reset l'arena è vuota.

Per provare una missione senza sbloccare le precedenti, installa con
`--set unlockMissions=true`. Per provare le varianti simulate delle missioni sulle
NetworkPolicy: `--set simulateNetworkPolicy=true`.

Il file `solution.sh` serve solo ai test e non entra nel cluster.

Il formato di missioni e guasti, con un esempio completo di entrambi, è nella
[guida](docs/scrivere-missioni.md).

## Licenza

Il codice è sotto licenza [MIT](LICENSE). Librerie, strumenti e grafica di altri
autori sono elencati in [THIRD_PARTY.md](THIRD_PARTY.md) con le loro licenze.

KubeSouls è un progetto indipendente, non affiliato a Kubernetes o alla CNCF.
