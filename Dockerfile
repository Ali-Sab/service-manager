# Stage 1: build frontend
FROM node:22-alpine AS frontend
WORKDIR /app
COPY client/package.json client/package-lock.json ./
RUN npm ci
COPY client/ ./
RUN npm run build

# Stage 2: build Go binary
FROM golang:1.23-alpine AS backend
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETARCH=arm64
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -ldflags="-s -w" -o server .

# Stage 3: minimal runtime
FROM scratch
COPY --from=backend /app/server /server
COPY --from=frontend /app/dist /dist
EXPOSE 8082
ENTRYPOINT ["/server"]
