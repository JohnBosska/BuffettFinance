FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /bin/ ./gateway ./auth ./ledger/cmd/ledger
FROM alpine:3.22
COPY --from=build /bin/ledger /bin/gateway /bin/auth /app/
USER 65532
