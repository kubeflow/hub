FROM alpine:3.25

WORKDIR /

COPY devenv/bin/manager /manager

ENTRYPOINT ["/manager"]
