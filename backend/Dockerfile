FROM golang:1.26.4-bookworm AS build
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/bootstrap ./cmd/bootstrap
RUN mkdir -p /out/files/quarantine /out/files/ready && chmod 700 /out/files /out/files/quarantine /out/files/ready

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/api /out/worker /out/migrate /out/bootstrap /app/
COPY --chown=nonroot:nonroot migrations/ /app/migrations/
COPY --from=build --chown=nonroot:nonroot /out/files /app/data/files
ENV MIGRATIONS_DIR=/app/migrations
USER nonroot:nonroot
EXPOSE 8080
CMD ["/app/api"]
