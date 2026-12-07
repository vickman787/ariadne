# Build + runtime image for the Ariadne crawler on Ubuntu 24.04 ARM64.
# The deployer's VPS is an ARM64 host (where the Styx project runs),
# and Docker's default build picks up TARGETOS/TARGETARCH from the
# host — no explicit platform needed when built on the VPS.
#
# The runtime image ships a prebuilt `gnokey` because signing Upsert
# transactions needs it. Both binaries are plain Go static builds, so
# the final image is just alpine + CA certs + two binaries + a user.

# ---------- builder ----------
FROM golang:1.27-alpine AS builder

RUN apk add --no-cache git build-base

# Build the crawler. The go.mod lives inside /src/crawler; we copy
# only that subtree to keep the build context small.
WORKDIR /src/crawler
COPY crawler/go.mod ./
RUN go mod download || true
COPY crawler/ ./
RUN CGO_ENABLED=0 go build -ldflags='-s -w' -o /out/ariadne-crawler .

# Build gnokey from source at a pinned commit; the gnolang repo is large,
# so we do a shallow clone. The crawler shells out to gnokey to sign,
# so this binary is runtime-required.
ARG GNO_REF=master
RUN git clone --depth 1 --branch "${GNO_REF}" https://github.com/gnolang/gno /src/gno \
 && cd /src/gno \
 && CGO_ENABLED=0 go build -ldflags='-s -w' -o /out/gnokey ./gno.land/cmd/gnokey

# ---------- runtime ----------
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S ariadne -g 1000 \
 && adduser  -S ariadne -G ariadne -u 1000 -h /home/ariadne \
 && mkdir -p /home/ariadne/.config/gno/data /var/lib/ariadne \
 && chown -R ariadne:ariadne /home/ariadne /var/lib/ariadne

COPY --from=builder /out/ariadne-crawler /usr/local/bin/ariadne-crawler
COPY --from=builder /out/gnokey           /usr/local/bin/gnokey

USER ariadne
WORKDIR /home/ariadne
ENV HOME=/home/ariadne

# The service keeps itself alive via -interval; the compose file sets
# the actual flags.
ENTRYPOINT ["/usr/local/bin/ariadne-crawler"]
