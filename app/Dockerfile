# build
FROM golang:1.27.3 AS build

WORKDIR /src

COPY go.mod ./
COPY . .

ARG VERSION=dev

RUN CGO_ENABLED=0 go build -ldflags "-s -w -X main.version=${VERSION}" -o /out/app .

# runtime
FROM gcr.io/distroless/static-debian13:nonroot

COPY --from=build /out/app /app

# Default in the :nonroot tag but written out to be obvious
USER nonroot:nonroot

# Just for documentation
EXPOSE 8080

ENTRYPOINT ["/app"]