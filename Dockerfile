FROM golang:1.27-alpine AS build
WORKDIR /src
ARG LDFLAGS
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/helm-convert -ldflags "$LDFLAGS" main.go

FROM alpine:3.25 AS helm
ARG HELM_VERSION=4.3.3
RUN apk --no-cache add ca-certificates wget && \
  archive="helm-v${HELM_VERSION}-linux-amd64.tar.gz" && \
  wget -q "https://get.helm.sh/${archive}" -O "/tmp/${archive}" && \
  wget -q "https://get.helm.sh/${archive}.sha256sum" -O /tmp/helm.sha256sum && \
  echo "$(awk '{print $1}' /tmp/helm.sha256sum)  /tmp/${archive}" | sha256sum -c - && \
  tar -xzf "/tmp/${archive}" -C /tmp && \
  install -m 0755 /tmp/linux-amd64/helm /usr/local/bin/helm

FROM alpine:3.25
ENV HELM_PLUGINS=/root/.local/share/helm/plugins
COPY --from=helm /usr/local/bin/helm /usr/local/bin/helm
RUN mkdir -p /root/.local/share/helm/plugins/helm-convert
COPY plugin.yaml /root/.local/share/helm/plugins/helm-convert/plugin.yaml
COPY --from=build /out/helm-convert /root/.local/share/helm/plugins/helm-convert/helm-convert
ENTRYPOINT ["helm"]
