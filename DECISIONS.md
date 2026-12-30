# Decisioni

## Le 5 più rischiose

1. **Una shell nel browser.** È la funzione più pericolosa. Il server non apre
   mai una shell in sé stesso: fa `exec` solo in `toolbox-0`, vincolato con
   `resourceNames`. Servono un token e un `Origin` valido. Il cookie contiene un
   valore derivato dal token, è `HttpOnly` e `SameSite=Strict`.
2. **NetworkPolicy accettate ma ignorate.** Un CNI che non le supporta non dà
   errori. All'avvio un pod dell'arena prova a raggiungere il server, cosa che la
   policy vieta. Se ci riesce, il gioco lo dichiara.
   Limite osservato su kind: un pod appena nato può uscire per circa un secondo,
   prima che il CNI applichi la policy. Il chart non può impedirlo.
3. **Reset dell'arena.** Se resta qualcosa, la missione dopo parte già rotta o
   già risolta. Il reset elenca e cancella ogni tipo che il giocatore può creare,
   e termina solo quando l'arena è vuota. Un errore è visibile, non ignorato.
4. **Verifiche intermittenti.** I pod cambiano stato di continuo. I controlli
   devono passare tutti insieme per `stableForSeconds`. Il tempo del giocatore si
   ferma quando iniziano a passare.
5. **2 CPU e 2 GiB per tutto.** Le quote stanno in un solo file, letto dal chart e
   dai test, e non sono configurabili. Ogni missione dichiara un budget, che viene
   confrontato con i manifest e con la quota.

## Altre decisioni

- **Il chart crea i due namespace.** Così le etichette Pod Security ci sono dal
  primo secondo e `helm uninstall` non lascia nulla. I dati della release Helm
  stanno nel namespace corrente, di solito `default`.
- **`helm uninstall` cancella anche i salvataggi.** È la conseguenza di "senza
  lasciare tracce". `persistence.keepOnUninstall=true` li conserva.
- **Registry predefinito `localhost`.** Le immagini non sono pubblicate. Con un
  nome su Docker Hub, un tag sbagliato potrebbe scaricare l'immagine di un estraneo.
- **Un'immagine sola per tutte le missioni.** `workload` è un piccolo server HTTP
  guidato da variabili d'ambiente. Funziona senza Internet.
- **Digest.** Le immagini di base nel Dockerfile sono fissate per digest. Quelle
  del gioco usano il tag finché sono costruite in locale, poi `image.*.digest`.
- **Controlli HTTP verso il ClusterIP.** Il giocatore può modificare i Service:
  con il nome DNS, un `ExternalName` manderebbe altrove la richiesta del server.
- **Il giocatore gestisce solo i tipi che le missioni usano.** Ogni tipo nuovo entra
  insieme al reset che lo cancella.
- **Una policy di ammissione protegge l'arena.** Dal mondo 3 il giocatore modifica
  NetworkPolicy, dal mondo 6 anche i ruoli. RBAC non sa distinguere per nome chi può
  creare un oggetto, quindi una `ValidatingAdmissionPolicy` difende gli oggetti del
  gioco e rifiuta ogni regola di uscita dall'arena. Serve Kubernetes 1.30 o successivo.
- **Varianti simulate per controllo, non per risorsa.** Se il cluster non applica le
  NetworkPolicy, o non ha una StorageClass, le risorse restano vere: il gioco calcola
  l'effetto che avrebbero (`simChecks`) e lo dichiara nella pagina.
- **Autoscaler senza metrics-server.** Le missioni sugli HPA riguardano i limiti
  minimo e massimo, che funzionano sempre. Così non serve una variante simulata.
- **`nodeSelector` compare nel boss del mondo 5.** Il mondo ha cinque competenze e
  quattro missioni.
- **Una release difettosa è un secondo Deployment nei dati.** Lo stesso nome in un file
  successivo diventa la versione dopo, con una cronologia vera per `rollout undo`.
