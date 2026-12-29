# Everything runs against the dedicated kind cluster and its own kubeconfig,
# never against the current context of the user. CLUSTER=another-name works on a
# second cluster, for example to develop without touching a game in progress.
CLUSTER    ?= kubesouls
KUBECONFIG := $(CURDIR)/$(if $(filter kubesouls,$(CLUSTER)),.kubeconfig,.kubeconfig-$(CLUSTER))
export KUBECONFIG
VERSION    := $(shell sed -n 's/^appVersion: "\(.*\)"/\1/p' charts/kubesouls/Chart.yaml)
IMAGES     := server toolbox workload
PORT       ?= 8080
COOP_PORT  ?= 8443

.PHONY: up cluster images load install restart play host token test e2e e2e-shards e2e-coop uninstall down

up: cluster images load install ## From nothing to a running game

cluster:
	@kind get clusters 2>/dev/null | grep -qx $(CLUSTER) \
	  && kind export kubeconfig --name $(CLUSTER) --kubeconfig $(KUBECONFIG) \
	  || kind create cluster --name $(CLUSTER) --config hack/kind.yaml --kubeconfig $(KUBECONFIG)

images: $(IMAGES:%=image-%)

image-%:
	docker build --target $* -t localhost/kubesouls/$*:$(VERSION) .

load:
	kind load docker-image --name $(CLUSTER) $(IMAGES:%=localhost/kubesouls/%:$(VERSION))

install:
	helm upgrade --install kubesouls charts/kubesouls
	kubectl -n kubesouls-system rollout status deployment/kubesouls --timeout=180s
	kubectl -n kubesouls-system rollout status statefulset/toolbox --timeout=180s

restart: ## After "make images load", since the tag stays the same
	kubectl -n kubesouls-system rollout restart deployment/kubesouls statefulset/toolbox

play: ## Leave it running, then open http://localhost:8080
	kubectl -n kubesouls-system port-forward service/kubesouls $(PORT):80

host: ## The same, and the co-op port is open to a friend on the local network
	@CLUSTER=$(CLUSTER) PORT=$(PORT) COOP_PORT=$(COOP_PORT) hack/host.sh

token:
	@kubectl -n kubesouls-system get secret kubesouls-token -o jsonpath='{.data.token}' | base64 -d; echo

test: ## Unit tests, without a cluster
	hack/go.sh vet ./...
	hack/go.sh test -count=1 ./... # the cache misses changes to the chart
	helm lint charts/kubesouls

e2e: ## Every mission on the real cluster: broken, solved, clean
	CLUSTER=$(CLUSTER) hack/e2e.sh

e2e-shards: ## The same, split between SHARDS games that run together
	CLUSTER=$(CLUSTER) hack/e2e-shards.sh

e2e-coop: ## The co-op mode, played by two installs on two clusters: HOST=... GUEST=...
	hack/go.sh run ./cmd/oncall -duo $(or $(DUO),5) > server/.duo.jsonl
	hack/e2e-coop.py --doors --shifts server/.duo.jsonl; r=$$?; rm -f server/.duo.jsonl; exit $$r

uninstall:
	helm uninstall kubesouls --wait

down: ## Deletes only the dedicated cluster
	kind delete cluster --name $(CLUSTER) --kubeconfig $(KUBECONFIG)
	rm -f $(KUBECONFIG)
