FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/api ./cmd/api
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/pdfworker ./cmd/pdfworker

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
COPY --from=build /out/pdfworker /pdfworker
ENV PDF_WORKER_PATH=/pdfworker
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/api"]