- **La canvas mostra, la pagina comanda.** Phaser disegna mappa e scena, ma ogni
  informazione e ogni comando esistono anche come testo e pulsanti. Così il gioco
  si usa da tastiera e con uno screen reader.
- **Boss a ondate, descritti nei dati.** `spec.boss.waves` aggiunge risorse e
  controlli quando quelli precedenti passano. L'error budget cala finché resta un
  controllo fallito, e un tentativo fallito non costa nulla.
- **Missioni in ordine.** Ognuna si sblocca completando la precedente. Il blocco è
  nel server, non solo nell'interfaccia.
- **Il negozio chiude durante le missioni.** Un acquisto non può cambiare le regole
  a metà.
- **Il catalogo costa 15.000m.** È nel codice e un test ne controlla la proporzione con i premi. In vendita c'è tutto.
- **I temi si comprano uno alla volta.** Quattro da 750m, 3.000m in tutto. Cambiano
  solo i colori e la scelta resta nel browser.
- **Ricominciare non cancella indizi e tempo.** Altrimenti la stella "senza indizi" si
  otterrebbe leggendoli e ripartendo. È il vantaggio della Time Machine.
- **Traguardi anche per i vecchi salvataggi.** All'avvio il gioco assegna quelli che i
  risultati già salvati dimostrano. Gli altri dipendono da come si gioca.
- **Golden Signals misurati sulle richieste del gioco.** Sono l'unico traffico
  dell'arena. La saturazione è la quota di limits già impegnata.
- **La Diff Lens confronta con ciò che il gioco ha creato.** Mostra le modifiche del
  giocatore e non indica mai il guasto.
- **Sprite scaricati da OpenGameArt.** Il sito di Kenney rifiuta i download
  automatici. Gli stessi pacchetti CC0 sono pubblicati lì dall'autore.
- **Rigiocare paga solo le stelle nuove.** Le stelle ottenute in tentativi diversi
  si sommano. Altrimenti si accumulerebbero millicore ripetendo la prima missione.
- **La missione attiva sopravvive al riavvio del server.** Il tempo continua.
- **Go in container.** `make test` non richiede Go installato.
- **Pacchetti Alpine non fissati.** L'immagine di base lo è, i pacchetti `apk` no:
  Alpine rimuove le versioni vecchie e la build si romperebbe.
- **Modalità screen reader del terminale non attiva.** In xterm.js 6 blocca il testo
  che non arriva da tasti fisici, come la dettatura. Diventerà un'opzione nella
  fase 5, con il resto dell'accessibilità.

## Modalità On-Call

- **I guasti sono dati, come le missioni.** Ogni guasto è un file YAML con le modifiche
  (JSON Patch) a un'applicazione sana comune. Il generatore in Go li combina.
- **La matrice di compatibilità nasce da poche regole.** Ogni guasto dichiara in che
  punto ferma l'applicazione. Due guasti nello stesso punto si nasconderebbero a
  vicenda, quindi non colpiscono mai la stessa applicazione. I casi particolari sono
  elencati nei file, con il motivo. In applicazioni diverse convivono quasi tutti.
- **Al massimo un guasto simulabile per turno.** Così una sola funzione mancante del
  cluster non cambia il significato del turno, e il codice resta valido ovunque.
- **Il codice contiene un'impronta della libreria.** Con guasti diversi lo stesso seed
  darebbe un altro turno. Correggere un testo non cambia l'impronta.
- **Generatore di numeri casuali scritto nel progetto.** Sono poche righe (splitmix64).
  Quello della libreria standard potrebbe cambiare fra versioni di Go.
- **La sfida del giorno usa la data UTC.** È l'unico modo perché sia uguale per tutti.
- **Gli indizi falsi sono dichiarati.** Il gioco dice quanti sono, e il primo indizio è
  sempre vero: altrimenti Bit regalerebbe una bugia.
