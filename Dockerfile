FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/doclens ./cmd/doclens

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/doclens /doclens
EXPOSE 8080
ENTRYPOINT ["/doclens"]
