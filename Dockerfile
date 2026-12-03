FROM node:24-alpine AS frontend
WORKDIR /src
COPY web/package*.json web/
RUN npm ci --prefix web
COPY api api
COPY web web
RUN npm run build --prefix web

FROM golang:1.25-alpine AS backend
WORKDIR /src
ADD --checksum=sha256:90a6f1a7978a1b1b096dca6c57511ca48d3b8cf052f8e704baf358f34ea2f21b https://truststore.pki.rds.amazonaws.com/global/global-bundle.pem /rds-ca-bundle.pem
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /shelf .

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=backend /shelf /app/shelf
COPY --from=backend --chmod=0444 /rds-ca-bundle.pem /app/rds-ca-bundle.pem
COPY --from=frontend /src/web/dist /app/web/dist
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/app/shelf"]