- **Il tempo è l'error budget.** I turni usano lo stesso meccanismo dei boss, e le abilità
  del negozio funzionano anche qui. I traguardi sui boss invece no.
- **Un turno paga come una missione del mondo con il suo numero.** Lo stesso codice paga
  una volta sola, turni nuovi pagano sempre: è così che si completa il negozio.
- **Applicazioni On-Call con strategia `Recreate`.** Un pod alla volta per ognuna, così
  anche il turno più difficile resta nella quota.
- **Le soluzioni dei guasti sono nel cluster.** Stanno nel ConfigMap `oncall`, nel
  namespace di sistema, che il giocatore non può leggere.

## Rifinitura

- **Suoni creati dal browser.** Suoni brevi con la Web Audio API, senza file e senza
  licenze in più.
- **Musica composta per il gioco, come note nel codice.** Otto brani originali: i sei
  mondi, il falò della co-op e i boss. La suona il browser, quindi niente file audio.
- **In missione resta solo l'accompagnamento, più piano.** Chi gioca sta leggendo dei log.
  La melodia torna sulla mappa. Con i boss invece c'è un brano dedicato.
- **La musica tace quando la pagina è nascosta**, e chi aveva già spento l'audio non la
  sente partire: deve accenderla.
- **I passi seguono la distanza percorsa.** Senza animazioni il personaggio non cammina,
  quindi non si sentono.
- **Audio acceso all'inizio, ma sottovoce.** Il browser lo permette solo dopo il primo
  clic o tasto. Ogni suono accompagna qualcosa che la pagina mostra già.
- **Annunci essenziali per gli screen reader.** Obiettivi, fine della missione, avvisi e
  traguardi. I cambi di stato dei pod sono solo nell'elenco: sarebbero troppi.
- **Fino a 9 missioni per mondo.** La campagna ne ha 4 più il boss, ma chi ne scrive altre
  deve poterle aggiungere senza toccare il codice.
- **Policy di base divise per direzione.** Su k3s una policy con regole Ingress ed Egress
  lascia entrare ciò che lascia uscire, e due missioni si risolvevano da sole. Con due
  policy il risultato è lo stesso su kind e su k3s.

## Grafica

- **vi è l'unico editor.** È vim, con la sintassi YAML colorata. La barra in basso ricorda
  sempre come scrivere, salvare e uscire: nessuno deve restare chiuso dentro.
- **I colori di `kubectl` vengono da kubecolor.** Esegue il vero `kubectl` e colora solo ciò
  che finisce sullo schermo: in una pipe o in un file il testo resta com'è. È un alias, e
  `command kubectl` lo salta.
- **Il terminale usa solo i 16 colori di base.** Ogni tema ridefinisce quei 16, quindi shell,
  `kubectl`, `cat` e vi cambiano insieme. xterm.js corregge i contrasti troppo bassi.
- **Logo originale.** Un falò con una spada, disegnato su una griglia di 24 per 24. Richiama il
  genere senza copiare immagini di altri giochi.
- **Bandiere disegnate come SVG.** Le emoji delle bandiere non si vedono su Windows.
- **Le icone accompagnano sempre un testo.** Per questo gli screen reader le ignorano.
- **I contatori aspettano le monete.** Il server assegna il premio subito, la pagina lo mostra
  quando monete e fiamme arrivano in alto. Con le animazioni ferme arriva tutto insieme.

## Buste e collezione

- **Le buste sono un'eccezione voluta alla regola "niente loot box".** Il contenuto è casuale,
  ma si vincono solo giocando: non si comprano, nemmeno in millicore, e non danno vantaggi.
- **Una busta per missione e una per codice On-Call.** Rigiocare lo stesso turno, di cui si
  conosce già la soluzione, non ne dà altre. I turni nuovi sì, senza limite.
- **Le stelle di tentativi diversi si sommano,** come per le ricompense. I salvataggi delle
  versioni precedenti ricevono una busta per ogni risultato che ha già 3 stelle.
