FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -trimpath -o /out/enron ./cmd/enron

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/enron /enron
EXPOSE 8080
ENTRYPOINT ["/enron"]
