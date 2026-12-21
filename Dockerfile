# Đóng gói app cho Cloud Run (docs/superpowers/specs/2026-12-21-trien-khai-design.md mục 2).
# Bước 1 dịch file chạy; bước 2 chỉ chép file chạy sang ảnh nhỏ có sẵn chứng chỉ TLS (Neon, tải ảnh từ link).
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /thuantien ./cmd/thuantien

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /thuantien /thuantien
ENTRYPOINT ["/thuantien", "serve"]
