# Materiale di terze parti

Licenze lette dai file di ogni progetto il 28 dicembre 2026. Le icone
sono state aggiunte il 29 dicembre. Non ci sono icone di Kubernetes né file audio, e il
logo con il falò è stato disegnato per questo gioco.

## Sprite

| Pacchetto | Autore | Licenza | Origine |
|---|---|---|---|
| Tiny Town 1.1 | Kenney (kenney.nl) | CC0 | <https://opengameart.org/content/tiny-town> |
| Tiny Dungeon 1.0 | Kenney (kenney.nl) | CC0 | <https://opengameart.org/content/tiny-dungeon> |

Alcune skin di `web/src/assets/collectibles.png` derivano da Tiny Dungeon. Gli altri collezionabili e il logo sono originali.

## Frontend, incluso nell'immagine `server`

| Pacchetto | Versione | Licenza |
|---|---|---|
| @xterm/xterm | 6.0.0 | MIT |
| @xterm/addon-fit | 0.11.0 | MIT |
| phaser | 4.3.0 | MIT |
| pixelarticons | 2.4.2 | MIT |

Usati solo per la build: vite 8.4.6 (MIT) e typescript 7.1.2 (Apache-2.0).

## Moduli Go compilati nel server

| Modulo | Versione | Licenza |
|---|---|---|
| github.com/coder/websocket | v1.8.17 | ISC |
| github.com/davecgh/go-spew | v1.1.2-0.20180830191138-d8f796af33cc | ISC |
| github.com/dustin/go-humanize | v1.1.0 | MIT |
| github.com/fxamacker/cbor/v2 | v2.9.4 | MIT |
| github.com/go-logr/logr | v1.4.4 | Apache-2.0 |
| github.com/go-openapi/jsonpointer | v1.0.2 | Apache-2.0 |
| github.com/go-openapi/jsonreference | v1.0.2 | Apache-2.0 |
| github.com/go-openapi/swag/conv | v0.29.2 | Apache-2.0 |
| github.com/go-openapi/swag/jsonutils | v0.29.2 | Apache-2.0 |
| github.com/go-openapi/swag/pools | v0.29.2 | Apache-2.0 |
| github.com/go-openapi/swag/typeutils | v0.29.2 | Apache-2.0 |
| github.com/google/gnostic-models | v0.7.1 | Apache-2.0 |
| github.com/google/uuid | v1.6.0 | BSD-3-Clause |
| github.com/gorilla/websocket | v1.5.4-0.20250319132907-e064f32e3674 | BSD-2-Clause |
| github.com/moby/spdystream | v0.5.1 | Apache-2.0 |
| github.com/munnerz/goautoneg | v0.0.0-20191010083416-a7dc8b61c822 | BSD-3-Clause |
| github.com/pmezard/go-difflib | v1.0.1-0.20181226105442-5d4384ee4fb2 | BSD-3-Clause |
| github.com/remyoudompheng/bigfft | v0.0.0-20230129092748-24d4a6f8daec | BSD-3-Clause |
| github.com/santhosh-tekuri/jsonschema/v6 | v6.0.3 | Apache-2.0 |
| github.com/x448/float16 | v0.8.4 | MIT |
| go.yaml.in/yaml/v2 | v2.4.4 | Apache-2.0 |
| go.yaml.in/yaml/v3 | v3.0.6 | MIT e Apache-2.0 |
| golang.org/x/crypto | v0.60.0 | BSD-3-Clause |
| golang.org/x/net | v0.63.0 | BSD-3-Clause |
| golang.org/x/oauth2 | v0.37.0 | BSD-3-Clause |
| golang.org/x/sys | v0.50.0 | BSD-3-Clause |
| golang.org/x/term | v0.48.0 | BSD-3-Clause |
| golang.org/x/text | v0.44.0 | BSD-3-Clause |
| golang.org/x/time | v0.16.0 | BSD-3-Clause |
| google.golang.org/protobuf | v1.36.12 | BSD-3-Clause |
| gopkg.in/evanphx/json-patch.v4 | v4.13.0 | BSD-3-Clause |
| gopkg.in/inf.v0 | v0.9.1 | BSD-3-Clause |
| k8s.io/apimachinery | v0.38.0 | Apache-2.0 |
| k8s.io/api | v0.38.0 | Apache-2.0 |
| k8s.io/client-go | v0.38.0 | Apache-2.0 |
| k8s.io/klog/v2 | v2.140.0 | Apache-2.0 |
| k8s.io/kube-openapi | v0.0.0-20261014044854-ca3452a79603 | Apache-2.0 |
| k8s.io/streaming | v0.38.0 | Apache-2.0 |
| k8s.io/utils | v0.0.0-20260626114624-be93311217bd | Apache-2.0 |
| modernc.org/libc | v1.80.1 | BSD-3-Clause |
| modernc.org/mathutil | v1.7.1 | BSD-3-Clause |
| modernc.org/memory | v1.12.1 | BSD-3-Clause |
| modernc.org/sqlite | v1.64.0 | BSD-3-Clause |
| sigs.k8s.io/json | v0.0.0-20250730193827-2d320260d730 | Apache-2.0 |
| sigs.k8s.io/randfill | v1.0.0 | Apache-2.0 |
| sigs.k8s.io/structured-merge-diff/v7 | v7.0.1 | Apache-2.0 |
| sigs.k8s.io/yaml | v1.6.0 | MIT |

## Immagini di base

| Immagine | Uso | Licenza |
|---|---|---|
| gcr.io/distroless/static-debian13 | server e workload | Apache-2.0, con pacchetti Debian |
| registry.k8s.io/kubectl | binario `kubectl` nella toolbox | Apache-2.0 |
| alpine 3.24 | toolbox | varie, vedi sotto |

**Eccezione alla regola "solo licenze permissive".** La toolbox contiene
programmi di sistema con licenza GPL, tra cui bash, bash-completion e BusyBox. Sono
programmi separati e non modificati, non collegati al codice di KubeSouls. Chi
pubblica l'immagine deve rispettarne le condizioni.

## Programmi della toolbox

| Programma | Versione | Licenza |
|---|---|---|
| vim | pacchetto Alpine | Vim |
| bat | pacchetto Alpine | MIT o Apache-2.0 |
| kubecolor | 0.9.0 | MIT |

kubecolor è compilato dai sorgenti e contiene questi moduli, tutti con licenza
permissiva (MIT, BSD-3-Clause o Apache-2.0): aymanbagabas/go-osc52, fsnotify,
go-viper/mapstructure, gookit/color, lucasb-eyer/go-colorful, mattn/go-colorable,
mattn/go-isatty, mitchellh/mapstructure, muesli/termenv, pelletier/go-toml, rivo/uniseg,
sagikazarmark/locafero, spf13 (afero, cast, pflag, viper), subosito/gotenv, xo/terminfo,
go.yaml.in/yaml, gopkg.in/yaml.v3, golang.org/x (sys, text), k8s.io/apimachinery.

## Progetti di ispirazione

Nessun codice e nessun livello è stato copiato. Repository verificati, tutti
Apache-2.0: Manoj-engineer/k8squest, rohitg00/k8sgames, lucky-sideburn/kubeinvaders.
