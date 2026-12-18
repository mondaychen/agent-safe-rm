# End-to-end test image. Build it from the root of the repository:
#
#   docker build -f e2e/Dockerfile -t agent-safe-rm-e2e .
#   docker run --rm --user agent agent-safe-rm-e2e
#
# Use --build-arg BASE=alpine:latest to test with the rm of BusyBox.
ARG BASE=debian:stable-slim

FROM golang:1.25 AS build
WORKDIR /src
COPY . .
RUN go test ./...
RUN CGO_ENABLED=0 go build -o /out/agent-safe-rm .

FROM ${BASE}
COPY --from=build /out/agent-safe-rm /usr/local/bin/agent-safe-rm
# The guard: a directory with a link named "rm", first in the PATH.
RUN mkdir -p /opt/agent-safe-rm/shims \
 && ln -s /usr/local/bin/agent-safe-rm /opt/agent-safe-rm/shims/rm \
 && (useradd -m agent 2>/dev/null || adduser -D agent)
ENV PATH=/opt/agent-safe-rm/shims:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
COPY e2e/dangerous.sh /e2e/dangerous.sh
CMD ["sh", "/e2e/dangerous.sh"]
