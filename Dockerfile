# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
# Three targets: server, workload, toolbox.

FROM --platform=$BUILDPLATFORM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS go
WORKDIR /src/server
ENV CGO_ENABLED=0 GOTOOLCHAIN=local GOFLAGS=-trimpath
COPY server/go.mod server/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY server/ ./
ARG TARGETOS TARGETARCH

FROM go AS build-server
COPY --from=web /src/web/dist ./web/dist
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /out/server ./cmd/server

FROM go AS build-workload
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /out/workload ./cmd/workload

# Colors for the output of kubectl. Alpine has no package for it: the Go checksum
# database verifies the source.
FROM go AS build-kubecolor
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p /tmp/kubecolor && cd /tmp/kubecolor && go mod init build && go get github.com/kubecolor/kubecolor@v0.9.0 \
 && GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /out/kubecolor github.com/kubecolor/kubecolor

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS server
COPY --from=build-server /out/server /server
USER 65532:65532
ENTRYPOINT ["/server"]

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS workload
COPY --from=build-workload /out/workload /workload
USER 65532:65532
ENTRYPOINT ["/workload"]

FROM registry.k8s.io/kubectl:v1.37.4@sha256:ffa73f706fa1bd37dee6b5300670334b0275a8754ac263f7623b1ff51e219c21 AS kubectl

FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS toolbox
RUN apk add --no-cache bash bash-completion bat curl jq less tini vim \
 && ln -sf vim /usr/bin/vi \
 && adduser -D -u 65532 -h /home/player -s /bin/bash player
COPY --from=kubectl /bin/kubectl /usr/local/bin/kubectl
COPY toolbox/kubesouls.tmTheme /etc/kubesouls/bat/themes/
RUN bat cache --build --source /etc/kubesouls/bat --target /etc/kubesouls/bat-cache && kubectl completion bash >/etc/kubesouls/kubectl-completion
COPY --from=build-kubecolor /out/kubecolor /usr/local/bin/kubecolor
COPY toolbox/bashrc /etc/kubesouls/bashrc
COPY toolbox/vimrc /etc/vim/vimrc.local
COPY toolbox/kubesouls.vim /usr/share/vim/vimfiles/colors/kubesouls.vim
USER 65532:65532
WORKDIR /home/player
ENTRYPOINT ["/sbin/tini", "--"]
CMD ["sleep", "infinity"]
