FROM golang:1.24.10-alpine
RUN apk add --no-cache ca-certificates git poppler-utils=25.04.0-r0 font-liberation tesseract-ocr tesseract-ocr-data-eng
WORKDIR /workspace/services/api
COPY services/api/go.mod services/api/go.sum ./
RUN go mod download
COPY services/api/ ./
COPY db/ /workspace/db/
EXPOSE 8080
CMD ["sh", "-c", "go run ./cmd/migrate && exec go run ./cmd/server"]
