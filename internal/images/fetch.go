package images

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Fetcher tải nội dung ảnh từ link ngoài (nhập file, FR-038). Test dùng bản giả, không ra mạng.
type Fetcher interface {
	Fetch(ctx context.Context, link string) ([]byte, error)
}

// FetchParallel là số link tải cùng lúc khi nhập file.
const FetchParallel = 8

// HTTPFetcher tải bằng net/http: chờ tối đa Timeout (0 = 20 giây), đọc tối đa MaxBytes.
type HTTPFetcher struct {
	Client  *http.Client
	Timeout time.Duration
}

func (f *HTTPFetcher) Fetch(ctx context.Context, link string) ([]byte, error) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("link ảnh không đúng (phải bắt đầu bằng http:// hoặc https://)")
	}
	timeout := f.Timeout
	if timeout == 0 {
		timeout = 20 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, errors.New("link ảnh không đúng")
	}
	client := f.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("hết thời gian chờ tải ảnh")
		}
		return nil, errors.New("không kết nối được tới chỗ chứa ảnh")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("không tải được ảnh: máy chủ trả %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("hết thời gian chờ tải ảnh")
		}
		return nil, errors.New("tải ảnh bị đứt giữa chừng")
	}
	if len(data) > MaxBytes {
		return nil, ErrTooBig
	}
	return data, nil
}
