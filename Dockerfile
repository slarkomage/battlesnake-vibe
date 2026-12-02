FROM golang:1.23-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /snake ./cmd/snake

FROM scratch
COPY --from=build /snake /snake
ENV PORT=8000
EXPOSE 8000
ENTRYPOINT ["/snake"]
