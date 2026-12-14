FROM public.ecr.aws/docker/library/golang:1.27-alpine AS builder

# Install git and ca-certificates
RUN apk --no-cache add ca-certificates git tzdata

# Set the working directory inside the container
WORKDIR /app

# Copy go mod and sum files, and the patched olm that go.mod replaces
# github.com/fosrl/olm with (./third_party/olm): `go mod download` reads its
# go.mod, so it must be here before the rest of the source.
COPY go.mod go.sum ./
COPY third_party/olm ./third_party/olm

# Download all dependencies
RUN go mod download

# Copy the source code into the container
COPY . .

# Build the application
ARG VERSION=dev
RUN NEWT_VERSION=$(go list -m -f '{{.Version}}' github.com/fosrl/newt | sed 's/^v//') && \
    OLM_VERSION=$(go list -m -f '{{.Version}}' github.com/fosrl/olm | sed 's/^v//') && \
    UPSTREAM_VERSION=$(cat UPSTREAM_VERSION) && \
    PKG=github.com/t1nk333r/drivetek-connect-cli/internal/version && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w -X ${PKG}.Number=${VERSION} -X ${PKG}.Upstream=${UPSTREAM_VERSION} -X ${PKG}.NewtVersionOverride=${NEWT_VERSION} -X ${PKG}.OlmVersionOverride=${OLM_VERSION}" -o /drivetek-connect

FROM public.ecr.aws/docker/library/alpine:3.23 AS runner

RUN apk --no-cache add ca-certificates tzdata iputils

COPY --from=builder /drivetek-connect /usr/local/bin/
COPY entrypoint.sh /

# Marks this as a container image (newt's convention): the site self-update
# is off; update by pulling a new image instead.
ENV NEWT_SYSTEM_SUBSTRATE="CONTAINER"

# Admin/metrics endpoint (Prometheus scrape)
EXPOSE 2112

RUN chmod +x /entrypoint.sh
ENTRYPOINT ["/entrypoint.sh"]
CMD ["drivetek-connect"]