- **La prima carta è sempre nuova,** finché manca qualcosa: la collezione finisce in 38 buste al
  massimo. Un doppione vale 10m, troppo poco per giocare solo per quello.
- **Il server sceglie e salva le carte in un colpo solo.** Chiudere la pagina durante
  l'animazione non fa perdere niente.
- **Cosa si indossa resta nel browser,** come i temi del negozio.
- **Disegni originali o derivati da Tiny Dungeon (CC0).** `hack/collectibles.py` rigenera
  l'immagine, e serve solo per cambiarla.
- **I turni sulla pagina On-Call stanno nel salvataggio.** Prima sparivano ricaricando.
- **Si eliminano solo i turni completati.** Sparisce la scheda, non il risultato: il codice la
  riporta, e non paga una seconda volta. Al posto della sfida del giorno non arriva niente
  fino a mezzanotte UTC.

## Co-op

- **La pagina di ognuno resta su `localhost`.** Il server dell'ospite si collega a quello
  di chi ospita, e gira stato, comandi e terminale. Così il browser non vede mai un
  certificato sconosciuto, e l'interfaccia del gioco non esce dal computer.
- **La porta è un port-forward, non un NodePort.** `make host` la apre e la chiude, e non
  serve ricreare il cluster di chi gioca già. Il prezzo è un comando in più, e che tutti gli
  ospiti arrivano dallo stesso indirizzo: i tentativi di password si contano per username.
- **Certificato autofirmato, codice a voce.** Un'autorità non esiste tra due computer di casa.
  Il codice è lento da calcolare apposta, così non si cerca un certificato che gli somigli.
- **Chi ospita approva una volta sola.** Poi basta la password. Gli account si possono rimuovere.
- **Due ServiceAccount veri nell'arena, usati per impersonazione.** I due ruoli sono RBAC, e
  l'errore `Forbidden` è quello di Kubernetes. Stanno nell'arena perché il Platform crea
  permessi solo se li ha già, e una policy protegge i loro nomi.
- **La divisione tra ruoli è una regola del gioco, il limite all'arena è una barriera.** Due
  persone che giocano insieme possono sempre aiutarsi.
- **La shell dell'ospite è un pod a parte.** Esiste solo a stanza aperta e raggiunge solo DNS e
  API. Il server può scalare solo quello.
- **Due NetworkPolicy per la shell dell'ospite.** Il DNS è del chart, gli indirizzi dell'API
  li scrive il server quando si apre una stanza. Helm rifiuta di aggiornare un campo
  scritto da altri: con una policy sola, `make up` falliva dopo la prima partita in due.
- **Quota spostata, non aumentata.** L'arena passa da 1250m e 1536Mi a 1125m e 1408Mi, e la
  differenza va al pod dell'ospite. Tutte le missioni ci stanno: lo controlla il test.
- **L'error budget parte nell'ultima fase.** Nelle prime due si impara chi fa che cosa.
- **Gli indizi sono di squadra.** Il primo costa la stella a tutti e due: chiederlo è una
  decisione da prendere insieme.
- **Niente potenziamenti del negozio che toccano l'arena.** Aiuterebbero solo se chi ospita li
  ha comprati. Quelli personali, come Alias Pack e i temi, funzionano.
- **Codici per due separati.** Finiscono per `-2P`. I codici in solitaria non sono cambiati, e un
  test confronta 500 turni con quelli della 0.7.0.
- **Messaggi rapidi, non una chat.** Mentre si gioca si parla già a voce. "Guarda questo pod"
  lo indica nella scena.
- **Le ricompense degli incidenti per due non contano per la campagna.** Mondi, stelle e
  traguardi della campagna restano da giocare da soli.
- **Senza skin l'ospite ha un altro aspetto,** altrimenti i due personaggi sarebbero uguali.
- **Il falò cresce a ogni fase.** È il logo del gioco, ed è il posto in cui ci si trova.
